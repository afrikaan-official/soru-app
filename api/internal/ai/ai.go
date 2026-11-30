// Package ai Claude API cagrilarini sarar.
//
// Tasarim: tum cagrilar Provider arayuzunun arkasinda. Boylece hem orkestrasyon
// gercek API cagrisi yapmadan test edilebiliyor (bkz. Fake), hem de model
// degistirmek tek yerde kaliyor.
package ai

import (
	"context"
	"encoding/base64"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"soruapp/api/internal/solve"
)

// Modeller. Degistirmeden once eval setinde olcum yapilmali.
const (
	// ModelTriage ucuz kapi: gecersiz fotografi pahali modele hic gondermez
	// ve konu etiketini uretir.
	ModelTriage = "claude-haiku-5-5"
	// ModelSolver kalite cipasi. Eval'de Sonnet 5.5 dogrulugu tutuyorsa
	// maliyet icin ona inilebilir - bu bir urun karari, varsayilan degil.
	ModelSolver = "claude-opus-5-5"
)

// Anthropic API'sinin kabul ettigi gorsel tipleri. HEIC YOK - iOS foto
// kutuphanesinden HEIC gelebilecegi icin istemci JPEG'e cevirmek zorunda.
var allowedMediaTypes = map[string]anthropic.Base64ImageSourceMediaType{
	"image/jpeg": anthropic.Base64ImageSourceMediaTypeImageJPEG,
	"image/png":  anthropic.Base64ImageSourceMediaTypeImagePNG,
	"image/gif":  anthropic.Base64ImageSourceMediaTypeImageGIF,
	"image/webp": anthropic.Base64ImageSourceMediaTypeImageWebP,
}

// MediaTypeSupported sunucunun hangi tipleri kabul edecegini belirler.
// Tek dogruluk kaynagi burasi; HTTP katmani buna sorar.
func MediaTypeSupported(ct string) bool {
	_, ok := allowedMediaTypes[normalizeMediaType(ct)]
	return ok
}

func normalizeMediaType(ct string) string {
	return strings.ToLower(strings.TrimSpace(strings.Split(ct, ";")[0]))
}

// Image modele gonderilecek fotograf.
type Image struct {
	MediaType string // normalize edilmis: image/jpeg vb.
	Base64    string
}

func (im Image) block() (anthropic.ContentBlockParamUnion, error) {
	mt, ok := allowedMediaTypes[normalizeMediaType(im.MediaType)]
	if !ok {
		return anthropic.ContentBlockParamUnion{}, fmt.Errorf("desteklenmeyen gorsel tipi: %q", im.MediaType)
	}
	return anthropic.NewImageBlockBase64(string(mt), im.Base64), nil
}

// -----------------------------------------------------------------------------
// Maliyet
// -----------------------------------------------------------------------------

// pricing 1M token basina USD. Fiyat degisirse SADECE burasi degisir.
type pricing struct{ in, out, cacheRead float64 }

var prices = map[string]pricing{
	"claude-opus-5-5":   {in: 4.00, out: 20.00, cacheRead: 0.20},
	"claude-sonnet-5-5": {in: 2.00, out: 10.00, cacheRead: 0.20},
	"claude-haiku-5-5":  {in: 0.10, out: 0.50, cacheRead: 0.01},
}

// Usage bir cagrinin token ve maliyet ozeti.
type Usage struct {
	Model            string
	InputTokens      int64
	OutputTokens     int64
	CacheReadTokens  int64
	CacheWriteTokens int64
	MicroUSD         int // milyonda bir dolar
}

// Add iki cagriyi toplar (triyaj + cozucu).
func (u Usage) Add(o Usage) Usage {
	return Usage{
		Model:            u.Model + "+" + o.Model,
		InputTokens:      u.InputTokens + o.InputTokens,
		OutputTokens:     u.OutputTokens + o.OutputTokens,
		CacheReadTokens:  u.CacheReadTokens + o.CacheReadTokens,
		CacheWriteTokens: u.CacheWriteTokens + o.CacheWriteTokens,
		MicroUSD:         u.MicroUSD + o.MicroUSD,
	}
}

// usageFrom token sayilarini micro-USD maliyete cevirir.
//
// Fiyat USD/1M token oldugu icin: micro_usd = token_sayisi * usd_per_mtok.
// (1000 token * 4 USD/MTok = 4000 micro-USD = 0.004 USD)
func usageFrom(model string, u anthropic.Usage) Usage {
	p, ok := prices[model]
	if !ok {
		// Bilinmeyen model: token'lari kaydet, maliyeti sifir birak ki
		// yanlis bir sayi rapora girmesin.
		return Usage{Model: model, InputTokens: u.InputTokens, OutputTokens: u.OutputTokens}
	}
	cost := float64(u.InputTokens)*p.in +
		float64(u.OutputTokens)*p.out +
		float64(u.CacheReadInputTokens)*p.cacheRead +
		float64(u.CacheCreationInputTokens)*p.in*1.25 // cache yazimi girdiden %25 pahali
	return Usage{
		Model:            model,
		InputTokens:      u.InputTokens,
		OutputTokens:     u.OutputTokens,
		CacheReadTokens:  u.CacheReadInputTokens,
		CacheWriteTokens: u.CacheCreationInputTokens,
		MicroUSD:         int(math.Round(cost)),
	}
}

// -----------------------------------------------------------------------------
// Arayuz
// -----------------------------------------------------------------------------

// TopicOption triyaj modeline verilecek kapali konu listesinin bir ogesi.
type TopicOption struct {
	SubjectSlug string
	TopicSlug   string
	TopicName   string
}

// Provider cozum hattinin ihtiyaci olan iki model cagrisi.
type Provider interface {
	Triage(ctx context.Context, img Image, topics []TopicOption) (*TriageResult, Usage, error)
	Solve(ctx context.Context, img Image, t *TriageResult) (*solve.Solution, Usage, error)
}

// ErrRefused model guvenlik siniflandiricisi istegi reddettiginde doner.
var ErrRefused = fmt.Errorf("model istegi reddetti")

// Client Provider'in gercek Claude API uygulamasi.
type Client struct {
	api anthropic.Client
}

func NewClient(apiKey string) *Client {
	return &Client{api: anthropic.NewClient(option.WithAPIKey(apiKey))}
}

// textOf yanittaki metin bloklarini birlestirir. Thinking bloklari atlanir.
func textOf(msg *anthropic.Message) string {
	var b strings.Builder
	for _, block := range msg.Content {
		if t, ok := block.AsAny().(anthropic.TextBlock); ok {
			b.WriteString(t.Text)
		}
	}
	return b.String()
}

// checkStop model reddini hata olarak yukseltir.
//
// Reddedilen cagri HTTP 200 doner, exception atmaz - kontrol edilmezse bos
// cevap ogrenciye "cozum bulunamadi" olarak gider.
func checkStop(msg *anthropic.Message) error {
	if msg.StopReason == anthropic.StopReasonRefusal {
		return fmt.Errorf("%w (kategori: %s)", ErrRefused, msg.StopDetails.Category)
	}
	if msg.StopReason == anthropic.StopReasonMaxTokens {
		return fmt.Errorf("yanit max_tokens sinirinda kesildi")
	}
	return nil
}

// encodeBase64 gorsel baytlarini API'nin bekledigi kodlamaya cevirir.
func encodeBase64(b []byte) string {
	return base64.StdEncoding.EncodeToString(b)
}

// mediaTypeFromPath dosya uzantisindan MIME tipi tahmin eder.
// Yalnizca yerel araclar ve duman testleri icin; HTTP katmani istemcinin
// bildirdigi Content-Type'i kullanir.
func mediaTypeFromPath(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".heic", ".heif":
		return "image/heic"
	default:
		return ""
	}
}
