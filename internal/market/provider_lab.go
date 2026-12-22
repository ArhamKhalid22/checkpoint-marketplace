package market

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
)

// The Render lab cannot select another service's database.
func labDatabase(socket, origin string) (string, error) {
	if !regexp.MustCompile(`^/tmp/checkpoint-demo[.][a-zA-Z0-9]{8}$`).MatchString(socket) ||
		!regexp.MustCompile(`^https://[a-z0-9][a-z0-9-]*[.]onrender[.]com$`).MatchString(origin) {
		return "", errors.New("lab needs an isolated database socket and its Render HTTPS origin")
	}
	return "postgresql://checkpoint@/checkpoint_demo?sslmode=disable&host=" + url.QueryEscape(socket), nil
}

type LabCredentials struct {
	GoogleID, GoogleSecret, StripeKey, WebhookSecret string
}

func (c LabCredentials) services(origin, revision string) (Services, error) {
	if (c.GoogleID == "") != (c.GoogleSecret == "") {
		return Services{}, errors.New("set GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET together")
	}
	if (c.StripeKey == "") != (c.WebhookSecret == "") {
		return Services{}, errors.New("set STRIPE_TEST_KEY and STRIPE_WEBHOOK_SECRET together")
	}
	if c.GoogleID == "" && c.StripeKey == "" {
		return Services{}, errors.New("provider credentials missing")
	}
	for _, value := range []string{c.GoogleID, c.GoogleSecret, c.StripeKey, c.WebhookSecret} {
		if strings.ContainsAny(value, " \t\r\n") {
			return Services{}, errors.New("remove whitespace from provider settings")
		}
	}
	if c.GoogleID != "" && !regexp.MustCompile(`^[A-Za-z0-9_-]+[.]apps[.]googleusercontent[.]com$`).MatchString(c.GoogleID) {
		return Services{}, errors.New("GOOGLE_CLIENT_ID must be a Google web application client ID")
	}
	if c.StripeKey != "" && (!strings.HasPrefix(c.StripeKey, "sk_test_") || len(c.StripeKey) <= 8 || !strings.HasPrefix(c.WebhookSecret, "whsec_") || len(c.WebhookSecret) <= 6) {
		return Services{}, errors.New("only a Stripe sandbox secret key and endpoint signing secret are accepted")
	}
	// Keys only protect the matching disposable cluster. Neither is reused on another launch.
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return Services{}, err
	}
	services := Services{HostedLab: true, Origin: origin, Revision: revision, GoogleID: c.GoogleID, GoogleSecret: c.GoogleSecret, StripeKey: c.StripeKey, WebhookSecret: c.WebhookSecret,
		VaultKey: base64.StdEncoding.EncodeToString(key), Merchant: "platform", LegalName: "Checkpoint test store"}
	return services, services.validate(true)
}

type providerLab struct {
	*Server
	app http.Handler
}

func NewProviderLab(ctx context.Context, socket, origin, assets, revision string, credentials LabCredentials) (*providerLab, error) {
	db, err := labDatabase(socket, origin)
	if err != nil {
		return nil, err
	}
	return openProviderLab(ctx, db, origin, assets, revision, credentials)
}
func openProviderLab(ctx context.Context, db, origin, assets, revision string, credentials LabCredentials) (*providerLab, error) {
	services, err := credentials.services(origin, revision)
	if err != nil {
		return nil, err
	}
	server, err := Open(ctx, Config{DatabaseURL: db, SecureCookies: true, Services: services})
	if err != nil {
		return nil, err
	}
	return &providerLab{server, server.Handler(os.DirFS(assets))}, nil
}

// Keep the disposable lab buyer-only. The ordinary marketplace still supports
// password accounts, staff, merchant onboarding and the other operator flows.
func (p *providerLab) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path == "/healthz" && (r.Method == "HEAD" || r.Method == "GET") {
		p.app.ServeHTTP(w, r)
		return
	}
	origin := p.services.Origin
	if "https://"+r.Host != origin {
		http.Error(w, "Open the lab at its original address.", 403)
		return
	}
	if r.Method == "POST" {
		// Stripe sends server-to-server POSTs without a browser Origin. Keep the
		// payload unmodified for verification against the endpoint signing secret.
		if r.URL.Path != "/api/stripe/webhook" && r.Header.Get("Origin") != origin {
			http.Error(w, "Invalid origin", 403)
			return
		}
		switch r.URL.Path {
		case "/api/auth/google", "/api/auth/logout", "/api/account/logout-all", "/api/account/revoke",
			"/api/cart", "/api/watch", "/api/support/assistant", "/api/compatibility", "/api/tickets", "/api/attribution",
			"/api/checkout/quote", "/api/stripe/checkout", "/api/stripe/webhook":
		case "/api/checkout/commit":
			if p.services.StripeKey != "" {
				fail(w, forbidden)
				return
			}
		default:
			if !strings.HasPrefix(r.URL.Path, "/api/cases/") {
				fail(w, missing("Unavailable in the lab."))
				return
			}
		}
	} else if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "Method unavailable", 405)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/preview/") || strings.HasPrefix(r.URL.Path, "/api/auth/preview/") {
		http.NotFound(w, r)
		return
	}
	p.app.ServeHTTP(w, r)
}
