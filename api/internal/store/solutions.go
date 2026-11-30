package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// CachedSolution onbellekten donen cozum.
type CachedSolution struct {
	ID         string
	SubjectID  *int16
	TopicID    *int16
	Difficulty *int16
	Answer     *string
	Payload    []byte // jsonb, solve.Solution olarak cozulecek
	Similarity float64
}

const cachedCols = `id::text, subject_id, topic_id, difficulty, answer, payload`

// FindSolutionByHash tam eslesme. Normalize edilmis soru metninin sha256'si.
func (s *Store) FindSolutionByHash(ctx context.Context, hash []byte) (*CachedSolution, error) {
	var c CachedSolution
	err := s.pool.QueryRow(ctx, `
		select `+cachedCols+`
		  from solutions
		 where text_hash = $1 and retired = false`, hash,
	).Scan(&c.ID, &c.SubjectID, &c.TopicID, &c.Difficulty, &c.Answer, &c.Payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.Similarity = 1
	return &c, nil
}

// FindSolutionNear yakin eslesme (OCR varyansini yakalar).
//
// `%` operatoru GIN trgm indeksini kullanir ve kaba adaylari getirir; ardindan
// similarity esigi ile daraltiyoruz. Yalnizca similarity() ile yazilsaydi
// indeks kullanilmaz, tablo taranirdi.
//
// has_figure = false sarti onemli: sekilli sorularda metin benzerligi yanlis
// pozitif uretir (iki farkli geometri sorusu neredeyse ayni metne sahip olabilir,
// fark sekilde). Sekilli sorular yalnizca tam hash ile eslesir.
func (s *Store) FindSolutionNear(ctx context.Context, questionText string, subjectID *int16, threshold float64) (*CachedSolution, error) {
	var c CachedSolution
	err := s.pool.QueryRow(ctx, `
		select `+cachedCols+`, similarity(question_text, $1) as sim
		  from solutions
		 where retired = false
		   and has_figure = false
		   and question_text % $1
		   and ($2::smallint is null or subject_id = $2)
		   and similarity(question_text, $1) >= $3
		 order by sim desc
		 limit 1`, questionText, subjectID, threshold,
	).Scan(&c.ID, &c.SubjectID, &c.TopicID, &c.Difficulty, &c.Answer, &c.Payload, &c.Similarity)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

type NewSolution struct {
	TextHash     []byte
	QuestionText string
	HasFigure    bool
	SubjectID    *int16
	TopicID      *int16
	Difficulty   *int16
	Payload      []byte
	Answer       *string
	Model        string
	Effort       *string
}

// InsertSolution cozumu onbellege yazar.
//
// ON CONFLICT gerekli: iki ogrenci ayni soruyu ayni anda gonderirse ikisi de
// onbellekte bulamaz, ikisi de modele gider ve ikisi de yazmaya calisir.
// Bu durumda ikinci yazim var olan satirin id'sini almali, patlamamali.
func (s *Store) InsertSolution(ctx context.Context, n NewSolution) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `
		insert into solutions (text_hash, question_text, has_figure, subject_id,
		                       topic_id, difficulty, payload, answer, model, effort)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		on conflict (text_hash) do update
		   set hit_count = solutions.hit_count + 1
		returning id::text`,
		n.TextHash, n.QuestionText, n.HasFigure, n.SubjectID,
		n.TopicID, n.Difficulty, n.Payload, n.Answer, n.Model, n.Effort,
	).Scan(&id)
	return id, err
}

// BumpSolutionHit onbellek isabetini sayar. Hata kritik degil - cagiran taraf
// loglayip devam edebilir.
func (s *Store) BumpSolutionHit(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx,
		`update solutions set hit_count = hit_count + 1 where id = $1`, id)
	return err
}

// FlagSolutionByAttempt ogrenci "bu cozum yanlis" dediginde cagrilir.
//
// Hedef cozum, kullanicinin KENDI denemesi uzerinden bulunur; boylece bir
// kullanici rastgele cozum id'leri gonderip onbellegi kirletemez.
// Belirli bir esigin ustunde retired=true yapilip onbellekten cikarilmali -
// bu henuz otomatik degil, elle kontrol gerekiyor.
func (s *Store) FlagSolutionByAttempt(ctx context.Context, attemptID, userID string) error {
	tag, err := s.pool.Exec(ctx, `
		update solutions
		   set flagged_count = flagged_count + 1
		 where id = (select solution_id from attempts
		              where id = $1 and user_id = $2)`, attemptID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
