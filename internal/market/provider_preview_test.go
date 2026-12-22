package market

// This loopback-only browser fixture is compiled into the Go test binary only.
// It has no provider credentials and never accepts a user-supplied identity or amount.
import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stripe/stripe-go/v85/webhook"
	"golang.org/x/oauth2"
)

const previewStripeURL = "https://checkout.stripe.com/fixture/"

type previewGrant struct{ nonce, challenge, subject string }
type previewProviders struct {
	s      *Server
	app    http.Handler
	grants sync.Map
	signer jose.Signer
	jwks   string
}

func previewJSON(value any) string { b, _ := json.Marshal(value); return string(b) }
func previewSecret() string {
	data := make([]byte, 32)
	rand.Read(data)
	return base64.StdEncoding.EncodeToString(data)
}

func newPreview(t *testing.T, origin, assets string) *previewProviders {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", "local"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := Services{Origin: origin, GoogleID: "offline-client", GoogleSecret: previewSecret(), StripeKey: "sk_test_" + previewSecret(),
		WebhookSecret: "whsec_" + previewSecret(), VaultKey: previewSecret(), MFAKey: previewSecret(), Merchant: "platform", LegalName: "Checkpoint simulation"}
	s, err := Open(t.Context(), Config{DatabaseURL: testDatabaseURL(t), Services: cfg})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	p := &previewProviders{s: s, app: s.Handler(os.DirFS(assets)), signer: signer, jwks: previewJSON(jose.JSONWebKeySet{
		Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "local", Algorithm: "RS256", Use: "sig"}}})}
	s.provider.Transport = testNetwork(p.exchange)
	return p
}

// Provider requests stay in memory, including discovery, the code exchange and Checkout creation.
func (p *previewProviders) exchange(r *http.Request) string {
	switch r.URL.Host + r.URL.Path {
	case "accounts.google.com/.well-known/openid-configuration":
		return `{"issuer":"https://accounts.google.com","jwks_uri":"https://fixture.invalid/jwks","id_token_signing_alg_values_supported":["RS256"]}`
	case "fixture.invalid/jwks":
		return p.jwks
	case "oauth2.googleapis.com/token":
		g, ok := p.grants.LoadAndDelete(r.FormValue("code"))
		if !ok {
			return "{}"
		}
		flow := g.(previewGrant)
		if oauth2.S256ChallengeFromVerifier(r.FormValue("code_verifier")) != flow.challenge || r.FormValue("client_id") != p.s.services.GoogleID || r.FormValue("redirect_uri") != p.s.googleConfig().RedirectURL {
			return "{}"
		}
		tok, e := jwt.Signed(p.signer).Claims(map[string]any{"iss": "https://accounts.google.com", "aud": p.s.services.GoogleID, "sub": flow.subject,
			"exp": time.Now().Unix() + 120, "iat": time.Now().Unix(), "email": "preview-" + flow.subject[:12] + "@example.test", "email_verified": true, "nonce": flow.nonce}).Serialize()
		if e != nil {
			return "{}"
		}
		return previewJSON(map[string]string{"access_token": "local", "token_type": "Bearer", "id_token": tok})
	case "api.stripe.com/v1/checkout/sessions":
		ref := r.FormValue("client_reference_id")
		if ref == "" || r.FormValue("mode") != "payment" {
			return "{}"
		}
		total := 0
		for i := 0; ; i++ {
			prefix := fmt.Sprintf("line_items[%d]", i)
			if r.FormValue(prefix+"[quantity]") == "" {
				break
			}
			n, e := strconv.Atoi(r.FormValue(prefix + "[price_data][unit_amount]"))
			if e != nil || n <= 0 || r.FormValue(prefix+"[quantity]") != "1" || r.FormValue(prefix+"[price_data][currency]") != "eur" {
				return "{}"
			}
			total += n
		}
		return previewJSON(map[string]any{"id": "cs_test_" + ref, "url": previewStripeURL + ref, "mode": "payment", "livemode": false,
			"currency": "eur", "amount_total": total, "client_reference_id": ref})
	}
	return "{}"
}

func (p *previewProviders) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if "http://"+r.Host != p.s.services.Origin || (r.Method == "POST" && r.Header.Get("Origin") != p.s.services.Origin) {
		http.Error(w, "Open the local preview directly.", 403)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "strict-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
	path := r.URL.Path
	if strings.HasPrefix(path, "/api/auth/preview/") || strings.HasPrefix(path, "/preview/pay/") {
		if r.Method != "GET" && r.Method != "POST" {
			http.Error(w, "Method unavailable", 405)
			return
		}
		if r.Method == "POST" {
			r.Body = http.MaxBytesReader(w, r.Body, 1024)
			if r.ParseForm() != nil {
				http.Error(w, "Invalid choice", 400)
				return
			}
		}
		if strings.HasPrefix(path, "/api/auth/preview/") {
			p.consent(w, r, strings.TrimPrefix(path, "/api/auth/preview/"))
			return
		}
		p.payment(w, r, strings.TrimPrefix(path, "/preview/pay/"))
		return
	}
	switch path {
	case "/api/auth/google", "/api/config", "/api/stripe/checkout", "/api/payments":
		rr := httptest.NewRecorder()
		p.app.ServeHTTP(rr, r)
		for k, v := range rr.Header() {
			w.Header()[k] = v
		}
		data := rr.Body.Bytes()
		if rr.Code/100 == 2 {
			switch path {
			case "/api/config":
				var flags map[string]any
				if json.Unmarshal(data, &flags) != nil {
					http.Error(w, "No configuration", 500)
					return
				}
				flags["providerDemo"] = true
				data = []byte(previewJSON(flags))
			case "/api/auth/google":
				var start struct{ URL string }
				if json.Unmarshal(data, &start) != nil {
					http.Error(w, "Unavailable", 500)
					return
				}
				u, e := url.Parse(start.URL)
				if e != nil || u.Host != "accounts.google.com" || u.Query().Get("state") == "" {
					http.Error(w, "Invalid redirect", 500)
					return
				}
				data = []byte(previewJSON(map[string]string{"url": "/api/auth/preview/" + u.Query().Get("state")}))
			default:
				data = bytes.ReplaceAll(data, []byte(previewStripeURL), []byte("/preview/pay/"))
			}
		}
		w.WriteHeader(rr.Code)
		w.Write(data)
	default:
		p.app.ServeHTTP(w, r)
	}
}

func (p *previewProviders) consent(w http.ResponseWriter, r *http.Request, state string) {
	browser, e := r.Cookie("google_state")
	var nonce, verifier string
	if e != nil || p.s.db.QueryRowContext(r.Context(), `SELECT nonce,verifier FROM google_flows WHERE state_hash=$1 AND browser_hash=$2 AND expires>$3 AND link_session IS NULL`, hashText(state), hashText(browser.Value), time.Now().Unix()).Scan(&nonce, &verifier) != nil {
		http.Redirect(w, r, "/signin?google=failed", 303)
		return
	}
	if r.Method == "GET" {
		previewScreen.Execute(w, struct{ Google bool }{true})
		return
	}
	callback := "/api/auth/google/callback?state=" + url.QueryEscape(state)
	if r.PostForm.Get("choice") != "continue" {
		http.Redirect(w, r, callback, 303)
		return
	}
	// Bind the synthetic identity to one browser. Its opaque session cookie is never a real Google token.
	c, e := r.Cookie("preview_actor")
	if e != nil || len(c.Value) != 43 {
		c = &http.Cookie{Name: "preview_actor", Value: oauth2.GenerateVerifier(), HttpOnly: true, Path: "/api/auth/preview/", SameSite: http.SameSiteStrictMode}
		http.SetCookie(w, c)
	}
	subject := fmt.Sprintf("%x", hashText(c.Value))
	code := oauth2.GenerateVerifier()
	p.grants.Store(code, previewGrant{nonce, oauth2.S256ChallengeFromVerifier(verifier), subject})
	time.AfterFunc(2*time.Minute, func() { p.grants.Delete(code) })
	http.Redirect(w, r, callback+"&code="+url.QueryEscape(code), 303)
}

func (p *previewProviders) payment(w http.ResponseWriter, r *http.Request, id string) {
	u, e := p.s.requireUser(r)
	var amount int
	var session, state string
	if e != nil || p.s.db.QueryRowContext(r.Context(), "SELECT amount,session_id,status FROM sandbox_payments WHERE user_id=$1 AND id=$2", u.ID, id).Scan(&amount, &session, &state) != nil {
		http.NotFound(w, r)
		return
	}
	if state != "pending" {
		http.Redirect(w, r, "/payments", 303)
		return
	}
	if r.Method == "GET" {
		previewScreen.Execute(w, struct {
			Google bool
			Total  string
		}{false, fmt.Sprintf("€%d.%02d", amount/100, amount%100)})
		return
	}
	kind, paid := "", "unpaid"
	switch r.PostForm.Get("choice") {
	case "approve":
		kind = "checkout.session.completed"
		paid = "paid"
	case "fail":
		kind = "checkout.session.async_payment_failed"
	case "expire":
		kind = "checkout.session.expired"
	default:
		http.Error(w, "Choose an outcome", 400)
		return
	}
	obj := map[string]any{"id": session, "client_reference_id": id, "amount_total": amount, "currency": "eur", "mode": "payment", "payment_status": paid, "payment_intent": "pi_test_" + id, "livemode": false}
	payload := []byte(previewJSON(map[string]any{"id": "evt_local_" + id + kind, "type": kind, "created": time.Now().Unix(), "livemode": false, "data": map[string]any{"object": obj}}))
	signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: p.s.services.WebhookSecret})
	event := httptest.NewRequest("POST", "/api/stripe/webhook", bytes.NewReader(payload))
	event.Header.Set("Content-Type", "application/json")
	event.Header.Set("Stripe-Signature", signed.Header)
	rr := httptest.NewRecorder()
	p.app.ServeHTTP(rr, event)
	if rr.Code != 204 {
		http.Error(w, "Could not confirm the event. Check payment history.", 409)
		return
	}
	http.Redirect(w, r, "/payments?review="+url.QueryEscape(id), 303)
}

var previewScreen = template.Must(template.New("preview").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Checkpoint · Offline provider demo</title>
<style>
*{box-sizing:border-box}body{margin:0;background:#100d1c;color:#f9f8ff;font:16px/1.5 system-ui,sans-serif;min-height:100svh;display:grid;place-items:center;padding:18px}
main{width:min(100%,470px);padding:clamp(20px,5vw,36px);background:#201933;border:1px solid #49425e;border-radius:20px;box-shadow:0 24px 80px #080611}
b{color:#c3ff71;font-size:12px;letter-spacing:.11em}h1{font-size:clamp(30px,5vw,38px);letter-spacing:-.04em;line-height:1.1;margin:24px 0 0}
p{color:#d2cce3;margin:14px 0 24px}button,a{display:block;width:100%;margin-top:12px;font:inherit;font-weight:650;color:white;background:#312746;border-radius:10px;border:1px solid #605373;text-align:center;padding:12px;cursor:pointer}
button:first-of-type{background:#c3ff71;color:#121611;border-color:transparent}a{background:transparent;border:none;color:#dfcaff}button:hover,a:hover{filter:brightness(1.13)}:focus-visible{outline:3px solid white;outline-offset:3px}
</style></head><body><main><b>CHECKPOINT &nbsp; / &nbsp; OFFLINE DEMO</b>
<form method="post">
{{if .Google}}<h1>Google sign-up demo</h1>
<p>Use a synthetic identity for this browser. Checkpoint will create a local account or reopen your previous one. No data goes to Google.</p>
<button name="choice" value="continue">Continue as a test buyer</button>
<button name="choice" value="cancel">Cancel sign-in</button>
{{else}}<h1>Stripe Checkout demo</h1>
<p>Reserved total including listed fees. Choose a local test event. No card is required and no money moves.</p>
<button name="choice" value="approve">Simulate payment of {{.Total}}</button>
<button name="choice" value="fail">Simulate payment failure</button>
<button name="choice" value="expire">Expire and release stock</button>
<a href="/payments">Leave payment pending</a>{{end}}
</form></main></body></html>`))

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
