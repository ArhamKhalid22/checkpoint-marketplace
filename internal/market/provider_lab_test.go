package market

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stripe/stripe-go/v85/webhook"
	"golang.org/x/oauth2"
)

const labOrigin = "https://checkpoint-marketplace-lab.onrender.com"
const labGoogleID = "123-fixture.apps.googleusercontent.com"

func TestLabProviderSettings(t *testing.T) {
	for _, c := range []LabCredentials{
		{}, {GoogleID: labGoogleID}, {GoogleSecret: "secret"}, {GoogleID: "offline-client", GoogleSecret: "secret"},
		{StripeKey: "sk_test_fixture"}, {WebhookSecret: "whsec_fixture"},
		{StripeKey: "sk_live_fixture", WebhookSecret: "whsec_fixture"},
		{StripeKey: "rk_live_fixture", WebhookSecret: "whsec_fixture"},
		{StripeKey: "rk_test_", WebhookSecret: "whsec_fixture"},
		{StripeKey: "rk_test_fixture", WebhookSecret: ""},
		{StripeKey: "sk_test_fixture", WebhookSecret: "notasignature"},
		{GoogleID: labGoogleID, GoogleSecret: "secret", StripeKey: "pk_test_fixture", WebhookSecret: "whsec_fixture"},
	} {
		if _, e := c.services(labOrigin, ""); e == nil {
			t.Fatal("invalid provider settings accepted")
		}
	}
	for _, c := range []LabCredentials{{GoogleID: labGoogleID, GoogleSecret: "secret"}, {StripeKey: "sk_test_fixture", WebhookSecret: "whsec_fixture"}} {
		v, e := c.services(labOrigin, "")
		if e != nil || v.Merchant != "platform" || v.VaultKey == "" || !v.HostedLab {
			t.Fatal("complete pair not enabled", e)
		}
		if _, e = c.services("http://untrusted.invalid", ""); e == nil {
			t.Fatal("untrusted origin")
		}
	}
	if _, e := labDatabase("/tmp/other", labOrigin); e == nil {
		t.Fatal("wrong socket accepted")
	}
}

// Exercise the provider binary's actual routing, OAuth, Checkout and raw webhook.
// Only the two outbound HTTP dependencies are replaced, exclusively in this test.
func TestProviderLabGoogleToStripe(t *testing.T) {
	c := LabCredentials{GoogleID: labGoogleID, GoogleSecret: "client-secret-fixture", StripeKey: "rk_test_fixture", WebhookSecret: "whsec_fixture"}
	lab, e := openProviderLab(t.Context(), testDatabaseURL(t), labOrigin, ".", "", c)
	if e != nil {
		t.Fatal(e)
	}
	defer lab.Close()
	if lab.provider.Transport != nil {
		t.Fatal("unexpected transport override in provider app")
	}
	key, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	signer, e := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", "fixture"))
	if e != nil {
		t.Fatal(e)
	}
	encode := func(v any) string {
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	var q url.Values
	var ref string
	lab.provider.Transport = testNetwork(func(r *http.Request) string {
		switch r.URL.Host + r.URL.Path {
		case "accounts.google.com/.well-known/openid-configuration":
			return `{"issuer":"https://accounts.google.com","jwks_uri":"https://fixture.invalid/jwks","id_token_signing_alg_values_supported":["RS256"]}`
		case "fixture.invalid/jwks":
			return encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "fixture", Algorithm: "RS256", Use: "sig"}}})
		case "oauth2.googleapis.com/token":
			if r.FormValue("client_secret") != c.GoogleSecret || r.FormValue("code") != "fixture-code" || r.FormValue("redirect_uri") != labOrigin+"/api/auth/google/callback" || oauth2.S256ChallengeFromVerifier(r.FormValue("code_verifier")) != q.Get("code_challenge") {
				t.Error("wrong Google exchange")
			}
			raw, e := jwt.Signed(signer).Claims(map[string]any{"iss": "https://accounts.google.com", "aud": c.GoogleID, "email": "buyer@example.test", "sub": "fixture-buyer", "email_verified": true, "nonce": q.Get("nonce"), "exp": time.Now().Unix() + 90}).Serialize()
			if e != nil {
				t.Error(e)
			}
			return encode(map[string]string{"access_token": "fixture", "token_type": "Bearer", "id_token": raw})
		case "api.stripe.com/v1/checkout/sessions":
			sk, _, _ := r.BasicAuth()
			ref = r.FormValue("client_reference_id")
			if sk != c.StripeKey || r.Header.Get("Stripe-Account") != "" || r.Header.Get("Idempotency-Key") != "checkpoint-"+ref || r.FormValue("mode") != "payment" || r.FormValue("payment_method_types[0]") != "card" || r.FormValue("line_items[0][price_data][unit_amount]") != "1733" || r.FormValue("success_url") != labOrigin+"/payments?review="+ref || r.FormValue("cancel_url") != labOrigin+"/payments" {
				t.Error("wrong Stripe checkout request")
			}
			return encode(map[string]any{"id": "cs_test_fixture", "client_reference_id": ref, "livemode": false, "mode": "payment", "amount_total": 1733, "currency": "eur", "url": "https://checkout.stripe.com/c/pay/cs_test_fixture"})
		default:
			t.Error("unexpected provider host")
			return "{}"
		}
	})
	cookies := map[string]*http.Cookie{}
	send := func(method, path, body, origin, sig string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, labOrigin+path, strings.NewReader(body))
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		req.Header.Set("Content-Type", "application/json")
		if sig != "" {
			req.Header.Set("Stripe-Signature", sig)
		}
		for _, cookie := range cookies {
			req.AddCookie(cookie)
		}
		rr := httptest.NewRecorder()
		lab.ServeHTTP(rr, req)
		if rr.Code != want {
			t.Fatalf("%s %s returned %d, expected %d", method, strings.Split(path, "?")[0], rr.Code, want)
		}
		for _, cookie := range rr.Result().Cookies() {
			if !cookie.Secure || !cookie.HttpOnly {
				t.Fatal("insecure cookie")
			}
			if cookie.MaxAge < 0 {
				delete(cookies, cookie.Name)
			} else {
				cookies[cookie.Name] = cookie
			}
		}
		return rr
	}
	config := send("GET", "/api/config", "", "", "", 200).Body.String()
	for _, s := range []string{c.GoogleID, c.GoogleSecret, c.StripeKey, c.WebhookSecret, "simulation", "providerDemo"} {
		if strings.Contains(config, s) {
			t.Fatal("unexpected config field or exposed credentials")
		}
	}
	if !strings.Contains(config, `"googleMode":"oauth"`) || !strings.Contains(config, `"stripeMode":"test"`) {
		t.Fatal("wrong provider mode")
	}
	send("POST", "/api/auth/google", "{}", "https://wrong.invalid", "", 403)
	send("POST", "/api/auth/demo", "{}", labOrigin, "", 404)
	send("POST", "/api/checkout/commit", "{}", labOrigin, "", 403)
	send("GET", "/preview/pay/fixture", "", "", "", 404)
	send("GET", "/api/auth/preview/fixture", "", "", "", 404)
	var login struct{ URL string }
	rr := send("POST", "/api/auth/google", `{"next":"/checkout"}`, labOrigin, "", 200)
	if json.Unmarshal(rr.Body.Bytes(), &login) != nil {
		t.Fatal("no login")
	}
	u, e := url.Parse(login.URL)
	if e != nil || u.Host != "accounts.google.com" || u.Scheme != "https" {
		t.Fatal("invalid Google URL")
	}
	q = u.Query()
	if q.Get("client_id") != c.GoogleID || q.Get("redirect_uri") != labOrigin+"/api/auth/google/callback" || q.Get("code_challenge_method") != "S256" || q.Get("state") == "" || q.Get("nonce") == "" {
		t.Fatal("incomplete OAuth request")
	}
	rr = send("GET", "/api/auth/google/callback?state="+q.Get("state")+"&code=fixture-code", "", "", "", 303)
	if rr.Header().Get("Location") != "/checkout" || cookies[sessionName] == nil {
		t.Fatal("sign-up did not resume checkout")
	}
	rr = send("POST", "/api/checkout/quote", `{"region":"EU","offerIds":["neon-divide-cache"],"cartId":"62c90b92-8382-48e9-abd1-1bfa48782535"}`, labOrigin, "", 200)
	var quote struct {
		Token string `json:"token"`
	}
	if json.Unmarshal(rr.Body.Bytes(), &quote) != nil || quote.Token == "" {
		t.Fatal("missing quote")
	}
	rr = send("POST", "/api/stripe/checkout", encode(quote), labOrigin, "", 201)
	if !strings.Contains(rr.Body.String(), "https://checkout.stripe.com/c/pay/cs_test_fixture") || ref == "" {
		t.Fatal("not a Stripe checkout")
	}
	obj := map[string]any{"id": "cs_test_fixture", "mode": "payment", "livemode": false, "payment_status": "paid", "amount_total": 1733, "currency": "eur", "client_reference_id": ref, "payment_intent": "pi_test_fixture"}
	event := map[string]any{"id": "evt_fixture", "type": "checkout.session.completed", "created": time.Now().Unix(), "livemode": false, "data": map[string]any{"object": obj}}
	postEvent := func(secret string, want int) {
		t.Helper()
		body := encode(event) + "\n"
		signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: []byte(body), Secret: secret})
		send("POST", "/api/stripe/webhook", body, "", signed.Header, want)
	}
	postEvent("whsec_incorrect", 400)
	event["livemode"] = true
	postEvent(c.WebhookSecret, 400)
	event["livemode"] = false
	checkOrders := func(want int) {
		t.Helper()
		var orders struct{ Items []json.RawMessage }
		rr := send("GET", "/api/orders", "", "", "", 200)
		if json.Unmarshal(rr.Body.Bytes(), &orders) != nil || len(orders.Items) != want {
			t.Fatal("unexpected order count")
		}
	}
	checkOrders(0)
	postEvent(c.WebhookSecret, 204)
	postEvent(c.WebhookSecret, 204)
	checkOrders(1)
}
