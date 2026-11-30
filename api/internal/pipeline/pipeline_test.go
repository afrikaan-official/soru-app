package pipeline

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"soruapp/api/internal/ai"
	"soruapp/api/internal/solve"
	"soruapp/api/internal/store"
)

// Bu testler gercek Postgres'e karsi kosar ama HICBIR API cagrisi yapmaz:
// saglayici ai.Fake. Onbellek, ret yolu ve kayit mantigi modelden bagimsiz
// oldugu icin bedava test edilebiliyor.

func testStore(t *testing.T) *store.Store {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL yok - entegrasyon testi atlandi")
	}
	st, err := store.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("veritabanina baglanilamadi: %v", err)
	}
	t.Cleanup(st.Close)
	return st
}

func testUser(t *testing.T, st *store.Store) string {
	t.Helper()
	id := fmt.Sprintf("test-pipeline-%d-%s", time.Now().UnixNano(), t.Name())
	if len(id) > 128 {
		id = id[:128]
	}
	u, err := st.UpsertDeviceUser(context.Background(), id)
	if err != nil {
		t.Fatalf("kullanici olusturulamadi: %v", err)
	}
	return u.ID
}

func fakeImage() ai.Image {
	return ai.Image{MediaType: "image/png", Base64: "aGF5aXJiaXJyZXNpbQ=="}
}

func newService(t *testing.T, st *store.Store, prov ai.Provider) *Service {
	t.Helper()
	tax, err := LoadTaxonomy(context.Background(), st)
	if err != nil {
		t.Fatalf("taksonomi: %v", err)
	}
	return New(st, prov, tax)
}

// uniqueQuestion her kosuda farkli bir soru metni uretir.
//
// Bu sart: onbellek kalici: onceki test kosusunun yazdigi satir bu kosuda
// "tam eslesme" olarak donerdi ve "ilk istek fresh olmali" beklentisi
// bozulurdu. Kriptografik rastgelelik kullaniyoruz - zaman damgasinin
// kirpilmasi (orn. %1000) yeterince cakismaz degil.
func uniqueQuestion(suffix string) string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return fmt.Sprintf(
		"$x^2 - 5x + 6 = 0$ denkleminin koklerinin toplami kactir [%s-%x]",
		suffix, b)
}

// ocrVariant ayni sorunun OCR'dan biraz farkli cikmis halini uretir.
//
// Tek harf degisiyor, yani trigram benzerligi yuksek kaliyor. Bosluk
// degistirmek ISE YARAMAZ: normalizeQuestion bosluklari zaten normalize
// ettigi icin hash ayni cikar ve TAM eslesme olur, yakin eslesme degil.
func ocrVariant(base string) string {
	return strings.Replace(base, "toplami", "toplarni", 1)
}

func TestFreshThenExactCacheHit(t *testing.T) {
	st := testStore(t)
	userID := testUser(t, st)
	question := uniqueQuestion("tam-eslesme")

	fake := &ai.Fake{TriageOut: &ai.TriageResult{
		IsQuestion:   true,
		SubjectSlug:  "tyt_matematik",
		TopicSlug:    "ikinci_derece_denklem",
		Difficulty:   2,
		QuestionText: question,
	}}
	svc := newService(t, st, fake)
	ctx := context.Background()

	// Ilk istek: modele gitmeli.
	first, err := svc.Run(ctx, userID, fakeImage(), nil)
	if err != nil {
		t.Fatalf("ilk istek: %v", err)
	}
	if first.Source != "fresh" {
		t.Errorf("ilk istek kaynagi = %q, beklenen fresh", first.Source)
	}
	if fake.SolveCalls != 1 {
		t.Errorf("cozucu cagrisi = %d, beklenen 1", fake.SolveCalls)
	}
	if first.Topic == nil || first.Topic.Slug != "ikinci_derece_denklem" {
		t.Errorf("konu cozulemedi: %+v", first.Topic)
	}

	// Ikinci istek: AYNI soru, onbellekten gelmeli ve cozucu TEKRAR
	// CAGRILMAMALI. Maliyet kazancinin tum temeli bu.
	second, err := svc.Run(ctx, userID, fakeImage(), nil)
	if err != nil {
		t.Fatalf("ikinci istek: %v", err)
	}
	if second.Source != "cache_exact" {
		t.Errorf("ikinci istek kaynagi = %q, beklenen cache_exact", second.Source)
	}
	if fake.SolveCalls != 1 {
		t.Errorf("cozucu %d kez cagrildi, onbellek calismadi", fake.SolveCalls)
	}
	if second.Solution.Answer != first.Solution.Answer {
		t.Errorf("onbellekten donen cevap farkli: %q != %q",
			second.Solution.Answer, first.Solution.Answer)
	}
}

func TestNearCacheHitOnOCRVariance(t *testing.T) {
	st := testStore(t)
	userID := testUser(t, st)
	base := uniqueQuestion("yakin-eslesme")

	fake := &ai.Fake{TriageOut: &ai.TriageResult{
		IsQuestion: true, SubjectSlug: "tyt_matematik",
		TopicSlug: "ikinci_derece_denklem", Difficulty: 2, QuestionText: base,
	}}
	svc := newService(t, st, fake)
	ctx := context.Background()

	if _, err := svc.Run(ctx, userID, fakeImage(), nil); err != nil {
		t.Fatalf("ilk istek: %v", err)
	}

	// OCR varyansini taklit et: tek harf farki, ayni soru.
	fake.TriageOut.QuestionText = ocrVariant(base)

	res, err := svc.Run(ctx, userID, fakeImage(), nil)
	if err != nil {
		t.Fatalf("ikinci istek: %v", err)
	}
	if res.Source == "fresh" {
		t.Errorf("kaynak fresh dondu; yakin eslesme calismadi (cozucu cagrisi: %d)", fake.SolveCalls)
	}
}

// TestFigureSkipsNearCache sekilli sorularda yakin eslesmenin devre disi
// oldugunu dogrular. Iki farkli geometri sorusu neredeyse ayni metne sahip
// olabilir - fark sekilde. Yanlis cozum servis etmek, onbellek kacirmaktan
// cok daha kotu.
func TestFigureSkipsNearCache(t *testing.T) {
	st := testStore(t)
	userID := testUser(t, st)
	base := uniqueQuestion("sekilli")

	fake := &ai.Fake{TriageOut: &ai.TriageResult{
		IsQuestion: true, SubjectSlug: "tyt_geometri",
		TopicSlug: "ucgende_alan", Difficulty: 2,
		QuestionText: base, HasFigure: true,
	}}
	svc := newService(t, st, fake)
	ctx := context.Background()

	if _, err := svc.Run(ctx, userID, fakeImage(), nil); err != nil {
		t.Fatalf("ilk istek: %v", err)
	}
	// Metni biraz degistir: sekilli oldugu icin yakin eslesme OLMAMALI.
	fake.TriageOut.QuestionText = ocrVariant(base)

	res, err := svc.Run(ctx, userID, fakeImage(), nil)
	if err != nil {
		t.Fatalf("ikinci istek: %v", err)
	}
	if res.Source != "fresh" {
		t.Errorf("kaynak = %q; sekilli soruda yakin eslesme kullanilmamali", res.Source)
	}
	if fake.SolveCalls != 2 {
		t.Errorf("cozucu cagrisi = %d, beklenen 2", fake.SolveCalls)
	}
}

func TestRejectedPhotoNeverReachesSolver(t *testing.T) {
	st := testStore(t)
	userID := testUser(t, st)

	fake := &ai.Fake{TriageOut: &ai.TriageResult{
		IsQuestion:   false,
		RejectReason: "unreadable",
	}}
	svc := newService(t, st, fake)

	_, err := svc.Run(context.Background(), userID, fakeImage(), nil)
	var rejected *RejectedError
	if !errors.As(err, &rejected) {
		t.Fatalf("hata tipi = %T (%v), beklenen *RejectedError", err, err)
	}
	if rejected.Reason != "unreadable" {
		t.Errorf("sebep = %q, beklenen unreadable", rejected.Reason)
	}
	// Ucuz kapinin tum anlami bu: pahali model hic cagrilmamali.
	if fake.SolveCalls != 0 {
		t.Errorf("cozucu %d kez cagrildi; gecersiz fotograf pahali modele gitmemeli", fake.SolveCalls)
	}
}

func TestSolverErrorPropagates(t *testing.T) {
	st := testStore(t)
	userID := testUser(t, st)

	fake := &ai.Fake{
		TriageOut: &ai.TriageResult{
			IsQuestion: true, SubjectSlug: "tyt_matematik",
			TopicSlug: "turev", Difficulty: 2,
			QuestionText: uniqueQuestion("cozucu-hatasi"),
		},
		SolveErr: errors.New("model patladi"),
	}
	// turev AYT konusu; tyt_matematik ile uyumsuz olmasi sorun degil -
	// resolve konu slug'ini esas alir.
	svc := newService(t, st, fake)

	if _, err := svc.Run(context.Background(), userID, fakeImage(), nil); err == nil {
		t.Fatal("cozucu hatasi yutuldu; HTTP katmani kotayi iade edemezdi")
	}
}

func TestNormalizeQuestion(t *testing.T) {
	cases := []struct{ in, want string }{
		// Turkce'ye duyarli kucultme: 'I' -> 'i' DEGIL 'ı' olmali.
		{"IKINCI", "ıkıncı"},
		{"İKİNCİ", "ikinci"},
		// Bosluk farklari hash'i degistirmemeli.
		{"  a\t\tb\n c  ", "a b c"},
		{"a b c", "a b c"},
		{"ÜÇGEN Alan", "üçgen alan"},
	}
	for _, c := range cases {
		if got := normalizeQuestion(c.in); got != c.want {
			t.Errorf("normalizeQuestion(%q) = %q, beklenen %q", c.in, got, c.want)
		}
	}
}

// TestSameQuestionDifferentWhitespaceSameHash normalize edilmemis bosluk
// farkinin onbellek kacirmasina yol acmadigini dogrular.
func TestSameQuestionDifferentWhitespaceSameHash(t *testing.T) {
	a := questionHash(normalizeQuestion("Koklerin  toplami\nkactir?"))
	b := questionHash(normalizeQuestion("Koklerin toplami kactir?"))
	if string(a) != string(b) {
		t.Error("bosluk farki farkli hash uretti; onbellek bosa kacar")
	}
}

var _ = solve.Solution{}

// TestUnsupportedSubjectRejectedButCounted kapsam kapisinin iki isini birden
// dogrular: desteklenmeyen ders REDDEDILIR, ama once ETIKETLENIP SAYILIR.
//
// Ikinci kisim kritik: "hangi derse ne kadar talep var" sorusunun cevabi bu
// satirlarda birikiyor. subject_id bos yazilsaydi bir dersi acma karari
// tahminle verilmek zorunda kalirdi.
func TestUnsupportedSubjectRejectedButCounted(t *testing.T) {
	st := testStore(t)
	userID := testUser(t, st)
	ctx := context.Background()

	fake := &ai.Fake{TriageOut: &ai.TriageResult{
		IsQuestion:   true,
		SubjectSlug:  "tyt_kimya", // db/004'te supported = false
		TopicSlug:    "asit_baz_tuz",
		Difficulty:   2,
		QuestionText: uniqueQuestion("kapsam-disi"),
	}}
	svc := newService(t, st, fake)

	_, err := svc.Run(ctx, userID, fakeImage(), nil)

	var rejected *RejectedError
	if !errors.As(err, &rejected) {
		t.Fatalf("hata tipi = %T (%v), beklenen *RejectedError", err, err)
	}
	if rejected.Reason != "unsupported_subject" {
		t.Errorf("sebep = %q, beklenen unsupported_subject", rejected.Reason)
	}
	if fake.SolveCalls != 0 {
		t.Errorf("cozucu %d kez cagrildi; desteklenmeyen ders pahali modele gitmemeli", fake.SolveCalls)
	}
	// Ogrenciye hangi derslerin acik oldugu soylenebilmeli.
	if len(rejected.SupportedNames) == 0 {
		t.Error("SupportedNames bos; ogrenciye hangi dersler acik denemez")
	}
	if rejected.Subject == nil || rejected.Subject.Name != "TYT Kimya" {
		t.Errorf("Subject = %+v, beklenen TYT Kimya", rejected.Subject)
	}

	// TALEP VERISI: ret kaydi dersi ve konuyu tasimali.
	var subjectID, topicID *int16
	var status string
	var reason *string
	err = st.Pool().QueryRow(ctx, `
		select subject_id, topic_id, status, reject_reason
		  from attempts where user_id = $1
		 order by created_at desc limit 1`, userID,
	).Scan(&subjectID, &topicID, &status, &reason)
	if err != nil {
		t.Fatalf("ret kaydi okunamadi: %v", err)
	}
	if status != "rejected" {
		t.Errorf("status = %q, beklenen rejected", status)
	}
	if reason == nil || *reason != "unsupported_subject" {
		t.Errorf("reject_reason = %v", reason)
	}
	if subjectID == nil || topicID == nil {
		t.Errorf("ders/konu kaydedilmedi (subject=%v topic=%v); talep verisi kaybolur",
			subjectID, topicID)
	}
}

// TestSupportedSubjectPassesGate acik bir dersin kapiya takilmadigini dogrular.
func TestSupportedSubjectPassesGate(t *testing.T) {
	st := testStore(t)
	userID := testUser(t, st)

	fake := &ai.Fake{TriageOut: &ai.TriageResult{
		IsQuestion:   true,
		SubjectSlug:  "tyt_fizik",
		TopicSlug:    "basinc",
		Difficulty:   2,
		QuestionText: uniqueQuestion("kapsam-ici"),
	}}
	svc := newService(t, st, fake)

	res, err := svc.Run(context.Background(), userID, fakeImage(), nil)
	if err != nil {
		t.Fatalf("acik ders reddedildi: %v", err)
	}
	if res.Source != "fresh" || fake.SolveCalls != 1 {
		t.Errorf("kaynak=%q cozucu_cagrisi=%d", res.Source, fake.SolveCalls)
	}
}

// TestUnknownSubjectTreatedAsUnsupported taksonomide hic olmayan bir ders
// (orn. Turkce) icin mesajin "fotograf kotu" degil "bu ders yok" olmasini
// dogrular. Yanlis mesaj ogrenciyi fotografi tekrar cekmeye ugrastirirdi.
func TestUnknownSubjectTreatedAsUnsupported(t *testing.T) {
	st := testStore(t)
	userID := testUser(t, st)

	fake := &ai.Fake{TriageOut: &ai.TriageResult{
		IsQuestion:   true,
		SubjectSlug:  "", // taksonomide yok
		TopicSlug:    "",
		Difficulty:   1,
		QuestionText: uniqueQuestion("bilinmeyen-ders"),
	}}
	svc := newService(t, st, fake)

	_, err := svc.Run(context.Background(), userID, fakeImage(), nil)
	var rejected *RejectedError
	if !errors.As(err, &rejected) {
		t.Fatalf("hata tipi = %T (%v)", err, err)
	}
	if rejected.Reason != "unsupported_subject" {
		t.Errorf("sebep = %q, beklenen unsupported_subject", rejected.Reason)
	}
	if fake.SolveCalls != 0 {
		t.Errorf("cozucu cagrildi (%d); bilinmeyen ders modele gitmemeli", fake.SolveCalls)
	}
}
