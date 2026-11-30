// Package config uygulama ayarlarini ortam degiskenlerinden okur.
//
// Kural: gizli degerler (API key, JWT secret) SADECE ortam degiskeninden gelir.
// Kodda, repoda veya client'ta hicbir kopyasi bulunmaz. Dokploy bunlari kendi
// secret yonetiminde tutar.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Env  string // "dev" | "prod"
	Port int

	DatabaseURL string

	// Kendi erisim token'larimizi imzalayan anahtar (HS256).
	JWTSecret []byte

	AnthropicAPIKey string

	// Apple/Google ID token dogrulamasi icin beklenen audience degerleri.
	AppleBundleID   string
	GoogleClientIDs []string

	RevenueCatWebhookSecret string
}

func Load() (*Config, error) {
	c := &Config{
		Env:                     def("APP_ENV", "dev"),
		DatabaseURL:             os.Getenv("DATABASE_URL"),
		AnthropicAPIKey:         os.Getenv("ANTHROPIC_API_KEY"),
		AppleBundleID:           os.Getenv("APPLE_BUNDLE_ID"),
		RevenueCatWebhookSecret: os.Getenv("REVENUECAT_WEBHOOK_SECRET"),
	}

	port, err := strconv.Atoi(def("PORT", "8080"))
	if err != nil {
		return nil, fmt.Errorf("PORT gecersiz: %w", err)
	}
	c.Port = port

	if ids := os.Getenv("GOOGLE_CLIENT_IDS"); ids != "" {
		for _, id := range strings.Split(ids, ",") {
			if id = strings.TrimSpace(id); id != "" {
				c.GoogleClientIDs = append(c.GoogleClientIDs, id)
			}
		}
	}

	secret := os.Getenv("JWT_SECRET")
	if len(secret) < 32 {
		return nil, fmt.Errorf("JWT_SECRET en az 32 karakter olmali (su an %d)", len(secret))
	}
	c.JWTSecret = []byte(secret)

	if c.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL zorunlu")
	}

	// Uretimde API anahtari zorunlu: anahtarsiz baslatma sahte cozucuye
	// dusurur ve kullanicilara gercek olmayan cozumler servis edilir.
	// Bunun kazara olmasini mumkun kilmiyoruz.
	if c.IsProd() && c.AnthropicAPIKey == "" {
		return nil, fmt.Errorf("ANTHROPIC_API_KEY uretimde zorunlu")
	}

	return c, nil
}

func (c *Config) IsProd() bool { return c.Env == "prod" }

func def(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
