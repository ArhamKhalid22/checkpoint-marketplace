package market

import (
	"context"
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
	"time"

	_ "modernc.org/sqlite"
)

type Config struct {
	DBPath        string
	QuoteSecret   string
	SecureCookies bool
}

type Server struct {
	db            *sql.DB
	secret        []byte
	secureCookies bool
	now           func() time.Time
	dummyHash     []byte
	authLimit     *attemptLimit
}

func Open(ctx context.Context, config Config) (*Server, error) {
	uri := (&url.URL{Scheme: "file", Path: config.DBPath, OmitHost: true}).String() +
		"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_txlock=immediate"
	db, err := sql.Open("sqlite", uri)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	if err := seed(ctx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("open marketplace database: %w", err)
	}
	s := &Server{db: db, secret: []byte(config.QuoteSecret), secureCookies: config.SecureCookies, now: time.Now, authLimit: newAttemptLimit()}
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

func (s *Server) Close() error { return s.db.Close() }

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

func handle(fn endpoint) http.HandlerFunc {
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
				if err != nil || !strings.EqualFold(origin.Host, r.Host) {
					fail(w, problem(http.StatusForbidden, "origin", "Open Checkpoint directly to continue."))
					return
				}
			}
		}
		if err := fn(w, r); err != nil {
			fail(w, err)
		}
	}
}

func fail(w http.ResponseWriter, err error) {
	var apiErr *fault
	if !errors.As(err, &apiErr) {
		slog.Error("request failed", "error", err)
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
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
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
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.db.PingContext(r.Context()); err != nil {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/home/hero", handle(s.hero))
	mux.HandleFunc("GET /api/home/trending", handle(s.collection("trending", "popular")))
	mux.HandleFunc("GET /api/home/deals", handle(s.collection("deals", "discount")))
	mux.HandleFunc("GET /api/products", handle(s.products))
	mux.HandleFunc("GET /api/products/{slug}", handle(s.product))
	mux.HandleFunc("POST /api/cart", handle(s.previewCart))
	mux.HandleFunc("GET /api/auth/me", handle(s.me))
	mux.HandleFunc("POST /api/auth/register", handle(s.auth("register")))
	mux.HandleFunc("POST /api/auth/login", handle(s.auth("login")))
	mux.HandleFunc("POST /api/auth/demo", handle(s.auth("demo")))
	mux.HandleFunc("POST /api/auth/logout", handle(s.logout))
	mux.HandleFunc("POST /api/checkout/quote", handle(s.quote))
	mux.HandleFunc("POST /api/checkout/commit", handle(s.checkout))
	mux.HandleFunc("GET /api/orders", handle(s.orderHistory))
	mux.HandleFunc("GET /api/orders/{id}", handle(s.orderDetails))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { fail(w, missing("This API route does not exist.")) })
	if static != nil {
		mux.Handle("/", spa(static))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
		if err := s.db.QueryRowContext(r.Context(), "SELECT title,description FROM home_collections WHERE id=?", id).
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
	err := s.db.QueryRowContext(ctx, "SELECT "+productFields+" FROM products p WHERE p.slug=?", slug).
		Scan(&p.Slug, &p.Title, &p.Platform, &p.Genre, &p.Edition, &p.Description, &p.Image, &p.Retail, &p.popularity)
	if errors.Is(err, sql.ErrNoRows) {
		return missing("This game is no longer in the marketplace.")
	}
	if err != nil {
		return err
	}
	offers, err := listOffers(ctx, s.db, " WHERE o.product_slug=?", slug)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"product": p, "offers": offers})
	return nil
}
