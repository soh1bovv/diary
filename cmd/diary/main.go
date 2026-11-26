// Команда diary запускает «Дневник жизни».
//
//	go run ./cmd/diary          — запуск на http://localhost:8080
//	go run ./cmd/diary -seed    — заполнить демо-данными из макета (только для разработки)
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"diary/internal/app"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	seed := flag.Bool("seed", false, "заполнить базу демо-данными из макета (только для разработки) и выйти")
	flag.Parse()

	cfg := app.Config{
		Addr:    env("DIARY_ADDR", "localhost:8080"),
		DataDir: env("DIARY_DATA", "data"),
		TZ:      env("DIARY_TZ", "Asia/Dushanbe"),
	}
	ctx := context.Background()
	a, err := app.Open(ctx, cfg)
	if err != nil {
		log.Fatalf("не удалось открыть базу: %v", err)
	}
	defer a.DB.Close()

	if *seed {
		if err := app.Seed(ctx, a); err != nil {
			log.Fatalf("демо-данные: %v", err)
		}
		return
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           a.Server.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       5 * time.Minute,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
	stopBackups := a.StartAutoBackup()
	defer stopBackups()

	go func() {
		log.Printf("Дневник жизни: http://%s (данные: %s, пояс: %s)", displayAddr(cfg.Addr), cfg.DBPath(), cfg.TZ)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	sctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(sctx)
}

func displayAddr(a string) string {
	if len(a) > 0 && a[0] == ':' {
		return "localhost" + a
	}
	return a
}
