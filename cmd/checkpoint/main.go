package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"checkpoint/internal/market"
)

func getenv(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	startup, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	store, err := market.Open(startup, market.Config{
		DatabaseURL: os.Getenv("DATABASE_URL"), QuoteSecret: os.Getenv("QUOTE_SECRET"), SecureCookies: os.Getenv("APP_HTTPS") == "true",
		OpenAIAPIKey: os.Getenv("OPENAI_API_KEY"), OpenAIModel: os.Getenv("OPENAI_MODEL"),
	})
	if err != nil {
		return err
	}
	defer store.Close()

	port := getenv("PORT", "8080")
	static := fs.FS(os.DirFS(getenv("WEB_ROOT", "web/dist")))
	server := &http.Server{
		Addr: net.JoinHostPort(getenv("HOST", "127.0.0.1"), port), Handler: store.Handler(static),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 12 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	slog.Info("Checkpoint is listening", "port", port)
	err = server.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
