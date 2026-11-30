// Package httpx JSON yanit ve hata zarfi yardimcilari.
//
// Hata zarfi sabit: {"error":{"code":"...","message":"..."}}
// Client dallanmayi code uzerinden yapar; message degisebilir, code degismez.
package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
)

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type errorEnvelope struct {
	Error ErrorBody `json:"error"`
}

// Sabit hata kodlari. Client bunlara gore davranir.
const (
	CodeBadRequest   = "bad_request"
	CodeUnauthorized = "unauthorized"
	CodeForbidden    = "forbidden"
	CodeNotFound     = "not_found"
	CodeQuotaExceed  = "quota_exceeded"
	CodeRateLimited  = "rate_limited"
	CodeRejected     = "image_rejected"
	// CodeUnsupported ayri bir kod: istemci bunu "fotograf kotu" degil
	// "bu ders henuz yok" olarak gostermeli - farkli bir ekran, farkli bir ton.
	CodeUnsupported = "unsupported_subject"
	CodeUpstream    = "upstream_error"
	CodeInternal    = "internal_error"
	CodeTooLarge    = "payload_too_large"
)

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("yanit yazilamadi", "err", err)
	}
}

func Error(w http.ResponseWriter, status int, code, message string) {
	JSON(w, status, errorEnvelope{Error: ErrorBody{Code: code, Message: message}})
}

// Internal, istemciye detay sizdirmaz ama sunucu tarafina tam hatayi loglar.
func Internal(w http.ResponseWriter, err error) {
	slog.Error("ic hata", "err", err)
	Error(w, http.StatusInternalServerError, CodeInternal, "Beklenmeyen bir hata olustu.")
}

// Decode govdeyi maxBytes ile sinirlayarak okur; bilinmeyen alanlari reddeder.
func Decode(w http.ResponseWriter, r *http.Request, maxBytes int64, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return ErrTooLarge
		}
		return err
	}
	// Govdede tek bir JSON nesnesi olmali.
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("govdede birden fazla JSON nesnesi var")
	}
	return nil
}

var ErrTooLarge = errors.New("govde cok buyuk")
