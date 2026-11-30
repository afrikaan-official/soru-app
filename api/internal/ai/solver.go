package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"soruapp/api/internal/solve"
)

// effortFor zorluga gore dusunme derinligi.
//
// Bu esleme bir BASLANGIC TAHMINI, olculmus bir deger degil. Maliyet bilincli
// tarafta duruyor; eval seti kurulunca ders ve zorluk bazinda dogruluk
// olculup buradan yukari cikilip cikilmayacagina karar verilecek.
// Not: Opus 5.5'te thinking kapatilamaz, tek ayar dugmesi effort.
func effortFor(difficulty int16) anthropic.OutputConfigEffort {
	switch difficulty {
	case 1:
		return anthropic.OutputConfigEffortLow
	case 3:
		return anthropic.OutputConfigEffortHigh
	default:
		return anthropic.OutputConfigEffortMedium
	}
}

// Solve fotograftaki soruyu cozer ve kati semaya uyan bir cozum dondurur.
func (c *Client) Solve(ctx context.Context, img Image, t *TriageResult) (*solve.Solution, Usage, error) {
	blk, err := img.block()
	if err != nil {
		return nil, Usage{}, err
	}

	content := []anthropic.ContentBlockParamUnion{blk}
	// Triyajin buldugu konuyu baglam olarak veriyoruz ama BAGLAYICI DEGIL:
	// triyaj yanlis etiketlemisse cozucuyu yanlis yola sokmasin.
	if t != nil && t.TopicSlug != "" {
		content = append(content, anthropic.NewTextBlock(fmt.Sprintf(
			"Ön sınıflandırma bu soruyu %q konusuna atadı. Yardımcı olabilir ama "+
				"bağlayıcı değil; fotoğrafta gördüğün soru farklıysa ona göre çöz.",
			t.TopicSlug)))
	}

	msg, err := c.api.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     ModelSolver,
		MaxTokens: 16000,
		System: []anthropic.TextBlockParam{{
			Text:         solverSystem,
			CacheControl: anthropic.NewCacheControlEphemeralParam(),
		}},
		OutputConfig: anthropic.OutputConfigParam{
			Effort: effortFor(triageDifficulty(t)),
			Format: anthropic.JSONOutputFormatParam{Schema: solverSchema},
		},
		Messages: []anthropic.MessageParam{anthropic.NewUserMessage(content...)},
	})
	if err != nil {
		return nil, Usage{}, fmt.Errorf("cozucu cagrisi: %w", err)
	}
	usage := usageFrom(ModelSolver, msg.Usage)
	if err := checkStop(msg); err != nil {
		return nil, usage, fmt.Errorf("cozucu: %w", err)
	}

	var out solve.Solution
	if err := json.Unmarshal([]byte(textOf(msg)), &out); err != nil {
		return nil, usage, fmt.Errorf("cozum yaniti cozulemedi: %w", err)
	}
	if out.Answer == "" || len(out.Steps) == 0 {
		return nil, usage, fmt.Errorf("cozum eksik dondu")
	}
	sanitize(&out)
	return &out, usage, nil
}

// Semanin artik zorlayamadigi sinirlar (minItems/maxItems/maxLength structured
// output'ta desteklenmiyor). Prompt modeli yonlendiriyor, burasi garanti ediyor.
const (
	maxSteps       = 8
	maxDistractors = 4
	maxStepTitle   = 120
	maxStepBody    = 1200
	maxRule        = 400
	maxWhyWrong    = 400
)

// sanitize model cikisini istemciye vermeden once sinirlara oturtur.
//
// Amac savunma: prompt'a "en fazla 8 adim" yazmak bir yonlendirme, garanti
// degil. Telefon ekranina 30 adimlik bir cozum dusmesini onluyoruz.
func sanitize(s *solve.Solution) {
	if len(s.Steps) > maxSteps {
		s.Steps = s.Steps[:maxSteps]
	}
	if len(s.Distractors) > maxDistractors {
		s.Distractors = s.Distractors[:maxDistractors]
	}
	s.Rule = truncate(s.Rule, maxRule)
	for i := range s.Steps {
		s.Steps[i].Title = truncate(s.Steps[i].Title, maxStepTitle)
		s.Steps[i].Body = truncate(s.Steps[i].Body, maxStepBody)
	}
	for i := range s.Distractors {
		s.Distractors[i].WhyWrong = truncate(s.Distractors[i].WhyWrong, maxWhyWrong)
	}
}

// truncate RUNE sayisina gore keser, byte'a gore degil.
//
// Byte kesmek Turkce karakteri ortadan boler ve gecersiz UTF-8 uretir;
// istemcide bozuk karakter olarak gorunur.
func truncate(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return strings.TrimSpace(string(r[:maxRunes])) + "..."
}

func triageDifficulty(t *TriageResult) int16 {
	if t == nil || t.Difficulty < 1 || t.Difficulty > 3 {
		return 2
	}
	return t.Difficulty
}
