// Package server HTTP yonlendirme ve ara katmanlar.
package server

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"soruapp/api/internal/ai"
	"soruapp/api/internal/auth"
	"soruapp/api/internal/config"
	"soruapp/api/internal/httpx"
	"soruapp/api/internal/pipeline"
	"soruapp/api/internal/ratelimit"
	"soruapp/api/internal/solve"
	"soruapp/api/internal/store"
)

const (
	// Istemci fotografi cihazda ~1092px uzun kenara kuculttugu icin tipik
	// boyut 200-400 KB. Ustteki sinir optimize etmeyen istemciler icin pay.
	maxImageBytes = 6 << 20 // 6 MiB

	// Cozum hattinin ust siniri. Sunucunun WriteTimeout'undan (120s) kisa
	// olmali ki istemciye duzgun bir hata yazabilelim.
	solveTimeout = 110 * time.Second

	// Triyaj ile cozum arasinda ~15 saniye sessizlik olabiliyor; ters vekiller
	// ve mobil sebekeler sessiz baglantilari kesebilir.
	sseHeartbeat = 10 * time.Second
)

type Server struct {
	cfg      *config.Config
	store    *store.Store
	verifier *auth.Verifier
	mw       *auth.Middleware
	pipe     *pipeline.Service

	authLimit  *ratelimit.Limiter // IP basina (giris denemeleri)
	solveLimit *ratelimit.Limiter // kullanici basina (pahali uc)
}

func New(cfg *config.Config, st *store.Store, pipe *pipeline.Service) *Server {
	return &Server{
		cfg:        cfg,
		store:      st,
		verifier:   auth.NewVerifier(cfg.AppleBundleID, cfg.GoogleClientIDs),
		mw:         auth.NewMiddleware(cfg.JWTSecret, st),
		pipe:       pipe,
		authLimit:  ratelimit.New(20, time.Minute),
		solveLimit: ratelimit.New(10, time.Minute),
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", s.handleReady)

	mux.Handle("POST /v1/auth/apple", s.byIP(http.HandlerFunc(s.handleAuthApple)))
	mux.Handle("POST /v1/auth/google", s.byIP(http.HandlerFunc(s.handleAuthGoogle)))
	mux.Handle("POST /v1/auth/device", s.byIP(http.HandlerFunc(s.handleAuthDevice)))

	protected := func(h http.HandlerFunc) http.Handler { return s.mw.Require(h) }
	mux.Handle("GET /v1/me", protected(s.handleMe))
	mux.Handle("GET /v1/topics", protected(s.handleTopics))
	mux.Handle("GET /v1/me/weak-topics", protected(s.handleWeakTopics))
	mux.Handle("POST /v1/attempts/{id}/answer", protected(s.handleAnswer))
	mux.Handle("POST /v1/attempts/{id}/flag", protected(s.handleFlag))

	// Pahali uc: ayrica kullanici basina hiz siniri.
	mux.Handle("POST /v1/solve", s.mw.Require(s.byUser(http.HandlerFunc(s.handleSolve))))

	return recoverer(logger(mux))
}

// -----------------------------------------------------------------------------
// Saglik
// -----------------------------------------------------------------------------

func (s *Server) handleReady(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, httpx.CodeUpstream, "Veritabanina ulasilamiyor.")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

// -----------------------------------------------------------------------------
// Giris
// -----------------------------------------------------------------------------

type tokenResponse struct {
	AccessToken string      `json:"access_token"`
	ExpiresAt   time.Time   `json:"expires_at"`
	User        *store.User `json:"user"`
}

func (s *Server) issue(w http.ResponseWriter, u *store.User) {
	tok, exp, err := auth.IssueToken(s.cfg.JWTSecret, u.ID)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, tokenResponse{AccessToken: tok, ExpiresAt: exp, User: u})
}

type idTokenRequest struct {
	IDToken string `json:"id_token"`
}

func (s *Server) handleAuthApple(w http.ResponseWriter, r *http.Request) {
	var req idTokenRequest
	if !decode(w, r, &req) {
		return
	}
	claims, err := s.verifier.VerifyApple(r.Context(), req.IDToken)
	if err != nil {
		slog.Warn("apple token dogrulanamadi", "err", err)
		httpx.Error(w, http.StatusUnauthorized, httpx.CodeUnauthorized, "Apple girisi dogrulanamadi.")
		return
	}
	u, err := s.store.UpsertAppleUser(r.Context(), claims.Subject, claims.Email)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	s.issue(w, u)
}

func (s *Server) handleAuthGoogle(w http.ResponseWriter, r *http.Request) {
	var req idTokenRequest
	if !decode(w, r, &req) {
		return
	}
	claims, err := s.verifier.VerifyGoogle(r.Context(), req.IDToken)
	if err != nil {
		slog.Warn("google token dogrulanamadi", "err", err)
		httpx.Error(w, http.StatusUnauthorized, httpx.CodeUnauthorized, "Google girisi dogrulanamadi.")
		return
	}
	u, err := s.store.UpsertGoogleUser(r.Context(), claims.Subject, claims.Email)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	s.issue(w, u)
}

// handleAuthDevice anonim giris: kayit olmadan ilk soruyu cozdurebilmek icin.
//
// BILINEN ACIK: device_id istemci tarafindan uretiliyor, taklit edilebilir.
// Yayina cikmadan once App Attest / Play Integrity dogrulamasi zorunlu olmali.
func (s *Server) handleAuthDevice(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DeviceID string `json:"device_id"`
	}
	if !decode(w, r, &req) {
		return
	}
	if len(req.DeviceID) < 16 || len(req.DeviceID) > 128 {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest, "device_id 16-128 karakter olmali.")
		return
	}
	u, err := s.store.UpsertDeviceUser(r.Context(), req.DeviceID)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	s.issue(w, u)
}

// -----------------------------------------------------------------------------
// Kullanici
// -----------------------------------------------------------------------------

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, auth.MustUser(r.Context()))
}

func (s *Server) handleTopics(w http.ResponseWriter, r *http.Request) {
	topics, err := s.store.ListTopics(r.Context())
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"topics": topics})
}

func (s *Server) handleWeakTopics(w http.ResponseWriter, r *http.Request) {
	u := auth.MustUser(r.Context())
	// 3 denemenin altindaki konu istatistiksel olarak anlamsiz.
	stats, err := s.store.WeakestTopics(r.Context(), u.ID, 3, 10)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"topics": stats})
}

// handleAnswer ogrencinin isaretledigi secenegi kaydeder.
func (s *Server) handleAnswer(w http.ResponseWriter, r *http.Request) {
	u := auth.MustUser(r.Context())
	var req struct {
		Answer              string `json:"answer"`
		AskedBeforeSolution bool   `json:"asked_before_solution"`
	}
	if !decode(w, r, &req) {
		return
	}
	if len(req.Answer) != 1 || !strings.Contains("ABCDE", req.Answer) {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest, "answer A-E arasinda olmali.")
		return
	}
	correct, err := s.store.SetStudentAnswer(r.Context(), r.PathValue("id"), u.ID,
		req.Answer, req.AskedBeforeSolution)
	if errors.Is(err, store.ErrNotFound) {
		httpx.Error(w, http.StatusNotFound, httpx.CodeNotFound, "Deneme bulunamadi.")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	// correct nil ise JSON'da null gorunur: "bilinmiyor" ile "yanlis" ayri seyler.
	httpx.JSON(w, http.StatusOK, map[string]*bool{"is_correct": correct})
}

// handleFlag "bu cozum yanlis" bildirimi. Onbellek kalitesinin geri bildirim
// kanali; esigi gecen cozumler elden gecirilip retired yapilmali.
func (s *Server) handleFlag(w http.ResponseWriter, r *http.Request) {
	u := auth.MustUser(r.Context())
	err := s.store.FlagSolutionByAttempt(r.Context(), r.PathValue("id"), u.ID)
	if errors.Is(err, store.ErrNotFound) {
		httpx.Error(w, http.StatusNotFound, httpx.CodeNotFound, "Deneme veya cozum bulunamadi.")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// -----------------------------------------------------------------------------
// Cozum
// -----------------------------------------------------------------------------

// handleSolve fotograftan cozum uretir ve sonucu SSE ile akitir.
//
// Olaylar:
//
//	event: triage    -> ders, konu, zorluk, soru metni (~2. saniye)
//	event: solution  -> tam cozum + attempt_id + kota
//	event: error     -> hat calisirken olusan hata
//
// Akistan ONCE dogrulanabilen hatalar normal HTTP kodu doner (400/402/413).
func (s *Server) handleSolve(w http.ResponseWriter, r *http.Request) {
	u := auth.MustUser(r.Context())

	img, ok := s.readImage(w, r)
	if !ok {
		return
	}

	// Kota: limit sunucuda, atomik, yarisma kosulsuz. Akis baslamadan once
	// kontrol ediliyor ki dolmussa duzgun bir 402 dondurebilelim.
	q, err := s.store.ConsumeQuota(r.Context(), u.ID)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if !q.Allowed {
		httpx.JSON(w, http.StatusPaymentRequired, map[string]any{
			"error": httpx.ErrorBody{
				Code:    httpx.CodeQuotaExceed,
				Message: "Gunluk soru hakkin doldu.",
			},
			"quota": solve.QuotaInfo{Remaining: 0, DailyLimit: q.DailyLimit},
		})
		return
	}

	stream, ok := newSSE(w)
	if !ok {
		s.refund(r.Context(), u.ID)
		httpx.Internal(w, errors.New("ResponseWriter akisi desteklemiyor"))
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), solveTimeout)
	defer cancel()

	// Hat ayri bir goroutine'de kosar ve olaylari kanala yazar; TUM HTTP
	// yazimlari asagidaki dongude, yani tek goroutine'de yapilir. Hem triyaj
	// geri cagrisindan hem heartbeat'ten dogrudan yazmak veri yarisi olurdu.
	//
	// Kanal tamponu gonderilecek olay sayisindan buyuk: istemci baglantiyi
	// kesip dongu erken donse bile goroutine kanala yazarken takilmaz.
	events := make(chan sseEvent, 4)
	go func() {
		defer close(events)
		res, err := s.pipe.Run(ctx, u.ID, img, func(ti pipeline.TriageInfo) {
			events <- sseEvent{name: "triage", payload: ti}
		})
		if err != nil {
			// Her hatada kota iadesi: ogrenci bizim ya da modelin
			// basarisizliginda hak kaybetmemeli.
			s.refund(r.Context(), u.ID)
			events <- sseEvent{name: "error", payload: s.solveErrorEvent(err)}
			return
		}
		events <- sseEvent{name: "solution", payload: solve.Response{
			AttemptID:  res.AttemptID,
			Source:     res.Source,
			Subject:    res.Subject,
			Topic:      res.Topic,
			Difficulty: res.Difficulty,
			Solution:   res.Solution,
			Quota:      solve.QuotaInfo{Remaining: q.Remaining, DailyLimit: q.DailyLimit},
		}}
	}()

	heartbeat := time.NewTicker(sseHeartbeat)
	defer heartbeat.Stop()

	for {
		select {
		case ev, open := <-events:
			if !open {
				return
			}
			if err := stream.send(ev.name, ev.payload); err != nil {
				slog.Warn("akis yazilamadi, istemci ayrilmis olabilir", "err", err)
				return
			}
			heartbeat.Reset(sseHeartbeat)

		case <-heartbeat.C:
			if err := stream.comment("ping"); err != nil {
				return
			}

		case <-ctx.Done():
			return
		}
	}
}

// readImage fotografi okur ve dogrular.
func (s *Server) readImage(w http.ResponseWriter, r *http.Request) (ai.Image, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxImageBytes+(1<<20))
	if err := r.ParseMultipartForm(maxImageBytes); err != nil {
		httpx.Error(w, http.StatusRequestEntityTooLarge, httpx.CodeTooLarge,
			fmt.Sprintf("Fotograf en fazla %d MB olabilir.", maxImageBytes>>20))
		return ai.Image{}, false
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()

	file, header, err := r.FormFile("image")
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest, "image alani zorunlu.")
		return ai.Image{}, false
	}
	defer file.Close()

	ct := header.Header.Get("Content-Type")
	// Desteklenen tipler ai paketinde tanimli - API'nin kabul ettigi kume ile
	// burasi arasinda fark olmasin. HEIC KABUL EDILMIYOR: Anthropic API'si
	// desteklemiyor, istemci iOS foto kutuphanesinden gelen HEIC'i JPEG'e
	// cevirmek zorunda.
	if !ai.MediaTypeSupported(ct) {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest,
			"Desteklenen formatlar: JPEG, PNG, WebP, GIF.")
		return ai.Image{}, false
	}

	raw, err := io.ReadAll(io.LimitReader(file, maxImageBytes))
	if err != nil {
		httpx.Internal(w, err)
		return ai.Image{}, false
	}
	if len(raw) == 0 {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest, "Fotograf bos.")
		return ai.Image{}, false
	}

	return ai.Image{
		MediaType: ct,
		Base64:    base64.StdEncoding.EncodeToString(raw),
	}, true
}

// refund kotayi geri verir.
//
// context.WithoutCancel kritik: istemci baglantiyi kestiginde r.Context()
// iptal olur ve iade SESSIZCE basarisiz olurdu - ogrenci hakkini kaybederdi.
func (s *Server) refund(ctx context.Context, userID string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.store.RefundQuota(ctx, userID); err != nil {
		slog.Error("kota geri verilemedi", "err", err, "user", userID)
	}
}

// solveErrorEvent hatayi akis olayina cevirir.
//
// Akis basladiktan sonra HTTP status kodu degistirilemedigi icin hata
// bilgisinin tamami govdeye tasinmali; istemci "code" alanina gore dallanir.
func (s *Server) solveErrorEvent(err error) errorEvent {
	var rejected *pipeline.RejectedError
	if errors.As(err, &rejected) {
		code := httpx.CodeRejected
		if rejected.Reason == "unsupported_subject" {
			code = httpx.CodeUnsupported
		}
		return errorEvent{
			Code:           code,
			Message:        rejectMessage(rejected),
			RejectReason:   rejected.Reason,
			SupportedNames: rejected.SupportedNames,
		}
	}
	if errors.Is(err, ai.ErrRefused) {
		slog.Warn("model istegi reddetti", "err", err)
		return errorEvent{
			Code:    httpx.CodeUpstream,
			Message: "Bu soru su an cozulemedi. Baska bir soru dener misin?",
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		slog.Warn("cozum zaman asimi", "err", err)
		return errorEvent{
			Code:    httpx.CodeUpstream,
			Message: "Cozum cok uzun surdu. Tekrar dene.",
		}
	}
	slog.Error("cozum hatasi", "err", err)
	return errorEvent{
		Code:    httpx.CodeInternal,
		Message: "Beklenmeyen bir hata olustu.",
	}
}

// rejectMessage ret sebebini ogrencinin anlayacagi ve mumkunse
// DUZELTEBILECEGI bir mesaja cevirir. "Gecersiz istek" demek hicbir sey
// anlatmaz; ogrenci ne yapacagini bilmeli.
func rejectMessage(e *pipeline.RejectedError) string {
	switch e.Reason {
	case "multiple_questions":
		return "Fotografta birden fazla soru var. Tek soruyu kirparak tekrar dene."
	case "unreadable":
		return "Fotograf okunamadi. Daha yakindan ve isikli bir ortamda cek."
	case "unsupported_subject":
		// Bu ret ogrencinin duzeltebilecegi bir sey DEGIL - o yuzden ne
		// yapmasi gerektigini degil, neyin calistigini soyluyoruz.
		open := "matematik, geometri ve fizik"
		if len(e.SupportedNames) > 0 {
			open = strings.Join(e.SupportedNames, ", ")
		}
		if e.Subject != nil {
			return fmt.Sprintf("%s sorularini henuz cozemiyoruz. Su an acik olan dersler: %s.",
				e.Subject.Name, open)
		}
		return fmt.Sprintf("Bu dersi henuz cozemiyoruz. Su an acik olan dersler: %s.", open)
	default:
		return "Bu fotografta bir sinav sorusu bulamadim. Soruyu kadraja alip tekrar dene."
	}
}

// -----------------------------------------------------------------------------
// Ara katmanlar
// -----------------------------------------------------------------------------

func (s *Server) byIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.authLimit.Allow(s.clientIP(r)) {
			httpx.Error(w, http.StatusTooManyRequests, httpx.CodeRateLimited, "Cok fazla deneme. Biraz bekle.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) byUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := auth.MustUser(r.Context())
		if !s.solveLimit.Allow(u.ID) {
			httpx.Error(w, http.StatusTooManyRequests, httpx.CodeRateLimited, "Cok hizli gidiyorsun, bir dakika bekle.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// clientIP yalnizca prod'da X-Forwarded-For'a guvenir (Traefik arkasinda).
// Gelistirmede basliga guvenmek IP bazli hiz sinirini taklit edilebilir yapar.
func (s *Server) clientIP(r *http.Request) string {
	if s.cfg.IsProd() {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			if ip := strings.TrimSpace(strings.Split(xff, ",")[0]); ip != "" {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := httpx.Decode(w, r, 1<<20, dst); err != nil {
		if errors.Is(err, httpx.ErrTooLarge) {
			httpx.Error(w, http.StatusRequestEntityTooLarge, httpx.CodeTooLarge, "Istek govdesi cok buyuk.")
			return false
		}
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest, "Istek govdesi gecersiz.")
		return false
	}
	return true
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// Flush SSE icin SART.
//
// Gomulu bir arayuz yalnizca kendi metodlarini tasir: statusWriter,
// ResponseWriter'i sarmaladigi anda alttaki yazicinin Flusher olmasi disariya
// gorunmez olur ve `w.(http.Flusher)` kontrolu basarisiz olur. Bu haliyle
// loglama ara katmani akisi tamamen kirar - istek 500 doner.
//
// ResponseWriter'i saran her yeni ara katman ayni delegasyonu yapmak zorunda.
func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		slog.Info("istek",
			"method", r.Method, "path", r.URL.Path,
			"status", sw.status, "ms", time.Since(started).Milliseconds())
	})
}

func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panik", "recover", rec, "stack", string(debug.Stack()))
				httpx.Error(w, http.StatusInternalServerError, httpx.CodeInternal, "Beklenmeyen bir hata olustu.")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
