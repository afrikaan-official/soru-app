// Apple ve Google ID token dogrulamasi.
//
// SIFRE YOK tasariminin karsiligi bu dosya: tek isimiz saglayicinin imzaladigi
// ID token'in imzasini kendi JWKS'ine karsi dogrulamak. Sifre saklamiyoruz,
// sifirlamiyoruz, e-posta gondermiyoruz.
package auth

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	appleIssuer  = "https://appleid.apple.com"
	appleJWKSURL = "https://appleid.apple.com/auth/keys"

	googleJWKSURL = "https://www.googleapis.com/oauth2/v3/certs"
)

var googleIssuers = []string{"accounts.google.com", "https://accounts.google.com"}

type Claims struct {
	Subject string
	Email   string
}

// jwks saglayicinin acik anahtarlarini onbellekte tutar.
type jwks struct {
	url string
	hc  *http.Client

	mu        sync.RWMutex
	keys      map[string]*rsa.PublicKey
	fetchedAt time.Time
}

const (
	jwksTTL      = 6 * time.Hour
	jwksMinRetry = time.Minute // bilinmeyen kid'de JWKS'i dakikada birden fazla cekme
)

func newJWKS(url string) *jwks {
	return &jwks{url: url, hc: &http.Client{Timeout: 10 * time.Second}}
}

func (j *jwks) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	j.mu.RLock()
	k, ok := j.keys[kid]
	fresh := time.Since(j.fetchedAt) < jwksTTL
	last := j.fetchedAt
	j.mu.RUnlock()

	if ok && fresh {
		return k, nil
	}
	// Bilinmeyen kid = anahtar rotasyonu olabilir; ama cok sik cekmeyelim.
	if !ok && time.Since(last) < jwksMinRetry {
		return nil, fmt.Errorf("bilinmeyen kid: %s", kid)
	}
	if err := j.refresh(ctx); err != nil {
		if ok {
			return k, nil // yenileme basarisiz ama elimizde eski anahtar var
		}
		return nil, err
	}

	j.mu.RLock()
	defer j.mu.RUnlock()
	if k, ok := j.keys[kid]; ok {
		return k, nil
	}
	return nil, fmt.Errorf("kid JWKS'te yok: %s", kid)
}

func (j *jwks) refresh(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, j.url, nil)
	if err != nil {
		return err
	}
	resp, err := j.hc.Do(req)
	if err != nil {
		return fmt.Errorf("JWKS cekilemedi: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("JWKS HTTP %d", resp.StatusCode)
	}

	var body struct {
		Keys []struct {
			Kid string `json:"kid"`
			Kty string `json:"kty"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return fmt.Errorf("JWKS ayristirilamadi: %w", err)
	}

	keys := make(map[string]*rsa.PublicKey, len(body.Keys))
	for _, k := range body.Keys {
		if k.Kty != "RSA" {
			continue
		}
		nb, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			continue
		}
		eb, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil {
			continue
		}
		keys[k.Kid] = &rsa.PublicKey{
			N: new(big.Int).SetBytes(nb),
			E: int(new(big.Int).SetBytes(eb).Int64()),
		}
	}
	if len(keys) == 0 {
		return fmt.Errorf("JWKS bos")
	}

	j.mu.Lock()
	j.keys, j.fetchedAt = keys, time.Now()
	j.mu.Unlock()
	return nil
}

// Verifier Apple ve Google ID token'larini dogrular.
type Verifier struct {
	apple           *jwks
	google          *jwks
	appleBundleID   string
	googleClientIDs []string
}

func NewVerifier(appleBundleID string, googleClientIDs []string) *Verifier {
	return &Verifier{
		apple:           newJWKS(appleJWKSURL),
		google:          newJWKS(googleJWKSURL),
		appleBundleID:   appleBundleID,
		googleClientIDs: googleClientIDs,
	}
}

func (v *Verifier) VerifyApple(ctx context.Context, idToken string) (*Claims, error) {
	if v.appleBundleID == "" {
		return nil, fmt.Errorf("APPLE_BUNDLE_ID ayarlanmamis")
	}
	return verify(ctx, v.apple, idToken, []string{appleIssuer}, []string{v.appleBundleID})
}

func (v *Verifier) VerifyGoogle(ctx context.Context, idToken string) (*Claims, error) {
	if len(v.googleClientIDs) == 0 {
		return nil, fmt.Errorf("GOOGLE_CLIENT_IDS ayarlanmamis")
	}
	return verify(ctx, v.google, idToken, googleIssuers, v.googleClientIDs)
}

func verify(ctx context.Context, ks *jwks, raw string, issuers, audiences []string) (*Claims, error) {
	claims := jwt.MapClaims{}
	_, err := jwt.ParseWithClaims(raw, claims,
		func(t *jwt.Token) (any, error) {
			kid, _ := t.Header["kid"].(string)
			if kid == "" {
				return nil, fmt.Errorf("token'da kid yok")
			}
			return ks.key(ctx, kid)
		},
		jwt.WithValidMethods([]string{"RS256"}),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return nil, fmt.Errorf("token dogrulanamadi: %w", err)
	}

	iss, err := claims.GetIssuer()
	if err != nil || !slices.Contains(issuers, iss) {
		return nil, fmt.Errorf("beklenmeyen issuer: %q", iss)
	}

	aud, err := claims.GetAudience()
	if err != nil {
		return nil, fmt.Errorf("audience okunamadi: %w", err)
	}
	okAud := false
	for _, a := range aud {
		if slices.Contains(audiences, a) {
			okAud = true
			break
		}
	}
	if !okAud {
		return nil, fmt.Errorf("token bu uygulama icin duzenlenmemis")
	}

	sub, err := claims.GetSubject()
	if err != nil || sub == "" {
		return nil, fmt.Errorf("token'da sub yok")
	}

	email, _ := claims["email"].(string)
	return &Claims{Subject: sub, Email: email}, nil
}
