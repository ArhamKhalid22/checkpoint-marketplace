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
	"strconv"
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
	limit, err := strconv.Atoi(getenv("AI_LIMIT", "12"))
	if err != nil {
		return errors.New("invalid AI_LIMIT")
	}
	store, err := market.Open(startup, market.Config{
		Services: market.Services{
			Revision:        os.Getenv("RENDER_GIT_COMMIT"),
			MFAKey:          os.Getenv("MFA_KEY"),
			Merchant:        os.Getenv("SANDBOX_MERCHANT"),
			Origin:          os.Getenv("PUBLIC_ORIGIN"),
			VaultKey:        os.Getenv("VAULT_KEY"),
			GoogleID:        os.Getenv("GOOGLE_CLIENT_ID"),
			GoogleSecret:    os.Getenv("GOOGLE_CLIENT_SECRET"),
			ResendKey:       os.Getenv("RESEND_API_KEY"),
			MailFrom:        os.Getenv("MAIL_FROM"),
			StripeKey:       os.Getenv("STRIPE_TEST_KEY"),
			WebhookSecret:   os.Getenv("STRIPE_WEBHOOK_SECRET"),
			SupportEmail:    os.Getenv("SUPPORT_EMAIL"),
			LegalName:       os.Getenv("LEGAL_NAME"),
			CompanyNumber:   os.Getenv("COMPANY_NUMBER"),
			Address:         os.Getenv("COMPANY_ADDRESS"),
			VATNumber:       os.Getenv("VAT_NUMBER"),
			TrustCloudflare: os.Getenv("TRUST_CLOUDFLARE") == "true",
			AILimit:         limit,
		},
		DatabaseURL:   os.Getenv("DATABASE_URL"),
		QuoteSecret:   os.Getenv("QUOTE_SECRET"),
		SecureCookies: os.Getenv("APP_HTTPS") == "true",
		OpenAIAPIKey:  os.Getenv("OPENAI_API_KEY"),
		OpenAIModel:   os.Getenv("OPENAI_MODEL"),
	})
	if err != nil {
		return err
	}
	defer store.Close()
	worker, stopWorker := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); store.Monitor(worker) }()
	defer func() { stopWorker(); <-done }()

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
