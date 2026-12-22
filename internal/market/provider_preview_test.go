//go:build showcase

package market

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"testing"
	"time"
)

func newPreview(t *testing.T, origin, assets string) *previewProviders {
	t.Helper()
	p, e := openSimulation(t.Context(), testDatabaseURL(t), origin, assets, "")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { p.s.Close() })
	return p
}

func TestProviderPreview(t *testing.T) {
	port := os.Getenv("CHECKPOINT_PREVIEW_PORT")
	if port == "" {
		p := newPreview(t, "http://localhost:18195", ".")
		for _, host := range []string{"localhost:18195", "example.invalid"} {
			rr := httptest.NewRecorder()
			p.ServeHTTP(rr, httptest.NewRequest("GET", "http://"+host+"/api/config", nil))
			if host == "example.invalid" && rr.Code != 403 {
				t.Fatal("untrusted host")
			}
			if host != "example.invalid" && (rr.Code != 200 || !strings.Contains(rr.Body.String(), `"providerDemo":true`)) {
				t.Fatal("missing demo flag")
			}
		}
		rr := httptest.NewRecorder()
		p.ServeHTTP(rr, httptest.NewRequest("POST", "http://localhost:18195/api/auth/google", nil))
		if rr.Code != 403 {
			t.Fatal("missing origin allowed")
		}
		return
	}
	if port != "18192" && port != "18195" {
		t.Fatal("use a dedicated preview port")
	}
	assets := os.Getenv("CHECKPOINT_PREVIEW_WEB")
	if _, e := os.Stat(assets + "/index.html"); assets == "" || e != nil {
		t.Fatal("set CHECKPOINT_PREVIEW_WEB to the built storefront")
	}
	p := newPreview(t, "http://localhost:"+port, assets)
	ctx, stop := signal.NotifyContext(t.Context(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	server := &http.Server{Addr: "127.0.0.1:" + port, Handler: p, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second}
	done := make(chan struct{})
	go func() { defer close(done); p.s.Monitor(ctx) }()
	go func() { <-ctx.Done(); server.Close() }()
	t.Log("Offline preview at " + p.s.services.Origin)
	err := server.ListenAndServe()
	stop()
	<-done
	if err != http.ErrServerClosed {
		t.Fatal(err)
	}
}

func TestHostedDemoBoundaries(t *testing.T) {
	const origin = "https://demo.onrender.com"
	p := newPreview(t, origin, ".")
	request := func(method, path, source string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, origin+path, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", source)
		rr := httptest.NewRecorder()
		p.ServeHTTP(rr, req)
		return rr
	}
	config := request("GET", "/api/config", origin)
	if !strings.Contains(config.Body.String(), `"hostedDemo":true`) || !strings.Contains(config.Body.String(), `"providerDemo":true`) {
		t.Fatal("missing hosted demo indicators")
	}
	for _, path := range []string{"/api/auth/login", "/api/auth/demo", "/api/auth/register", "/api/stripe/webhook", "/api/checkout/commit", "/api/sellers/apply"} {
		if got := request("POST", path, origin).Code; got != 404 {
			t.Errorf("%s returned %d", path, got)
		}
	}
	if request("POST", "/api/auth/google", "https://elsewhere.invalid").Code != 403 {
		t.Fatal("cross-origin start accepted")
	}
	start := request("POST", "/api/auth/google", origin)
	if start.Code != 200 || !strings.Contains(start.Body.String(), `"url":"/api/auth/preview/`) {
		t.Fatalf("expected same-site demo URL, got %d", start.Code)
	}
	cookies := start.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].Name != "google_state" {
		t.Fatal("unsafe state cookie")
	}
	if err := p.releaseExpired(t.Context()); err != nil {
		t.Fatal(err)
	}
}
