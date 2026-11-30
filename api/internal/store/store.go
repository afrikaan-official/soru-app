// Package store Postgres erisimi. Tum SQL burada, duz metin halinde.
//
// Kural: ORM yok, Postgres'e ozgu eklenti bagimliligi yok (pg_trgm harici).
// Boylece veritabani hangi sunucuda kostugu bir connection string detayi kalir.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("kayit bulunamadi")

type Store struct{ pool *pgxpool.Pool }

func New(ctx context.Context, databaseURL string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("DATABASE_URL ayristirilamadi: %w", err)
	}
	// Kalici baglanti havuzu. Serverless'ta PgBouncer gerektiren problem
	// burada hic dogmuyor - surec uzun yasiyor, havuz kendi isini yapiyor.
	cfg.MaxConns = 10
	cfg.MinConns = 1
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnIdleTime = 10 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("havuz olusturulamadi: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("veritabanina ulasilamiyor: %w", err)
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close()                         { s.pool.Close() }
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }
func (s *Store) Pool() *pgxpool.Pool            { return s.pool }

// -----------------------------------------------------------------------------
// Kullanicilar
// -----------------------------------------------------------------------------

type User struct {
	ID            string     `json:"id"`
	Plan          string     `json:"plan"`
	PlanExpiresAt *time.Time `json:"plan_expires_at,omitempty"`
	ExamTrack     *string    `json:"exam_track,omitempty"`
	Grade         *int16     `json:"grade,omitempty"`
	IsAnonymous   bool       `json:"is_anonymous"`
}

const userCols = `id::text, plan, plan_expires_at, exam_track, grade,
                  (apple_sub is null and google_sub is null) as is_anonymous`

func scanUser(row pgx.Row) (*User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Plan, &u.PlanExpiresAt, &u.ExamTrack, &u.Grade, &u.IsAnonymous)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	// Suresi gecmis premium her yerde free gorunur.
	if u.Plan == "premium" && (u.PlanExpiresAt == nil || u.PlanExpiresAt.Before(time.Now())) {
		u.Plan = "free"
	}
	return &u, nil
}

func (s *Store) GetUser(ctx context.Context, id string) (*User, error) {
	q := `select ` + userCols + ` from users where id = $1 and deleted_at is null`
	return scanUser(s.pool.QueryRow(ctx, q, id))
}

// upsertBySocial Apple/Google icin ortak govde. column guvenilir bir sabittir
// (cagiran taraf literal verir), kullanici girdisi degil.
func (s *Store) upsertBySocial(ctx context.Context, column, sub, email string) (*User, error) {
	q := fmt.Sprintf(`
		insert into users (%[1]s, email)
		values ($1, nullif($2, ''))
		on conflict (%[1]s) do update
		   set last_seen_at = now(),
		       email        = coalesce(users.email, nullif($2, '')),
		       deleted_at   = null
		returning %[2]s`, column, userCols)
	return scanUser(s.pool.QueryRow(ctx, q, sub, email))
}

func (s *Store) UpsertAppleUser(ctx context.Context, sub, email string) (*User, error) {
	return s.upsertBySocial(ctx, "apple_sub", sub, email)
}

func (s *Store) UpsertGoogleUser(ctx context.Context, sub, email string) (*User, error) {
	return s.upsertBySocial(ctx, "google_sub", sub, email)
}

// UpsertDeviceUser anonim giris.
//
// BILINEN ACIK: device_id'yi client uretiyor, yani taklit edilebilir. Bir script
// sinirsiz anonim hesap acip gunluk bedava kotayi yakabilir. Kapatan sey
// App Attest (iOS) / Play Integrity (Android) dogrulamasidir; yayina
// cikmadan once zorunlu hale getirilmeli.
func (s *Store) UpsertDeviceUser(ctx context.Context, deviceID string) (*User, error) {
	q := `
		insert into users (device_id)
		values ($1)
		on conflict (device_id) do update
		   set last_seen_at = now(), deleted_at = null
		returning ` + userCols
	return scanUser(s.pool.QueryRow(ctx, q, deviceID))
}

// -----------------------------------------------------------------------------
// Kota
// -----------------------------------------------------------------------------

type Quota struct {
	Allowed       bool   `json:"allowed"`
	Remaining     int    `json:"remaining"`
	DailyLimit    int    `json:"daily_limit"`
	EffectivePlan string `json:"effective_plan"`
}

// ConsumeQuota tek bir SQL cagrisinda kilitler, kontrol eder ve duser.
// Limit sunucuda belirlenir; client'in gonderdigi hicbir sey dikkate alinmaz.
func (s *Store) ConsumeQuota(ctx context.Context, userID string) (*Quota, error) {
	var q Quota
	err := s.pool.QueryRow(ctx,
		`select allowed, remaining, daily_limit, effective_plan from consume_quota($1)`, userID,
	).Scan(&q.Allowed, &q.Remaining, &q.DailyLimit, &q.EffectivePlan)
	if err != nil {
		return nil, err
	}
	return &q, nil
}

// RefundQuota yalnizca BIZIM hatamizda cagrilir (model hatasi, timeout).
func (s *Store) RefundQuota(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx, `select refund_quota($1)`, userID)
	return err
}

// -----------------------------------------------------------------------------
// Taksonomi
// -----------------------------------------------------------------------------

type Topic struct {
	ID          int16  `json:"id"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	SubjectID   int16  `json:"subject_id"`
	SubjectSlug string `json:"subject_slug"`
	SubjectName string `json:"subject_name"`
	Exam        string `json:"exam"`
	// Supported false ise bu dersin sorulari triyajda etiketlenir ama
	// cozulmez. Bkz. db/004_supported_subjects.sql
	Supported bool `json:"supported"`
}

func (s *Store) ListTopics(ctx context.Context) ([]Topic, error) {
	rows, err := s.pool.Query(ctx, `
		select t.id, t.slug, t.name, s.id, s.slug, s.name, s.exam, s.supported
		  from topics t
		  join subjects s on s.id = t.subject_id
		 order by s.sort_order, t.sort_order`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	// nil slice JSON'da null olur; istemciye bos dizi dondurmek daha temiz.
	out := make([]Topic, 0, 160)
	for rows.Next() {
		var t Topic
		if err := rows.Scan(&t.ID, &t.Slug, &t.Name, &t.SubjectID,
			&t.SubjectSlug, &t.SubjectName, &t.Exam, &t.Supported); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// -----------------------------------------------------------------------------
// Eksik analizi (premium ozelligin verisi)
// -----------------------------------------------------------------------------

type TopicStat struct {
	TopicID     int16   `json:"topic_id"`
	TopicSlug   string  `json:"topic_slug"`
	TopicName   string  `json:"topic_name"`
	SubjectSlug string  `json:"subject_slug"`
	Total       int     `json:"total"`
	Correct     int     `json:"correct"`
	SuccessPct  float64 `json:"success_pct"`
}

// WeakestTopics en zayif konulari dondurur. minAttempts altindaki konular
// istatistiksel olarak anlamsiz oldugu icin disarida birakilir.
func (s *Store) WeakestTopics(ctx context.Context, userID string, minAttempts, limit int) ([]TopicStat, error) {
	rows, err := s.pool.Query(ctx, `
		select st.topic_id, t.slug, t.name, s.slug, st.total, st.correct, st.success_pct
		  from user_topic_stats st
		  join topics   t on t.id = st.topic_id
		  join subjects s on s.id = st.subject_id
		 where st.user_id = $1 and st.total >= $2
		 order by st.success_pct asc, st.total desc
		 limit $3`, userID, minAttempts, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]TopicStat, 0, limit)
	for rows.Next() {
		var t TopicStat
		if err := rows.Scan(&t.TopicID, &t.TopicSlug, &t.TopicName, &t.SubjectSlug,
			&t.Total, &t.Correct, &t.SuccessPct); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// -----------------------------------------------------------------------------
// Denemeler
// -----------------------------------------------------------------------------

type NewAttempt struct {
	UserID       string
	SolutionID   *string
	Source       string
	SubjectID    *int16
	TopicID      *int16
	Difficulty   *int16
	ImagePath    *string
	LatencyMS    int
	CostMicroUSD int
	Status       string
	RejectReason *string
}

func (s *Store) CreateAttempt(ctx context.Context, a NewAttempt) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `
		insert into attempts (user_id, solution_id, source, subject_id, topic_id,
		                      difficulty, image_path, latency_ms, cost_micro_usd,
		                      status, reject_reason)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		returning id::text`,
		a.UserID, a.SolutionID, a.Source, a.SubjectID, a.TopicID,
		a.Difficulty, a.ImagePath, a.LatencyMS, a.CostMicroUSD,
		a.Status, a.RejectReason,
	).Scan(&id)
	return id, err
}

// SetStudentAnswer ogrencinin isaretledigi secenegi kaydeder ve dogrulugu
// cozumun cevabiyla karsilastirir.
//
// askedBeforeSolution parametresi kritik: yalnizca cozumu GORMEDEN once verilen
// cevap gercek bir dogruluk sinyalidir. Sonradan girilen cevap user_topic_stats
// gorunumunden disarida kalir.
func (s *Store) SetStudentAnswer(ctx context.Context, attemptID, userID, answer string, askedBeforeSolution bool) (*bool, error) {
	var correct *bool
	// Skaler alt sorgu, ic birlesim DEGIL: cozum baglantisi eksik olsa bile
	// ogrencinin cevabi kaydedilir, yalnizca is_correct NULL kalir. Ic birlesimle
	// yazilsaydi solution_id'si olmayan bir denemede cevap sessizce kaybolurdu.
	err := s.pool.QueryRow(ctx, `
		update attempts a
		   set student_answer        = $3,
		       asked_before_solution = $4,
		       is_correct            = (select sol.answer = $3
		                                  from solutions sol
		                                 where sol.id = a.solution_id)
		 where a.id = $1 and a.user_id = $2
		returning a.is_correct`,
		attemptID, userID, answer, askedBeforeSolution,
	).Scan(&correct)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	// nil = cozumun cevabi bilinmiyor, "yanlis" demek degil.
	return correct, nil
}
