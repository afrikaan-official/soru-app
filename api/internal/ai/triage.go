package ai

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// TriageResult alan adlari triageSchema ile birebir ayni olmali.
type TriageResult struct {
	IsQuestion   bool   `json:"is_question"`
	RejectReason string `json:"reject_reason"`
	SubjectSlug  string `json:"subject_slug"`
	TopicSlug    string `json:"topic_slug"`
	Difficulty   int16  `json:"difficulty"`
	QuestionText string `json:"question_text"`
	HasFigure    bool   `json:"has_figure"`
}

// Triage ucuz kapi: gecersiz fotografi pahali modele gondermeden reddeder ve
// konu etiketini uretir. Maliyeti soru basina ~0.0002 USD.
func (c *Client) Triage(ctx context.Context, img Image, topics []TopicOption) (*TriageResult, Usage, error) {
	blk, err := img.block()
	if err != nil {
		return nil, Usage{}, err
	}

	msg, err := c.api.Messages.New(ctx, anthropic.MessageNewParams{
		Model: ModelTriage,
		// Yanit kucuk bir JSON; thinking Haiku 5.5'te varsayilan olarak acik
		// oldugu icin yine de pay birakiyoruz.
		MaxTokens: 4000,
		System: []anthropic.TextBlockParam{{
			Text: triageSystem + topicListPrompt(topics),
			// Sistem promptu her istekte ayni; konu listesi onu cache
			// esigini gececek kadar uzun tutuyor.
			CacheControl: anthropic.NewCacheControlEphemeralParam(),
		}},
		OutputConfig: anthropic.OutputConfigParam{
			// Siniflandirma isi; derin dusunme gerekmiyor.
			Effort: anthropic.OutputConfigEffortLow,
			Format: anthropic.JSONOutputFormatParam{Schema: triageSchema(topics)},
		},
		Messages: []anthropic.MessageParam{anthropic.NewUserMessage(blk)},
	})
	if err != nil {
		return nil, Usage{}, fmt.Errorf("triyaj cagrisi: %w", err)
	}
	usage := usageFrom(ModelTriage, msg.Usage)
	if err := checkStop(msg); err != nil {
		return nil, usage, fmt.Errorf("triyaj: %w", err)
	}

	var out TriageResult
	if err := json.Unmarshal([]byte(textOf(msg)), &out); err != nil {
		return nil, usage, fmt.Errorf("triyaj yaniti cozulemedi: %w", err)
	}
	return &out, usage, nil
}
