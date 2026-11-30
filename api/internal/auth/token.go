// Kendi erisim token'larimiz (HS256) ve kimlik dogrulama ara katmani.
package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"soruapp/api/internal/httpx"
	"soruapp/api/internal/store"
)

const (
	Issuer   = "soruapp"
	TokenTTL = 30 * 24 * time.Hour
)

func IssueToken(secret []byte, userID string) (string, time.Time, error) {
	exp := time.Now().Add(TokenTTL)
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"iss": Issuer,
		"sub": userID,
		"iat": jwt.NewNumericDate(time.Now()),
		"exp": jwt.NewNumericDate(exp),
	})
	signed, err := tok.SignedString(secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("token imzalanamadi: %w", err)
	}
	return signed, exp, nil
}

func parseToken(secret []byte, raw string) (string, error) {
	claims := jwt.MapClaims{}
	_, err := jwt.ParseWithClaims(raw, claims,
		func(*jwt.Token) (any, error) { return secret, nil },
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithIssuer(Issuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return "", err
	}
	sub, err := claims.GetSubject()
	if err != nil || sub == "" {
		return "", errors.New("token'da sub yok")
	}
	return sub, nil
}

type ctxKey struct{}

// UserFrom istegi yapan kullaniciyi dondurur.
func UserFrom(ctx context.Context) (*store.User, bool) {
	u, ok := ctx.Value(ctxKey{}).(*store.User)
	return u, ok
}

// MustUser korumali handler'larda kullanilir; ara katman garanti eder.
func MustUser(ctx context.Context) *store.User {
	u, ok := UserFrom(ctx)
	if !ok {
		panic("auth: korumali handler'da kullanici yok")
	}
	return u
}

type Middleware struct {
	secret []byte
	store  *store.Store
}

func NewMiddleware(secret []byte, s *store.Store) *Middleware {
	return &Middleware{secret: secret, store: s}
}

// Require imzayi dogrular, ardindan kullaniciyi veritabanindan yukler.
//
// DB'ye bakmak bize bedava iptal (revocation) kazandiriyor: silinen hesabin
// elindeki gecerli imzali token da aninda ise yaramaz hale geliyor. Stateless
// JWT'nin klasik "iptal edemiyorum" problemi boylece dogmuyor; maliyeti birincil
// anahtar uzerinden tek bir indeksli okuma.
func (m *Middleware) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := bearer(r)
		if raw == "" {
			httpx.Error(w, http.StatusUnauthorized, httpx.CodeUnauthorized, "Erisim token'i gerekli.")
			return
		}
		userID, err := parseToken(m.secret, raw)
		if err != nil {
			httpx.Error(w, http.StatusUnauthorized, httpx.CodeUnauthorized, "Token gecersiz veya suresi gecmis.")
			return
		}
		u, err := m.store.GetUser(r.Context(), userID)
		if errors.Is(err, store.ErrNotFound) {
			httpx.Error(w, http.StatusUnauthorized, httpx.CodeUnauthorized, "Hesap bulunamadi.")
			return
		}
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
	})
}

func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}
