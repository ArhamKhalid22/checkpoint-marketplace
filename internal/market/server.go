package market

import (
	"bytes"
	"context"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type Config struct {
	Services      Services
	DatabaseURL   string
	QuoteSecret   string
	SecureCookies bool
	OpenAIAPIKey  string
	OpenAIModel   string
}

type Server struct {
	services        Services
	vault           cipher.AEAD
	mfaVault        cipher.AEAD
	provider        *http.Client
	db              *sql.DB
	secret          []byte
	secureCookies   bool
	now             func() time.Time
	dummyHash       []byte
	openAIAPIKey    string
	openAIModel     string
	assistantClient *http.Client
	recoverySlots   chan struct{}
	recoveryJobs    sync.WaitGroup
	authCleanupMu   sync.Mutex
	lastAuthCleanup int64
}

func Open(ctx context.Context, config Config) (*Server, error) {
	if e := config.Services.validate(config.SecureCookies); e != nil {
		return nil, e
	}
	if (config.OpenAIAPIKey == "") != (config.OpenAIModel == "") {
		return nil, errors.New("set both OpenAI settings or neither")
	}
	if config.Services.AILimit == 0 {
		config.Services.AILimit = 12
	}
	if config.Services.AILimit < 1 || config.Services.AILimit > 60 {
		return nil, errors.New("AI_LIMIT must be 1 through 60")
	}
	if config.DatabaseURL == "" {
		return nil, errors.New("DATABASE_URL is required")
	}
	db, err := sql.Open("pgx", config.DatabaseURL)
	if err != nil {
		return nil, errors.New("invalid PostgreSQL connection configuration")
	}
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(4)
	db.SetConnMaxIdleTime(5 * time.Minute)
	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate marketplace database: %w", err)
	}
	if err := seed(ctx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("open marketplace database: %w", err)
	}
	s := &Server{services: config.Services, recoverySlots: make(chan struct{}, 8), provider: &http.Client{Timeout: 7 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, db: db, secret: []byte(config.QuoteSecret), secureCookies: config.SecureCookies, now: time.Now,
		openAIAPIKey: config.OpenAIAPIKey, openAIModel: config.OpenAIModel,
		assistantClient: &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if e := s.protectInventory(ctx); e != nil {
		db.Close()
		return nil, e
	}
	if len(s.secret) == 0 {
		s.secret = make([]byte, 32)
		if _, err := rand.Read(s.secret); err != nil {
			db.Close()
			return nil, err
		}
	}
	s.dummyHash, err = passwordHash("no-such-account")
	if err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Server) Close() error { s.recoveryJobs.Wait(); return s.db.Close() }

type fault struct {
	Status        int
	Code, Message string
}

func (e *fault) Error() string                        { return e.Message }
func problem(status int, code, message string) *fault { return &fault{status, code, message} }
func invalid(message string) *fault {
	return problem(http.StatusBadRequest, "invalid_request", message)
}
func missing(message string) *fault { return problem(http.StatusNotFound, "not_found", message) }

type endpoint func(http.ResponseWriter, *http.Request) error

func (s *Server) handle(fn endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodPost {
			media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if media != "application/json" {
				fail(w, problem(http.StatusUnsupportedMediaType, "content_type", "Use an application/json request."))
				return
			}
			if raw := r.Header.Get("Origin"); raw != "" {
				origin, err := url.Parse(raw)
				scheme := "http"
				if s.secureCookies || r.TLS != nil {
					scheme = "https"
				}
				if err != nil || (s.services.Origin != "" && raw != s.services.Origin) || origin.Scheme != scheme || !strings.EqualFold(origin.Host, r.Host) {
					fail(w, problem(http.StatusForbidden, "origin", "Open Checkpoint directly to continue."))
					return
				}
			}
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		if err := fn(w, r.WithContext(ctx)); err != nil {
			fail(w, err)
		}
	}
}

func fail(w http.ResponseWriter, err error) {
	var apiErr *fault
	if !errors.As(err, &apiErr) {
		slog.Error("request failed", "type", fmt.Sprintf("%T", err))
		apiErr = problem(http.StatusInternalServerError, "internal", "Checkpoint hit a problem. Please try again.")
	}
	writeJSON(w, apiErr.Status, map[string]string{"code": apiErr.Code, "message": apiErr.Message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Debug("response interrupted", "error", err)
	}
}

func readJSON(w http.ResponseWriter, r *http.Request, to any) error {
	return readBoundedJSON(w, r, to, 16<<10)
}

func readBoundedJSON(w http.ResponseWriter, r *http.Request, to any, limit int64) error {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	body = bytes.TrimSpace(body)
	if err != nil || len(body) == 0 || body[0] != '{' {
		return invalid("Send a JSON object with the documented fields.")
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(to); err != nil {
		return invalid("Send a valid request with the documented fields.")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return invalid("Send one JSON object per request.")
	}
	return nil
}

func randomHex(bytes int) (string, error) {
	b := make([]byte, bytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (s *Server) Handler(static fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/prices/{slug}", s.handle(s.prices))
	mux.HandleFunc("GET /api/performance/{slug}", s.handle(s.performance))
	mux.HandleFunc("GET /api/watch/unread", s.handle(s.watchCount))
	mux.HandleFunc("GET /api/watch", s.handle(s.watches))
	mux.HandleFunc("POST /api/watch", s.handle(s.watches))
	mux.HandleFunc("GET /api/merchant/desk", s.handle(s.merchantDesk))
	mux.HandleFunc("POST /api/merchant/desk", s.handle(s.merchantDesk))
	mux.HandleFunc("GET /api/insights", s.handle(s.insights))
	mux.HandleFunc("GET /api/cases/{ticket}", s.handle(s.caseDetail))
	mux.HandleFunc("POST /api/cases/{ticket}", s.handle(s.caseAction))
	mux.HandleFunc("GET /api/case-images/{id}", s.handle(s.evidence))
	mux.HandleFunc("GET /api/merchant/cases", s.handle(s.sellerCases))
	mux.HandleFunc("GET /api/creators", s.handle(s.creatorDirectory))
	mux.HandleFunc("GET /api/studio", s.handle(s.creatorStudio))
	mux.HandleFunc("POST /api/studio", s.handle(s.creatorStudio))
	mux.HandleFunc("GET /api/attribution", s.handle(s.attribution))
	mux.HandleFunc("POST /api/attribution", s.handle(s.attribution))
	mux.HandleFunc("GET /api/help", s.handle(s.help))
	mux.HandleFunc("GET /api/batches", s.handle(s.batches))
	mux.HandleFunc("POST /api/batches/review", s.handle(s.reviewBatch))
	mux.HandleFunc("POST /api/compatibility", s.handle(s.checkCompatibility))
	mux.HandleFunc("GET /api/tickets", s.handle(s.tickets))
	mux.HandleFunc("POST /api/tickets", s.handle(s.tickets))
	mux.HandleFunc("POST /api/stripe/checkout", s.handle(s.createCheckout))
	mux.HandleFunc("POST /api/stripe/webhook", s.handle(s.stripeWebhook))
	mux.HandleFunc("GET /api/payments", s.handle(s.payments))
	mux.HandleFunc("POST /api/stripe/refund", s.handle(s.refund))
	mux.HandleFunc("POST /api/sellers/{action}", s.handle(s.sellerAction))
	mux.HandleFunc("GET /api/sellers", s.handle(s.sellers))
	mux.HandleFunc("GET /api/config", s.handle(s.capabilities))
	mux.HandleFunc("GET /api/account", s.handle(s.account))
	mux.HandleFunc("POST /api/account/{action}", s.handle(s.changeAccount))
	mux.HandleFunc("POST /api/auth/forgot", s.handle(s.forgot))
	mux.HandleFunc("POST /api/auth/redeem", s.handle(s.redeem))
	mux.HandleFunc("POST /api/auth/google", s.handle(s.googleStart))
	mux.HandleFunc("GET /api/auth/google/callback", s.handle(s.googleCallback))
	mux.HandleFunc("POST /api/auth/second-factor", s.handle(s.googleFactor))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := s.db.PingContext(ctx); err != nil {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		// Limit public deployment metadata to a complete Git commit ID.
		if rev := s.services.Revision; len(rev) == 40 {
			if _, err := hex.DecodeString(rev); err == nil {
				w.Header().Set("X-Checkpoint-Revision", rev)
			}
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/home/features", s.handle(s.features))
	mux.HandleFunc("GET /api/home/hero", s.handle(s.hero))
	mux.HandleFunc("GET /api/home/trending", s.handle(s.collection("trending", "popular")))
	mux.HandleFunc("GET /api/home/deals", s.handle(s.collection("deals", "discount")))
	mux.HandleFunc("GET /api/products", s.handle(s.products))
	mux.HandleFunc("GET /api/products/{slug}", s.handle(s.product))
	mux.HandleFunc("POST /api/support/assistant", s.handle(s.supportAssistant))
	mux.HandleFunc("POST /api/cart", s.handle(s.previewCart))
	mux.HandleFunc("GET /api/auth/me", s.handle(s.me))
	mux.HandleFunc("POST /api/auth/register", s.handle(s.auth("register")))
	mux.HandleFunc("POST /api/auth/login", s.handle(s.auth("login")))
	mux.HandleFunc("POST /api/auth/demo", s.handle(s.auth("demo")))
	mux.HandleFunc("POST /api/auth/logout", s.handle(s.logout))
	mux.HandleFunc("POST /api/checkout/quote", s.handle(s.quote))
	mux.HandleFunc("POST /api/checkout/commit", s.handle(s.checkout))
	mux.HandleFunc("GET /api/orders", s.handle(s.orderHistory))
	mux.HandleFunc("GET /api/orders/{id}", s.handle(s.orderDetails))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { fail(w, missing("This API route does not exist.")) })
	if static != nil {
		mux.Handle("/", spa(static))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.secureCookies {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		mux.ServeHTTP(w, r)
	})
}

func spa(static fs.FS) http.Handler {
	files := http.FileServer(http.FS(static))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path != "" && fs.ValidPath(path) {
			if found, err := fs.Stat(static, path); err == nil && !found.IsDir() {
				if strings.HasPrefix(path, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		if strings.Contains(path, ".") || strings.HasPrefix(path, "assets/") || strings.HasPrefix(path, "art/") {
			http.NotFound(w, r)
			return
		}
		index, err := fs.ReadFile(static, "index.html")
		if err != nil {
			http.Error(w, "Build the frontend to serve the storefront.", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.Method == http.MethodGet {
			_, _ = w.Write(index)
		}
	})
}

type campaign struct {
	Slug        string `json:"slug"`
	Eyebrow     string `json:"eyebrow"`
	Headline    string `json:"headline"`
	Description string `json:"description"`
	Image       string `json:"image"`
	CTA         string `json:"cta"`
}

func (s *Server) hero(w http.ResponseWriter, r *http.Request) error {
	var data campaign
	err := s.db.QueryRowContext(r.Context(), "SELECT product_slug,eyebrow,headline,description,image,cta FROM home_campaigns WHERE id=1").
		Scan(&data.Slug, &data.Eyebrow, &data.Headline, &data.Description, &data.Image, &data.CTA)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, data)
	return nil
}

func (s *Server) collection(id, sort string) endpoint {
	return func(w http.ResponseWriter, r *http.Request) error {
		region := r.URL.Query().Get("region")
		if region != "" && !activationRegion(region) {
			return invalid("Select a supported activation region.")
		}
		data := struct {
			Title       string    `json:"title"`
			Description string    `json:"description"`
			Items       []product `json:"items"`
		}{}
		if err := s.db.QueryRowContext(r.Context(), "SELECT title,description FROM home_collections WHERE id=$1", id).
			Scan(&data.Title, &data.Description); err != nil {
			return err
		}
		items, err := catalog(r.Context(), s.db, catalogFilter{region: region, sort: sort, deals: id == "deals"})
		if err != nil {
			return err
		}
		data.Items = items[:min(5, len(items))]
		writeJSON(w, http.StatusOK, data)
		return nil
	}
}

func (s *Server) products(w http.ResponseWriter, r *http.Request) error {
	filter, err := parseCatalog(r.URL.Query())
	if err != nil {
		return invalid(err.Error())
	}
	items, err := catalog(r.Context(), s.db, filter)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

func (s *Server) product(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	slug := r.PathValue("slug")
	var p product
	err := s.db.QueryRowContext(ctx, "SELECT "+productFields+" FROM products p WHERE p.slug=$1", slug).
		Scan(&p.Slug, &p.Title, &p.Platform, &p.Genre, &p.Edition, &p.Description, &p.Image, &p.Retail, &p.popularity)
	if errors.Is(err, sql.ErrNoRows) {
		return missing("This game is no longer in the marketplace.")
	}
	if err != nil {
		return err
	}
	offers, err := listOffers(ctx, s.db, " WHERE o.product_slug=$1", slug)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"product": p, "offers": offers})
	return nil
}
