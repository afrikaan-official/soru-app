package server

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// Server-Sent Events yardimcisi.
//
// Akisa gecmenin bedeli: HTTP 200 yazildigi an status kodu degistirilemez.
// Bu yuzden AKIS BASLAMADAN once kontrol edilebilen her sey (kimlik, fotograf,
// kota) normal HTTP kodunda kaliyor; yalnizca hat calisirken olusan hatalar
// "error" olayina tasiniyor.

type sseWriter struct {
	w       http.ResponseWriter
	flusher http.Flusher
}

type sseEvent struct {
	name    string
	payload any
}

// newSSE basliklari yazar ve akisi acar.
func newSSE(w http.ResponseWriter) (*sseWriter, bool) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		return nil, false
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("Connection", "keep-alive")
	// Ters vekil tamponlamasini kapat. Traefik veya nginx bunu dikkate almazsa
	// olaylar bizde birikir ve istemciye hepsi birden duser - akisin butun
	// anlami kaybolur. Dokploy'a cikarken bu baslik dogrulanmali.
	h.Set("X-Accel-Buffering", "no")

	w.WriteHeader(http.StatusOK)
	flusher.Flush()
	return &sseWriter{w: w, flusher: flusher}, true
}

// send bir olay yayinlar. JSON tek satira serilestigi icin (json.Marshal
// satir sonlarini kacisla yazar) SSE'nin satir temelli formatini bozmaz.
func (s *sseWriter) send(event string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("olay serilestirilemedi: %w", err)
	}
	if _, err := fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", event, data); err != nil {
		return err
	}
	s.flusher.Flush()
	return nil
}

// comment yorum satiri yollar (istemci yok sayar).
//
// Triyaj ile cozum arasinda ~15 saniye gecebiliyor. Ters vekiller ve mobil
// sebekeler sessiz baglantilari kesebildigi icin aradan bir seyler gecmeli.
func (s *sseWriter) comment(text string) error {
	if _, err := fmt.Fprintf(s.w, ": %s\n\n", text); err != nil {
		return err
	}
	s.flusher.Flush()
	return nil
}

// errorEvent akis basladiktan sonra olusan hatalar icin.
type errorEvent struct {
	Code           string   `json:"code"`
	Message        string   `json:"message"`
	RejectReason   string   `json:"reject_reason,omitempty"`
	SupportedNames []string `json:"supported_names,omitempty"`
}
