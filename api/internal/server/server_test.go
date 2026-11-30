package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"soruapp/api/internal/ai"
	"soruapp/api/internal/auth"
	"soruapp/api/internal/config"
	"soruapp/api/internal/pipeline"
	"soruapp/api/internal/store"
)

// Bu testler gercek Postgres'e karsi kosar ama API cagrisi YAPMAZ.
// Amac Flutter'in tuketecegi SSE sozlesmesini dogrulamak.

var testSecret = []byte("test-jwt-secret-en-az-otuz-iki-karakter-olmali")

func testEnv(t *testing.T, prov ai.Provider) (http.Handler, string, *store.Store) {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL yok - entegrasyon testi atlandi")
	}
	st, err := store.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("veritabani: %v", err)
	}
	t.Cleanup(st.Close)

	tax, err := pipeline.LoadTaxonomy(context.Background(), st)
	if err != nil {
		t.Fatalf("taksonomi: %v", err)
	}
	cfg := &config.Config{Env: "dev", Port: 0, JWTSecret: testSecret}
	h := New(cfg, st, pipeline.New(st, prov, tax)).Handler()

	u, err := st.UpsertDeviceUser(context.Background(),
		fmt.Sprintf("srv-test-%d-%s", time.Now().UnixNano(), t.Name()))
	if err != nil {
		t.Fatalf("kullanici: %v", err)
	}
	tok, _, err := auth.IssueToken(testSecret, u.ID)
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	return h, tok, st
}

func solveRequest(t *testing.T, token string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := createImagePart(mw)
	if err != nil {
		t.Fatalf("multipart: %v", err)
	}
	if _, err := part.Write([]byte("sahte-png-baytlari")); err != nil {
		t.Fatalf("yazma: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("kapatma: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/solve", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	return req
}

func createImagePart(mw *multipart.Writer) (io.Writer, error) {
	h := make(map[string][]string)
	h["Content-Disposition"] = []string{`form-data; name="image"; filename="soru.png"`}
	h["Content-Type"] = []string{"image/png"}
	return mw.CreatePart(h)
}

// --- SSE ayristirici -------------------------------------------------------

type event struct {
	Name string
	Data map[string]any
}

// parseSSE akisi olaylara ayirir. Yorum satirlari (": ping") atlanir.
func parseSSE(t *testing.T, body string) []event {
	t.Helper()
	var out []event
	var name string
	sc := bufio.NewScanner(strings.NewReader(body))
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "":
			name = ""
		case strings.HasPrefix(line, ": "):
			// heartbeat, yok say
		case strings.HasPrefix(line, "event: "):
			name = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			var data map[string]any
			raw := strings.TrimPrefix(line, "data: ")
			if err := json.Unmarshal([]byte(raw), &data); err != nil {
				t.Fatalf("olay %q govdesi cozulemedi: %v\ngovde: %s", name, err, raw)
			}
			out = append(out, event{Name: name, Data: data})
		}
	}
	return out
}

// --- Testler ---------------------------------------------------------------

// TestSolveStreamsTriageThenSolution akisin TEMEL sozlesmesi.
//
// Triyaj olayi cozumden ONCE gelmeli: algilanan hizin tum dayanagi bu.
// Sira bozulursa ogrenci yine 17 saniye bos ekrana bakar.
func TestSolveStreamsTriageThenSolution(t *testing.T) {
	h, token, _ := testEnv(t, &ai.Fake{TriageOut: &ai.TriageResult{
		IsQuestion:   true,
		SubjectSlug:  "tyt_fizik",
		TopicSlug:    "basinc",
		Difficulty:   2,
		QuestionText: fmt.Sprintf("Akis testi sorusu %d", time.Now().UnixNano()),
	}})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, solveRequest(t, token))

	if rec.Code != http.StatusOK {
		t.Fatalf("HTTP %d, govde: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Errorf("Content-Type = %q, beklenen text/event-stream", ct)
	}
	// Ters vekil tamponlamasi kapatilmazsa olaylar istemciye birden duser.
	if rec.Header().Get("X-Accel-Buffering") != "no" {
		t.Error("X-Accel-Buffering: no yok; Traefik/nginx akisi tamponlayabilir")
	}

	events := parseSSE(t, rec.Body.String())
	if len(events) != 2 {
		t.Fatalf("olay sayisi = %d, beklenen 2: %+v", len(events), events)
	}
	if events[0].Name != "triage" {
		t.Errorf("ilk olay = %q, beklenen triage", events[0].Name)
	}
	if events[1].Name != "solution" {
		t.Errorf("ikinci olay = %q, beklenen solution", events[1].Name)
	}

	// Triyaj olayi ogrenciye gosterilecek bilgiyi tasimali.
	tri := events[0].Data
	subject, _ := tri["subject"].(map[string]any)
	if subject == nil || subject["name"] != "TYT Fizik" {
		t.Errorf("triyaj dersi = %v, beklenen TYT Fizik", tri["subject"])
	}
	if tri["question_text"] == "" || tri["question_text"] == nil {
		t.Error("triyaj olayinda soru metni yok")
	}

	sol := events[1].Data
	if sol["attempt_id"] == nil || sol["attempt_id"] == "" {
		t.Error("cozum olayinda attempt_id yok; ogrenci cevabi kaydedilemez")
	}
	if _, ok := sol["solution"].(map[string]any); !ok {
		t.Errorf("cozum govdesi yok: %+v", sol)
	}
}

// TestSolveUnsupportedSubjectSendsErrorEvent kapsam disi dersin akista
// error olayi olarak gelmesini dogrular - HTTP kodu degil, cunku akis
// baslamadan once bu bilinmiyor.
func TestSolveUnsupportedSubjectSendsErrorEvent(t *testing.T) {
	h, token, _ := testEnv(t, &ai.Fake{TriageOut: &ai.TriageResult{
		IsQuestion:   true,
		SubjectSlug:  "tyt_kimya",
		TopicSlug:    "asit_baz_tuz",
		Difficulty:   2,
		QuestionText: fmt.Sprintf("Kapsam disi %d", time.Now().UnixNano()),
	}})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, solveRequest(t, token))

	// Akis zaten basladigi icin HTTP 200 - hata govdede.
	if rec.Code != http.StatusOK {
		t.Fatalf("HTTP %d, beklenen 200 (hata akista olmali)", rec.Code)
	}
	events := parseSSE(t, rec.Body.String())
	if len(events) != 1 || events[0].Name != "error" {
		t.Fatalf("olaylar = %+v, beklenen tek error olayi", events)
	}
	d := events[0].Data
	if d["code"] != "unsupported_subject" {
		t.Errorf("code = %v, beklenen unsupported_subject", d["code"])
	}
	// Istemci hangi derslerin acik oldugunu gosterebilmeli.
	names, _ := d["supported_names"].([]any)
	if len(names) == 0 {
		t.Error("supported_names bos")
	}
	msg, _ := d["message"].(string)
	if !strings.Contains(msg, "Kimya") {
		t.Errorf("mesaj dersin adini tasimiyor: %q", msg)
	}
}

// TestSolveRejectedPhotoSendsErrorEvent okunamayan fotograf.
func TestSolveRejectedPhotoSendsErrorEvent(t *testing.T) {
	h, token, _ := testEnv(t, &ai.Fake{TriageOut: &ai.TriageResult{
		IsQuestion:   false,
		RejectReason: "unreadable",
	}})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, solveRequest(t, token))

	events := parseSSE(t, rec.Body.String())
	if len(events) != 1 || events[0].Name != "error" {
		t.Fatalf("olaylar = %+v, beklenen tek error olayi", events)
	}
	if events[0].Data["reject_reason"] != "unreadable" {
		t.Errorf("reject_reason = %v", events[0].Data["reject_reason"])
	}
	if events[0].Data["code"] != "image_rejected" {
		t.Errorf("code = %v, beklenen image_rejected", events[0].Data["code"])
	}
}

// TestQuotaExceededIsHTTPNotEvent kota kontrolu akis BASLAMADAN once
// yapildigi icin duzgun bir 402 donmeli. Bu, SSE'ye gecerken HTTP
// semantiginin ne kadarini koruyabildigimizin testi.
func TestQuotaExceededIsHTTPNotEvent(t *testing.T) {
	h, token, _ := testEnv(t, &ai.Fake{TriageOut: &ai.TriageResult{
		IsQuestion:   true,
		SubjectSlug:  "tyt_matematik",
		TopicSlug:    "temel_kavramlar",
		Difficulty:   1,
		QuestionText: fmt.Sprintf("Kota testi %d", time.Now().UnixNano()),
	}})

	// Ucretsiz plan gunde 3 soru; dorduncu istek reddedilmeli.
	for i := range 3 {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, solveRequest(t, token))
		if rec.Code != http.StatusOK {
			t.Fatalf("istek %d: HTTP %d", i+1, rec.Code)
		}
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, solveRequest(t, token))
	if rec.Code != http.StatusPaymentRequired {
		t.Fatalf("HTTP %d, beklenen 402", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); strings.HasPrefix(ct, "text/event-stream") {
		t.Error("kota hatasi akis olarak dondu; akis baslamadan once yakalanmaliydi")
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("govde cozulemedi: %v", err)
	}
	errObj, _ := body["error"].(map[string]any)
	if errObj == nil || errObj["code"] != "quota_exceeded" {
		t.Errorf("hata govdesi = %+v", body)
	}
}

// TestHeicRejectedBeforeStream desteklenmeyen format akis baslamadan
// reddedilmeli - Anthropic API'si HEIC kabul etmiyor.
func TestHeicRejectedBeforeStream(t *testing.T) {
	h, token, _ := testEnv(t, &ai.Fake{})

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	hdr := make(map[string][]string)
	hdr["Content-Disposition"] = []string{`form-data; name="image"; filename="soru.heic"`}
	hdr["Content-Type"] = []string{"image/heic"}
	part, err := mw.CreatePart(hdr)
	if err != nil {
		t.Fatalf("multipart: %v", err)
	}
	part.Write([]byte("sahte"))
	mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/v1/solve", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("HTTP %d, beklenen 400", rec.Code)
	}
}
