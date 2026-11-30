package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	// Zaman dilimi veritabanini binary'ye gomer (~450 KB). Boylece scratch
	// imajinda /usr/share/zoneinfo olmasa da Europe/Istanbul cozulebilir.
	_ "time/tzdata"

	"soruapp/api/internal/ai"
	"soruapp/api/internal/config"
	"soruapp/api/internal/pipeline"
	"soruapp/api/internal/server"
	"soruapp/api/internal/store"
)

func main() {
	if err := run(); err != nil {
		slog.Error("baslatilamadi", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	level := slog.LevelDebug
	if cfg.IsProd() {
		level = slog.LevelInfo
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	st, err := store.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer st.Close()

	// Taksonomi surec basinda bir kez yuklenir; her triyaj prompt'una girdigi
	// ve her istekte DB'ye gitmemek icin bellekte tutuluyor. Konu eklendiginde
	// surec yeniden baslatilmali.
	tax, err := pipeline.LoadTaxonomy(ctx, st)
	if err != nil {
		return err
	}
	slog.Info("taksonomi yuklendi", "konu", tax.Len())

	pipe := pipeline.New(st, providerFor(cfg), tax)

	srv := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.Port),
		Handler: server.New(cfg, st, pipe).Handler(),
		// Cozum ucu model yanitini bekledigi icin yazma zaman asimi genis.
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	errc := make(chan error, 1)
	go func() {
		slog.Info("api dinliyor", "addr", srv.Addr, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errc <- err
		}
	}()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		slog.Info("kapatiliyor")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// providerFor API anahtari varsa gercek Claude istemcisini, yoksa sahte
// saglayiciyi dondurur.
//
// Sahte saglayici gelistirme kolayligi: anahtar olmadan da uygulamanin tum
// akisi (kota, onbellek, kayit) kosturulabiliyor. Uretimde bunun kazara
// kullanilmasi config.Load tarafindan engellenir - orada anahtar zorunlu.
func providerFor(cfg *config.Config) ai.Provider {
	if cfg.AnthropicAPIKey != "" {
		return ai.NewClient(cfg.AnthropicAPIKey)
	}
	slog.Warn("ANTHROPIC_API_KEY yok: SAHTE cozucu kullaniliyor, donen cozumler gercek DEGIL")
	return &ai.Fake{}
}
