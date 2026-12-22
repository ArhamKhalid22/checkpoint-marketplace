package market

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"golang.org/x/oauth2"
)

// Exercise real OIDC verification against a disposable signing key. No network
// requests should leave the test process and the transport rejects other hosts.
func TestGoogleSignedCallbackAndExplicitLink(t *testing.T) {
	f := setup(t)
	f.server.services = Services{Origin: f.base, GoogleID: "test-client", GoogleSecret: "test-secret"}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", "fixture"))
	if err != nil {
		t.Fatal(err)
	}
	jwks, err := json.Marshal(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "fixture", Algorithm: "RS256", Use: "sig"}}})
	if err != nil {
		t.Fatal(err)
	}
	type flow struct{ nonce, challenge, email, subject string }
	flows := map[string]flow{}
	f.server.provider.Transport = testNetwork(func(r *http.Request) string {
		switch r.URL.Host + r.URL.Path {
		case "accounts.google.com/.well-known/openid-configuration":
			return `{"issuer":"https://accounts.google.com","jwks_uri":"https://fixture.invalid/jwks","id_token_signing_alg_values_supported":["RS256"]}`
		case "fixture.invalid/jwks":
			return string(jwks)
		case "oauth2.googleapis.com/token":
			data, ok := flows[r.FormValue("code")]
			if !ok || oauth2.S256ChallengeFromVerifier(r.FormValue("code_verifier")) != data.challenge || r.FormValue("client_id") != "test-client" {
				t.Error("wrong PKCE or client")
				return "{}"
			}
			tok, e := jwt.Signed(signer).Claims(map[string]any{"iss": "https://accounts.google.com", "aud": "test-client", "sub": data.subject, "exp": time.Now().Unix() + 180, "iat": time.Now().Unix(), "email": data.email, "email_verified": true, "nonce": data.nonce}).Serialize()
			if e != nil {
				t.Error(e)
			}
			out, _ := json.Marshal(map[string]string{"access_token": "fixture", "token_type": "Bearer", "id_token": tok})
			return string(out)
		default:
			t.Errorf("unexpected OIDC host %s", r.URL.Host)
			return "{}"
		}
	})
	client := buyer(t)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	next := ""
	attempt := func(email, subject string, link, wrongNonce bool, expected string) {
		t.Helper()
		var result struct{ URL string }
		f.send(client, "POST", "/api/auth/google", map[string]any{"next": next, "link": link, "password": "test-passphrase"}, "").want(t, 200, &result)
		uri, e := url.Parse(result.URL)
		if e != nil {
			t.Fatal(e)
		}
		q := uri.Query()
		state, nonce := q.Get("state"), q.Get("nonce")
		if wrongNonce {
			nonce = "invalid"
		}
		flows[state] = flow{nonce, q.Get("code_challenge"), email, subject}
		path := "/api/auth/google/callback?state=" + state + "&code=" + state
		r := f.send(client, "GET", path, nil, "")
		r.want(t, 303, nil)
		if loc := r.headers.Get("Location"); loc != expected {
			t.Fatalf("redirect %s, expected %s", loc, expected)
		}
		if r = f.send(client, "GET", path, nil, ""); r.headers.Get("Location") != "/signin?google=failed" {
			t.Fatal("callback replay allowed")
		}
	}
	const email = "oidc@example.test"
	attempt(email, "google-subject", false, true, "/signin?google=failed")
	f.send(client, "GET", "/api/account", nil, "").want(t, 401, nil)
	u := fixtureAccount(t, f, client, email)
	f.send(client, "POST", "/api/auth/logout", struct{}{}, "").want(t, 204, nil)
	attempt(email, "google-subject", false, false, "/signin?google=link")
	f.send(client, "GET", "/api/account", nil, "").want(t, 401, nil)
	f.send(client, "POST", "/api/auth/login", map[string]string{"email": email, "password": "test-passphrase"}, "").want(t, 200, nil)
	attempt(email, "google-subject", true, false, "/account")
	f.send(client, "POST", "/api/auth/logout", struct{}{}, "").want(t, 204, nil)
	attempt(email, "google-subject", false, false, "/orders")
	var profile struct {
		User             user
		Google, Verified bool
	}
	f.send(client, "GET", "/api/account", nil, "").want(t, 200, &profile)
	if profile.User.ID != u.ID || !profile.Google || !profile.Verified {
		t.Fatal("wrong linked account")
	}
	f.send(client, "POST", "/api/auth/logout", struct{}{}, "").want(t, 204, nil)
	next = "/checkout"
	attempt("fresh@example.test", "new-subject", false, false, "/checkout")
	f.send(client, "GET", "/api/account", nil, "").want(t, 200, &profile)
	if profile.User.ID == u.ID || !profile.Google || !profile.Verified {
		t.Fatal("wrong new account")
	}
	f.send(client, "POST", "/api/auth/logout", struct{}{}, "").want(t, 204, nil)
	next = "//example.invalid/checkout"
	attempt("fresh@example.test", "new-subject", false, false, "/orders")
}
