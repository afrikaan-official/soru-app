//go:build smoke

// Bu dosya YALNIZCA `-tags smoke` ile derlenir ve GERCEK API cagrisi yapar,
// yani para harcar. Build etiketinin varlik sebebi tam olarak bu: normal
// `go test ./...` kosusu bu testleri hic gormez.
//
// Kosturmak icin:
//
//	go test -tags smoke ./internal/ai/ -run TestLive -v
package ai

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"strconv"
	"testing"
	"time"

	"soruapp/api/internal/store"
)

func liveClient(t *testing.T) *Client {
	t.Helper()
	key := os.Getenv("ANTHROPIC_API_KEY")
	if key == "" {
		t.Skip("ANTHROPIC_API_KEY yok")
	}
	return NewClient(key)
}

// testTopics GERCEK taksonomiyi veritabanindan yukler.
//
// Elle yazilmis kisa bir liste kullanmak yaniltici: uretimde 138 konuluk bir
// prompt gidiyor ve hem model davranisi hem prompt caching buna bagli.
// Kisa listeyle yapilan ilk deneme, konusu listede olmayan gecerli bir soruyu
// "not_a_question" olarak reddettirmisti.
func testTopics(t *testing.T) []TopicOption {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL yok - gercek taksonomi yuklenemiyor")
	}
	st, err := store.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("veritabani: %v", err)
	}
	defer st.Close()

	rows, err := st.ListTopics(context.Background())
	if err != nil {
		t.Fatalf("taksonomi: %v", err)
	}
	out := make([]TopicOption, 0, len(rows))
	for _, r := range rows {
		out = append(out, TopicOption{
			SubjectSlug: r.SubjectSlug, TopicSlug: r.Slug, TopicName: r.Name,
		})
	}
	t.Logf("taksonomi: %d konu", len(out))
	return out
}

// blankImage duz beyaz bir PNG uretir. Disa bagimlilik yok - stdlib yeterli.
func blankImage(t *testing.T) Image {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 400, 300))
	for y := range 300 {
		for x := range 400 {
			img.Set(x, y, color.White)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png uretilemedi: %v", err)
	}
	return Image{
		MediaType: "image/png",
		Base64:    encodeBase64(buf.Bytes()),
	}
}

// TestLiveTriageRejectsBlankImage canli baglantiyi EN UCUZ sekilde dogrular.
//
// Dogrulananlar: API cagrisi, gorsel kodlamasi, structured output semasi,
// yanit ayristirmasi ve ret yolu. Pahali cozucu HIC cagrilmaz.
func TestLiveTriageRejectsBlankImage(t *testing.T) {
	c := liveClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	res, usage, err := c.Triage(ctx, blankImage(t), testTopics(t))
	if err != nil {
		t.Fatalf("triyaj basarisiz: %v", err)
	}

	t.Logf("model=%s  girdi=%d  cikti=%d  cache_okuma=%d  maliyet=%.6f USD",
		usage.Model, usage.InputTokens, usage.OutputTokens,
		usage.CacheReadTokens, float64(usage.MicroUSD)/1e6)
	t.Logf("sonuc: is_question=%v reject_reason=%q subject=%q topic=%q",
		res.IsQuestion, res.RejectReason, res.SubjectSlug, res.TopicSlug)

	if res.IsQuestion {
		t.Errorf("bos goruntu soru olarak kabul edildi; triyaj kapisi calismiyor")
	}
	if res.RejectReason == "" {
		t.Errorf("reject_reason bos; sema dolu olmasini gerektiriyor")
	}
	// Sema enum'u liste disi slug uretilmesini imkansiz kilmali.
	if res.TopicSlug != "" {
		found := false
		for _, o := range testTopics(t) {
			if o.TopicSlug == res.TopicSlug {
				found = true
			}
		}
		if !found {
			t.Errorf("liste disi konu slug'i dondu: %q", res.TopicSlug)
		}
	}
}

// TestLiveSolve GERCEK bir soru fotografiyla tam hatti dogrular.
//
// Fotograf yolu ortam degiskeninden gelir ki rastgele kosmasin:
//
//	SMOKE_QUESTION_IMAGE=/yol/soru.jpg go test -tags smoke ./internal/ai/ -run TestLiveSolve -v
func TestLiveSolve(t *testing.T) {
	path := os.Getenv("SMOKE_QUESTION_IMAGE")
	if path == "" {
		t.Skip("SMOKE_QUESTION_IMAGE yok - gercek soru fotografi gerekiyor")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("fotograf okunamadi: %v", err)
	}
	mt := mediaTypeFromPath(path)
	if !MediaTypeSupported(mt) {
		t.Fatalf("desteklenmeyen tip %q (JPEG/PNG/WebP/GIF olmali; HEIC kabul edilmiyor)", mt)
	}

	c := liveClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	img := Image{MediaType: mt, Base64: encodeBase64(raw)}

	tr, tu, err := c.Triage(ctx, img, testTopics(t))
	if err != nil {
		t.Fatalf("triyaj: %v", err)
	}
	t.Logf("TRIYAJ  is_question=%v topic=%q difficulty=%d has_figure=%v maliyet=%.6f USD",
		tr.IsQuestion, tr.TopicSlug, tr.Difficulty, tr.HasFigure, float64(tu.MicroUSD)/1e6)
	t.Logf("TRIYAJ  girdi=%d cikti=%d cache_yazim=%d cache_okuma=%d",
		tu.InputTokens, tu.OutputTokens, tu.CacheWriteTokens, tu.CacheReadTokens)
	t.Logf("TRIYAJ  soru_metni=%q", tr.QuestionText)
	if !tr.IsQuestion {
		t.Fatalf("fotograf soru olarak taninmadi: %s", tr.RejectReason)
	}

	// Effort kadranini elle denemek icin: SMOKE_FORCE_DIFFICULTY=3 -> high.
	// effortFor() eslemesinin bu tur tuzaklari yakalayip yakalamadigini
	// olcmenin en ucuz yolu.
	if d := os.Getenv("SMOKE_FORCE_DIFFICULTY"); d != "" {
		n, err := strconv.Atoi(d)
		if err != nil || n < 1 || n > 3 {
			t.Fatalf("SMOKE_FORCE_DIFFICULTY 1-3 arasi olmali, gelen %q", d)
		}
		tr.Difficulty = int16(n)
		t.Logf("EFFORT  zorluk %d'e zorlandi -> effort %s", n, effortFor(int16(n)))
	}

	sol, su, err := c.Solve(ctx, img, tr)
	if err != nil {
		t.Fatalf("cozucu: %v", err)
	}
	total := tu.Add(su)
	t.Logf("COZUCU  cevap=%s adim=%d maliyet=%.6f USD",
		sol.Answer, len(sol.Steps), float64(su.MicroUSD)/1e6)
	t.Logf("COZUCU  girdi=%d cikti=%d cache_yazim=%d cache_okuma=%d",
		su.InputTokens, su.OutputTokens, su.CacheWriteTokens, su.CacheReadTokens)
	t.Logf("KURAL   %s", sol.Rule)
	for i, s := range sol.Steps {
		t.Logf("ADIM %d  %s | %s", i+1, s.Title, s.Body)
	}
	for _, d := range sol.Distractors {
		t.Logf("CELDIR  %s: %s", d.Option, d.WhyWrong)
	}
	t.Logf("TOPLAM MALIYET %.6f USD", float64(total.MicroUSD)/1e6)
}
