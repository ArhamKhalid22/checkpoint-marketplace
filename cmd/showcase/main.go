//go:build showcase

// An independent, disposable demo service with no provider credentials.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"checkpoint/internal/market"
)

func run() error {
	for _, name := range []string{"DATABASE_URL", "GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET", "STRIPE_TEST_KEY", "STRIPE_WEBHOOK_SECRET", "OPENAI_API_KEY", "RESEND_API_KEY"} {
		if os.Getenv(name) != "" {
			return fmt.Errorf("remove %s from the isolated demo", name)
		}
	}
	port, e := strconv.ParseUint(os.Getenv("PORT"), 10, 16)
	if e != nil || port == 0 {
		return errors.New("invalid demo port")
	}
	if len(os.Args) != 2 {
		return errors.New("demo socket required")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	startup, stop := context.WithTimeout(ctx, 60*time.Second)
	defer stop()
	preview, e := market.NewShowcase(startup, os.Args[1], os.Getenv("RENDER_EXTERNAL_URL"), "/app/public", os.Getenv("RENDER_GIT_COMMIT"))
	if e != nil {
		return e
	}
	defer preview.Close()
	running := make(chan struct{})
	go func() { defer close(running); preview.Monitor(ctx) }()
	defer func() { cancel(); <-running }()
	server := &http.Server{Addr: net.JoinHostPort("0.0.0.0", os.Getenv("PORT")), Handler: preview, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 25 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, stop := context.WithTimeout(context.Background(), 12*time.Second)
		defer stop()
		server.Shutdown(shutdown)
	}()
	slog.Info("Checkpoint showcase ready", "port", port, "revision", os.Getenv("RENDER_GIT_COMMIT"))
	if e = server.ListenAndServe(); errors.Is(e, http.ErrServerClosed) {
		return nil
	}
	return e
}
func main() {
	if e := run(); e != nil {
		slog.Error("showcase startup failed", "error", e)
		os.Exit(1)
	}
}
