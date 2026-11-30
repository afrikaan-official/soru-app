package pipeline

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"soruapp/api/internal/ai"
	"soruapp/api/internal/solve"
	"soruapp/api/internal/store"
)

// nearThreshold yakin eslesme esigi.
//
// 0.90 muhafazakar bir baslangic: yanlis bir cozumu "onbellekten" servis etmek,
// onbellegi kacirmaktan cok daha kotu. Gercek veri birikince dusurulup
// dusurulemeyecegi olculmeli.
const nearThreshold = 0.90

// maxQuestionRunes onbellek anahtarinin ust siniri. Normal bir TYT/AYT sorusu
// 200-600 karakter; bu sinir kacak uzunlukta degerlere karsi.
const maxQuestionRunes = 2000

type Service struct {
	store *store.Store
	prov  ai.Provider
	tax   *Taxonomy
}

func New(st *store.Store, prov ai.Provider, tax *Taxonomy) *Service {
	return &Service{store: st, prov: prov, tax: tax}
}

// RejectedError fotograf gecerli bir soru icermiyor.
//
// Ayri bir tip olmasinin sebebi: bu BIZIM hatamiz degil, ama kullanicinin da
// hatasi sayilmamali - HTTP katmani bunu 422 olarak dondurur ve kotayi geri verir.
type RejectedError struct {
	Reason string
	// Subject "unsupported_subject" durumunda dolu olur; HTTP katmani
	// mesajda dersin adini kullanabilsin diye.
	Subject *solve.Ref
	// SupportedNames su an acik olan dersler.
	SupportedNames []string
}

func (e *RejectedError) Error() string { return "fotograf reddedildi: " + e.Reason }

// TriageInfo triyaj biter bitmez istemciye gonderilen ara sonuc.
//
// Varlik sebebi tamamen algilanan hiz: triyaj ~1-2 saniye suruyor, cozucu
// ~15. Bu bilgiyi hemen gondermek ogrenciye 2. saniyede "TYT Fizik - Basinc"
// gosterir - spinner degil, uygulamanin fotografi ANLADIGININ kaniti.
type TriageInfo struct {
	Subject      *solve.Ref `json:"subject,omitempty"`
	Topic        *solve.Ref `json:"topic,omitempty"`
	Difficulty   int16      `json:"difficulty,omitempty"`
	QuestionText string     `json:"question_text"`
}

type Result struct {
	AttemptID  string
	Source     string // fresh | cache_exact | cache_near
	Subject    *solve.Ref
	Topic      *solve.Ref
	Difficulty int16
	Solution   solve.Solution
	Usage      ai.Usage
}

// Run cozum hattini kosturur.
//
// Kota BU FONKSIYONDAN ONCE dusulur (HTTP katmaninda). Buradan donen her hata
// kota iadesini tetikler - ogrenci bizim ya da modelin basarisizliginda hak
// kaybetmemeli.
// onTriage nil olabilir (akis gerektirmeyen cagrilar icin).
func (s *Service) Run(ctx context.Context, userID string, img ai.Image, onTriage func(TriageInfo)) (*Result, error) {
	started := time.Now()

	// --- 1) Triyaj: ucuz kapi -------------------------------------------------
	tr, triageUsage, err := s.prov.Triage(ctx, img, s.tax.Options())
	if err != nil {
		return nil, fmt.Errorf("triyaj: %w", err)
	}

	// Ders/konuyu triyaj sonucundan COZ - iki ret yolunda da kaydedebilmek
	// icin. Reddedilen denemenin dersi biliniyorsa yazilmali: "hangi derse ne
	// kadar talep var" sorusunun cevabi bu satirlarda birikiyor.
	subjectID, topicID, topicRef, subjectRef := s.tax.resolve(tr.SubjectSlug, tr.TopicSlug)

	// --- 1a) Gecerli soru mu? -------------------------------------------------
	if !tr.IsQuestion {
		reason := tr.RejectReason
		if reason == "" {
			reason = "not_a_question"
		}
		s.recordRejected(ctx, userID, reason, subjectID, topicID, started, triageUsage)
		return nil, &RejectedError{Reason: reason}
	}

	// --- 1b) Bu dersi cozuyor muyuz? -----------------------------------------
	//
	// Kapsam kapisi triyajdan SONRA: soru once dogru etiketleniyor, sonra
	// reddediliyor. Boylece desteklenmeyen derslerin talebi olculebiliyor ve
	// bir dersi acma karari tahminle degil veriyle veriliyor.
	if !s.tax.supported(tr.SubjectSlug) {
		s.recordRejected(ctx, userID, "unsupported_subject", subjectID, topicID, started, triageUsage)
		return nil, &RejectedError{
			Reason:         "unsupported_subject",
			Subject:        subjectRef,
			SupportedNames: s.tax.SupportedNames(),
		}
	}

	// Triyaj sonucunu HER IKI kapidan gectikten sonra bildiriyoruz: reddedilecek
	// bir sorunun dersini one cikarmak kafa karistirirdi.
	if onTriage != nil {
		onTriage(TriageInfo{
			Subject:      subjectRef,
			Topic:        topicRef,
			Difficulty:   tr.Difficulty,
			QuestionText: tr.QuestionText,
		})
	}

	normalized := normalizeQuestion(tr.QuestionText)
	hash := questionHash(normalized)

	// --- 2) Onbellek: tam eslesme --------------------------------------------
	if cached, err := s.store.FindSolutionByHash(ctx, hash); err == nil {
		return s.fromCache(ctx, userID, cached, "cache_exact", subjectRef, topicRef, tr, started, triageUsage)
	} else if !errors.Is(err, store.ErrNotFound) {
		slog.Error("tam eslesme aramasi basarisiz", "err", err)
		// Onbellek hatasi istegi oldurmemeli; modele devam.
	}

	// --- 3) Onbellek: yakin eslesme ------------------------------------------
	// Sekilli sorular atlanir: metin benzerligi yanlis pozitif uretir.
	if !tr.HasFigure && normalized != "" {
		if cached, err := s.store.FindSolutionNear(ctx, normalized, subjectID, nearThreshold); err == nil {
			return s.fromCache(ctx, userID, cached, "cache_near", subjectRef, topicRef, tr, started, triageUsage)
		} else if !errors.Is(err, store.ErrNotFound) {
			slog.Error("yakin eslesme aramasi basarisiz", "err", err)
		}
	}

	// --- 4) Cozucu ------------------------------------------------------------
	sol, solveUsage, err := s.prov.Solve(ctx, img, tr)
	if err != nil {
		return nil, fmt.Errorf("cozucu: %w", err)
	}
	usage := triageUsage.Add(solveUsage)

	payload, err := json.Marshal(sol)
	if err != nil {
		return nil, fmt.Errorf("cozum serilestirilemedi: %w", err)
	}

	difficulty := tr.Difficulty
	answer := sol.Answer
	solutionID, err := s.store.InsertSolution(ctx, store.NewSolution{
		TextHash:     hash,
		QuestionText: normalized,
		HasFigure:    tr.HasFigure,
		SubjectID:    subjectID,
		TopicID:      topicID,
		Difficulty:   &difficulty,
		Payload:      payload,
		Answer:       &answer,
		Model:        solveUsage.Model,
	})
	if err != nil {
		return nil, fmt.Errorf("cozum onbellege yazilamadi: %w", err)
	}

	attemptID, err := s.store.CreateAttempt(ctx, store.NewAttempt{
		UserID:       userID,
		SolutionID:   &solutionID,
		Source:       "fresh",
		SubjectID:    subjectID,
		TopicID:      topicID,
		Difficulty:   &difficulty,
		LatencyMS:    int(time.Since(started).Milliseconds()),
		CostMicroUSD: usage.MicroUSD,
		Status:       "ok",
	})
	if err != nil {
		return nil, fmt.Errorf("deneme kaydedilemedi: %w", err)
	}

	return &Result{
		AttemptID:  attemptID,
		Source:     "fresh",
		Subject:    subjectRef,
		Topic:      topicRef,
		Difficulty: difficulty,
		Solution:   *sol,
		Usage:      usage,
	}, nil
}

// recordRejected reddedilen denemeyi kaydeder.
//
// Hata kritik degil: kayit tutmamak istegi oldurmez, ogrenci zaten ret
// mesajini alacak. Ama loglanmali - talep verisi buradan geliyor.
func (s *Service) recordRejected(
	ctx context.Context, userID, reason string,
	subjectID, topicID *int16, started time.Time, usage ai.Usage,
) {
	r := reason
	if _, err := s.store.CreateAttempt(ctx, store.NewAttempt{
		UserID:       userID,
		Source:       "fresh",
		SubjectID:    subjectID,
		TopicID:      topicID,
		Status:       "rejected",
		RejectReason: &r,
		LatencyMS:    int(time.Since(started).Milliseconds()),
		CostMicroUSD: usage.MicroUSD,
	}); err != nil {
		slog.Error("reddedilen deneme kaydedilemedi", "err", err, "reason", reason)
	}
}

// fromCache onbellek isabetini deneme olarak kaydeder ve sonucu dondurur.
//
// Onbellek isabeti de gunluk kotadan dusulur. Bu bilincli bir karar: kota bir
// MALIYET telafisi degil, urun/fiyat kaldiraci. Yaygin sorular bedava olsaydi
// ucretsiz katman cok daha kullanisli olur ve premium'a gecis dusup giderdi.
func (s *Service) fromCache(
	ctx context.Context, userID string, cached *store.CachedSolution, source string,
	subjectRef, topicRef *solve.Ref, tr *ai.TriageResult, started time.Time, usage ai.Usage,
) (*Result, error) {
	var sol solve.Solution
	if err := json.Unmarshal(cached.Payload, &sol); err != nil {
		return nil, fmt.Errorf("onbellekteki cozum cozulemedi: %w", err)
	}

	if err := s.store.BumpSolutionHit(ctx, cached.ID); err != nil {
		slog.Warn("isabet sayaci artirilamadi", "err", err, "solution", cached.ID)
	}

	difficulty := tr.Difficulty
	attemptID, err := s.store.CreateAttempt(ctx, store.NewAttempt{
		UserID:       userID,
		SolutionID:   &cached.ID,
		Source:       source,
		SubjectID:    cached.SubjectID,
		TopicID:      cached.TopicID,
		Difficulty:   &difficulty,
		LatencyMS:    int(time.Since(started).Milliseconds()),
		CostMicroUSD: usage.MicroUSD, // yalnizca triyaj maliyeti
		Status:       "ok",
	})
	if err != nil {
		return nil, fmt.Errorf("deneme kaydedilemedi: %w", err)
	}

	slog.Info("onbellek isabeti", "source", source, "similarity", cached.Similarity)
	return &Result{
		AttemptID:  attemptID,
		Source:     source,
		Subject:    subjectRef,
		Topic:      topicRef,
		Difficulty: difficulty,
		Solution:   sol,
		Usage:      usage,
	}, nil
}

// normalizeQuestion onbellek anahtari icin soru metnini normalize eder.
//
// Turkce'ye duyarli kucultme sart: strings.ToLower('I') -> 'i' uretir, oysa
// Turkce'de 'I' -> 'ı' olmali. Yanlis kucultme ayni sorunun iki ayri hash
// uretmesine, yani onbellek kacirmasina yol acar.
func normalizeQuestion(s string) string {
	s = strings.NewReplacer("İ", "i", "I", "ı").Replace(s)
	s = strings.ToLower(s)
	// strings.Fields tum bosluk turlerini bolup boslari atar: satir sonu,
	// sekme ve coklu bosluk farklari hash'i degistirmez.
	s = strings.Join(strings.Fields(s), " ")

	// Sema uzunluk siniri koyamadigi icin burada sinirliyoruz. Rune'a gore
	// kesiyoruz: byte kesmek Turkce karakteri bozar ve ayni soru icin farkli
	// hash uretebilir.
	if r := []rune(s); len(r) > maxQuestionRunes {
		s = string(r[:maxQuestionRunes])
	}
	return s
}

func questionHash(normalized string) []byte {
	sum := sha256.Sum256([]byte(normalized))
	return sum[:]
}
