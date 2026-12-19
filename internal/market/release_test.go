package market

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/stripe/stripe-go/v85/webhook"
)

type testNetwork func(*http.Request) string

func (fn testNetwork) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(fn(r))), Header: http.Header{"Content-Type": {"application/json"}}}, nil
}
func fixtureAccount(t *testing.T, f fixture, client *http.Client, email string) user {
	t.Helper()
	var result struct{ User user }
	f.send(client, "POST", "/api/auth/register", map[string]string{"email": email, "password": "test-passphrase"}, "").want(t, 200, &result)
	return result.User
}

func (f fixture) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, e := f.server.db.Exec(query, args...); e != nil {
		t.Fatal(e)
	}
}
func (f fixture) secure(t *testing.T) {
	f.server.services.MFAKey = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32))
	f.server.services.VaultKey = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	if e := f.server.protectInventory(context.Background()); e != nil {
		t.Fatal(e)
	}
}
func TestAccountBoundariesAndFactorReplay(t *testing.T) {
	f := setup(t)
	f.secure(t)
	a, b, other := buyer(t), buyer(t), buyer(t)
	u := fixtureAccount(t, f, a, "active@example.test")
	fixtureAccount(t, f, other, "other@example.test")
	cred := map[string]string{"email": u.Email, "password": "test-passphrase"}
	f.send(b, "POST", "/api/auth/login", cred, "").want(t, 200, nil)
	var account struct {
		Sessions []struct {
			ID      string
			Current bool
		}
		Events []any
	}
	f.send(a, "GET", "/api/account", nil, "").want(t, 200, &account)
	if len(account.Sessions) != 2 || len(account.Events) != 2 {
		t.Fatal("missing account history")
	}
	for _, v := range account.Sessions {
		if !v.Current {
			f.send(other, "POST", "/api/account/revoke", map[string]string{"device": v.ID}, "").want(t, 404, nil)
			f.send(a, "POST", "/api/account/revoke", map[string]string{"device": v.ID}, "").want(t, 200, nil)
		}
	}
	f.send(b, "GET", "/api/orders", nil, "").want(t, 401, nil)
	var setup struct{ Secret string }
	f.send(a, "POST", "/api/account/enroll", map[string]string{"password": cred["password"]}, "").want(t, 200, &setup)
	code, e := totp.GenerateCode(setup.Secret, f.server.now())
	if e != nil {
		t.Fatal(e)
	}
	var res struct{ Codes []string }
	f.send(a, "POST", "/api/account/enable", map[string]string{"password": cred["password"], "code": code}, "").want(t, 200, &res)
	if len(res.Codes) != 8 {
		t.Fatal("missing recovery codes")
	}
	f.send(b, "POST", "/api/auth/login", cred, "").want(t, 401, nil)
	cred["code"] = code
	f.send(b, "POST", "/api/auth/login", cred, "").want(t, 401, nil)
	cred["code"] = res.Codes[0]
	f.send(b, "POST", "/api/auth/login", cred, "").want(t, 200, nil)
	f.send(buyer(t), "POST", "/api/auth/login", cred, "").want(t, 401, nil)
	f.send(a, "POST", "/api/account/logout-all", struct{}{}, "").want(t, 200, nil)
	for _, c := range []*http.Client{a, b} {
		f.send(c, "GET", "/api/orders", nil, "").want(t, 401, nil)
	}
}

func TestEmailVerificationResetAndOAuthState(t *testing.T) {
	f := setup(t)
	a := buyer(t)
	f.server.services = Services{Origin: f.base, GoogleID: "client", GoogleSecret: "test", MailFrom: "test@example.test", ResendKey: "test"}
	mail := make(chan string, 3)
	f.server.provider.Transport = testNetwork(func(r *http.Request) string {
		var msg struct{ Text string }
		if r.URL.Host != "api.resend.com" || json.NewDecoder(r.Body).Decode(&msg) != nil {
			t.Error("unexpected mail")
			return "{}"
		}
		mail <- msg.Text
		return `{"id":"fixture"}`
	})
	u := fixtureAccount(t, f, a, "registered@example.test")
	next := func(kind string) string {
		select {
		case m := <-mail:
			matches := regexp.MustCompile("#" + kind + "=([a-f0-9]{64})").FindStringSubmatch(m)
			if len(matches) == 2 {
				return matches[1]
			}
		case <-time.After(time.Second):
		}
		t.Fatal("missing action link")
		return ""
	}
	verify := map[string]string{"kind": "verify", "token": next("verify")}
	f.send(buyer(t), "POST", "/api/auth/redeem", verify, "").want(t, 403, nil)
	f.send(a, "POST", "/api/account/enroll", map[string]string{"password": "test-passphrase"}, "").want(t, 403, nil)
	f.send(a, "POST", "/api/auth/redeem", verify, "").want(t, 204, nil)
	f.send(a, "POST", "/api/auth/redeem", verify, "").want(t, 400, nil)
	var link struct{ URL string }
	f.send(a, "POST", "/api/auth/google", map[string]any{"link": true, "password": "bad"}, "").want(t, 403, nil)
	f.send(a, "POST", "/api/auth/google", struct{}{}, "").want(t, 200, &link)
	parsed, e := url.Parse(link.URL)
	if e != nil || parsed.Query().Get("nonce") == "" || parsed.Query().Get("code_challenge_method") != "S256" {
		t.Fatal("missing OIDC protections")
	}
	a.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp := f.send(a, "GET", "/api/auth/google/callback?state=wrong&code=x", nil, "")
	resp.want(t, 303, nil)
	if resp.headers.Get("Location") != "/signin?google=failed" {
		t.Fatal("bad callback")
	}
	f.send(a, "POST", "/api/auth/forgot", map[string]string{"email": "unregistered@example.test"}, "").want(t, 202, nil)
	f.send(a, "POST", "/api/auth/forgot", map[string]string{"email": u.Email}, "").want(t, 202, nil)
	reset := map[string]string{"kind": "reset", "token": next("reset"), "password": "new-passphrase"}
	f.send(a, "POST", "/api/auth/redeem", reset, "").want(t, 204, nil)
	f.send(a, "GET", "/api/account", nil, "").want(t, 401, nil)
	f.send(a, "POST", "/api/auth/redeem", reset, "").want(t, 400, nil)
	f.send(a, "POST", "/api/auth/login", map[string]string{"email": u.Email, "password": reset["password"]}, "").want(t, 200, nil)
}
func TestSandboxPaymentLifecycle(t *testing.T) {
	for _, mode := range []string{"platform", "seller", "expired", "failed"} {
		t.Run(mode, func(t *testing.T) {
			f := setup(t)
			f.secure(t)
			a := buyer(t)
			u := fixtureAccount(t, f, a, "sandbox@example.test")
			other := f.demo(t)
			f.exec(t, "UPDATE users SET verified_at=1 WHERE id=$1", u.ID)
			f.server.services.StripeKey = "sk_test_fixture"
			f.server.services.WebhookSecret = "whsec_fixture"
			f.server.services.Merchant = "platform"
			f.server.services.Origin = f.base
			account := ""
			if mode == "seller" {
				account = "acct_fixture"
				f.server.services.Merchant = mode
				f.exec(t, `INSERT INTO merchant_applications(user_id,legal_name,country,business_type,evidence_ref,account,seller_id,decision,checked_at,enabled)
  VALUES($1,'Sandbox','LT','company','fixture',$2,'level-cache','approved',$3,true)`, u.ID, account, time.Now().Unix())
			}
			f.server.provider.Transport = testNetwork(func(r *http.Request) string {
				if r.URL.Host != "api.stripe.com" || r.Header.Get("Stripe-Account") != account || r.Header.Get("Idempotency-Key") == "" {
					t.Error("unexpected Stripe target")
				}
				if r.URL.Path == "/v1/refunds" {
					return `{"id":"re_test"}`
				}
				if r.FormValue("line_items[0][price_data][unit_amount]") != "1733" || r.FormValue("line_items[0][price_data][currency]") != "eur" {
					t.Error("incorrect provider amount")
				}
				return fmt.Sprintf(`{"id":"cs_test_fixture","client_reference_id":%q,"livemode":false,"amount_total":1733,"currency":"eur","url":"https://checkout.stripe.com/c/pay/cs_test_fixture"}`, r.FormValue("client_reference_id"))
			})
			// The first physical key is ineligible. Stock and the actual hold must agree.
			f.exec(t, `UPDATE inventory_keys SET provenance_status='rejected',provenance_reviewed_at=1
                WHERE id=(SELECT min(id) FROM inventory_keys WHERE offer_id='neon-divide-cache')`)
			var q struct{ Token string }
			f.send(a, "POST", "/api/checkout/quote", map[string]any{"region": "EU", "offerIds": []string{"neon-divide-cache"}, "cartId": "62c90b92-8382-48e9-abd1-1bfa48782535"}, "").want(t, 200, &q)
			f.commit(a, q.Token, "62c90b92-8382-48e9-abd1-1bfa48782535", "approve").want(t, 403, nil)
			f.send(a, "POST", "/api/stripe/checkout", map[string]any{"token": q.Token, "amount": 1}, "").want(t, 400, nil)
			f.send(other, "POST", "/api/stripe/checkout", q, "").want(t, 403, nil)
			var payment struct{ ID string }
			f.send(a, "POST", "/api/stripe/checkout", q, "").want(t, 201, &payment)
			f.send(a, "POST", "/api/stripe/checkout", q, "").want(t, 200, nil)
			check := func(expected, holds int) {
				var count, h int
				if e := f.server.db.QueryRow("SELECT (SELECT count(*) FROM orders),count(*) FROM inventory_keys WHERE hold IS NOT NULL").Scan(&count, &h); e != nil || count != expected || h != holds {
					t.Fatalf("orders=%d held=%d err=%v", count, h, e)
				}
			}
			check(0, 1)
			var eligible bool
			if err := f.server.db.QueryRow("SELECT EXISTS(SELECT 1 FROM eligible_inventory WHERE hold=$1)", payment.ID).Scan(&eligible); err != nil || !eligible {
				t.Fatal("reserved an ineligible key", err)
			}
			obj := map[string]any{"id": "cs_test_fixture", "mode": "payment", "livemode": false, "payment_status": "paid", "amount_total": 1733, "currency": "eur", "client_reference_id": payment.ID, "payment_intent": "pi_test"}
			send := func(id, kind string, expected int) {
				t.Helper()
				payload, _ := json.Marshal(map[string]any{"id": id, "type": kind, "created": time.Now().Unix(), "account": account, "livemode": false, "data": map[string]any{"object": obj}})
				signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: f.server.services.WebhookSecret})
				req, _ := http.NewRequest("POST", f.base+"/api/stripe/webhook", bytes.NewReader(payload))
				req.Header.Set("Content-Type", "application/json")
				if id != "unsigned" {
					req.Header.Set("Stripe-Signature", signed.Header)
				}
				res, e := a.Do(req)
				if e != nil {
					t.Fatal(e)
				}
				defer res.Body.Close()
				if res.StatusCode != expected {
					data, _ := io.ReadAll(res.Body)
					t.Fatalf("event %s status %d: %s", id, res.StatusCode, data)
				}
			}
			const complete = "checkout.session.completed"
			send("unsigned", complete, 400)
			obj["amount_total"] = 1
			send("wrong", complete, 400)
			obj["amount_total"] = 1733
			obj["payment_status"] = "unpaid"
			send("pending", complete, 204)
			check(0, 1)
			if mode == "expired" || mode == "failed" {
				kind := "checkout.session.expired"
				if mode == "failed" {
					kind = "checkout.session.async_payment_failed"
				}
				send(mode, kind, 204)
				check(0, 0)
				return
			}
			obj["payment_status"] = "paid"
			send("event", complete, 204)
			send("event", complete, 204)
			send("event2", "checkout.session.async_payment_succeeded", 204)
			check(1, 0)
			var data struct {
				Items []struct {
					OrderID  string
					Refunded int
					Dispute  string
				}
			}
			f.send(a, "GET", "/api/payments", nil, "").want(t, 200, &data)
			if len(data.Items) != 1 || data.Items[0].OrderID == "" {
				t.Fatal("missing payment")
			}
			var purchase order
			f.send(a, "GET", "/api/orders/"+data.Items[0].OrderID, nil, "").want(t, 200, &purchase)
			if purchase.PaymentMode != mode || purchase.Merchant == "" {
				t.Fatal("missing sandbox merchant on receipt")
			}
			if !strings.HasPrefix(purchase.Items[0].Key, "DEMO-") {
				t.Fatal("delivery did not decrypt key")
			}
			if bytes.Contains(f.send(a, "GET", "/api/orders", nil, "").body, []byte("DEMO-")) {
				t.Fatal("history exposed codes")
			}
			f.send(other, "GET", "/api/orders/"+purchase.ID, nil, "").want(t, 404, nil)
			f.send(other, "GET", "/api/payments?scope=finance", nil, "").want(t, 403, nil)
			f.send(other, "POST", "/api/stripe/refund", struct{}{}, "").want(t, 403, nil)
			finance := buyer(t)
			f.grant(t, fixtureAccount(t, f, finance, "finance@example.test"), "finance")
			req := map[string]any{"id": payment.ID, "amount": 900}
			const refundPath = "/api/stripe/refund"
			const rid = "12c90b92-8382-48e9-abd1-1bfa48782535"
			f.send(finance, "POST", refundPath, req, rid).want(t, 202, nil)
			f.send(finance, "POST", refundPath, req, rid).want(t, 202, nil)
			f.send(finance, "POST", refundPath, req, "22c90b92-8382-48e9-abd1-1bfa48782535").want(t, 409, nil)
			req["amount"] = 901
			f.send(finance, "POST", refundPath, req, rid).want(t, 409, nil)
			obj["amount_refunded"] = 900
			send("partial", "charge.refunded", 204)
			obj["amount_refunded"] = 600
			send("old", "charge.refunded", 204)
			obj["status"] = "lost"
			send("dispute", "charge.dispute.closed", 204)
			f.send(a, "GET", "/api/payments", nil, "").want(t, 200, &data)
			if data.Items[0].Refunded != 900 || data.Items[0].Dispute != "lost" {
				t.Fatal("incorrect reconciliation")
			}
		})
	}
}
func TestSandboxConfiguration(t *testing.T) {
	if (Services{Origin: "https://shop.example", Merchant: "platform", StripeKey: "sk_live_forbidden", WebhookSecret: "whsec_test", VaultKey: "test"}).validate(true) == nil {
		t.Fatal("live payment enabled")
	}
	f := setup(t)
	f.secure(t)
	f.server.services.VaultKey = ""
	if f.server.protectInventory(context.Background()) == nil {
		t.Fatal("silent vault downgrade")
	}
}

func TestMixedCartChargeBoundary(t *testing.T) {
	f := setup(t)
	f.secure(t)
	client := buyer(t)
	u := fixtureAccount(t, f, client, "mixed@example.test")
	f.exec(t, "UPDATE users SET verified_at=1 WHERE id=$1", u.ID)
	f.server.services.StripeKey = "sk_test_fixture"
	f.server.services.Merchant = "seller"
	f.server.services.Origin = f.base
	f.server.provider.Transport = testNetwork(func(r *http.Request) string {
		if r.Header.Get("Stripe-Account") != "" || r.FormValue("line_items[1][quantity]") != "1" || r.FormValue("payment_intent_data[application_fee_amount]") != "" {
			t.Error("wrong multi-seller payment routing")
		}
		return fmt.Sprintf(`{"id":"cs_test_mixed","client_reference_id":%q,"livemode":false,"amount_total":3632,"currency":"eur","url":"https://checkout.stripe.com/c/pay/cs_test_mixed"}`, r.FormValue("client_reference_id"))
	})
	var q struct{ Token string }
	cart := map[string]any{"offerIds": []string{"neon-divide-cache", "neon-divide-vault"}, "region": "EU", "cartId": "37c90b92-8382-48e9-abd1-1bfa48782535"}
	f.send(client, "POST", "/api/checkout/quote", cart, "").want(t, 200, &q)
	f.send(client, "POST", "/api/stripe/checkout", q, "").want(t, 400, nil)
	f.server.services.Merchant = "platform"
	var payment struct{ ID string }
	f.send(client, "POST", "/api/stripe/checkout", q, "").want(t, 201, &payment)
	var sellers, total, held int
	err := f.server.db.QueryRow("SELECT count(*),sum(base_cents+listed_fee_cents),(SELECT count(*) FROM inventory_keys WHERE hold=$1) FROM sandbox_shares WHERE payment_id=$1", payment.ID).Scan(&sellers, &total, &held)
	if err != nil || sellers != 2 || total != 3632 || held != 2 {
		t.Fatalf("sellers=%d total=%d holds=%d err=%v", sellers, total, held, err)
	}
}
