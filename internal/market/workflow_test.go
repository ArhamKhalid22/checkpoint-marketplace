package market

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func (f fixture) grant(t *testing.T, u user, role string) {
	f.exec(t, "UPDATE users SET role=$1,verified_at=1,mfa_secret=$2 WHERE id=$3", role, []byte("test enrollment"), u.ID)
	f.exec(t, "UPDATE sessions SET second_factor=true WHERE user_id=$1", u.ID)
}
func TestSupportOwnershipAndStaffNotes(t *testing.T) {
	f := setup(t)
	a, b, c := f.demo(t), f.demo(t), buyer(t)
	staff := fixtureAccount(t, f, c, "staff@example.test")
	var purchase order
	f.commit(a, f.quote(t, a, "EU", "neon-divide-cache"), "62c90b92-8382-48e9-abd1-1bfa48782535", "approve").want(t, 201, &purchase)
	request := map[string]any{"category": "refund", "message": "Please review this test order", "order": purchase.ID}
	f.send(b, "POST", "/api/tickets", request, "").want(t, 404, nil)
	var ticket struct{ ID string }
	f.send(a, "POST", "/api/tickets", request, "").want(t, 201, &ticket)
	reply := map[string]any{"id": ticket.ID, "message": "other account"}
	f.send(b, "POST", "/api/tickets", reply, "").want(t, 404, nil)
	reply["internal"] = true
	reply["message"] = "staff-only note"
	reply["priority"] = "high"
	reply["status"] = "pending"
	f.send(a, "POST", "/api/tickets", reply, "").want(t, 403, nil)
	const queue = "/api/tickets?scope=staff"
	f.exec(t, "UPDATE users SET role='support' WHERE id=$1", staff.ID)
	f.send(c, "GET", queue, nil, "").want(t, 403, nil)
	f.grant(t, staff, "support")
	f.send(c, "POST", queue, reply, "").want(t, 201, nil)
	reply["internal"] = false
	reply["message"] = "public reply"
	f.send(c, "POST", queue, reply, "").want(t, 201, nil)
	for _, test := range []struct {
		client           *http.Client
		path             string
		private, visible bool
	}{{a, "/api/tickets", false, true}, {b, "/api/tickets", false, false}, {c, queue, true, true}} {
		r := f.send(test.client, "GET", test.path, nil, "")
		r.want(t, 200, nil)
		if bytes.Contains(r.body, []byte("staff-only note")) != test.private || bytes.Contains(r.body, []byte("public reply")) != test.visible || bytes.Contains(r.body, []byte(purchase.Items[0].Key)) {
			t.Fatal("ticket boundary")
		}
	}
}
func TestAssistantReturnsOnlyPublicRecords(t *testing.T) {
	f := setup(t)
	c := f.demo(t)
	const path = "/api/support/assistant"
	for _, item := range []struct{ message, language, region, expected string }{
		{"Why is payment pending?", "en", "EU", "Open Payments"}, {"Will this work in my country?", "en", "EU", "country check"}, {"Can I get a refund?", "en", "EU", "refund request"}, {"Neon Divide", "en", "EU", "17.33"}, {"Neon Divide", "lt", "UK", "16.99"}, {"Kaip tapti patvirtintu pardavėju?", "lt", "EU", "paraišką"},
	} {
		r := f.send(c, "POST", path, map[string]any{"message": item.message, "language": item.language, "region": item.region, "local": true}, "")
		r.want(t, 200, nil)
		if !strings.Contains(string(r.body), item.expected) {
			t.Fatalf("answer: %s", r.body)
		}
	}
	f.server.openAIAPIKey = "fixture"
	f.server.openAIModel = "fixture"
	f.server.assistantClient.Transport = testNetwork(func(r *http.Request) string {
		data, _ := io.ReadAll(r.Body)
		if r.URL.Host != "api.openai.com" || bytes.Contains(data, []byte("DEMO-")) || !bytes.Contains(data, []byte(`"store":false`)) || r.Header.Get("Cookie") != "" {
			t.Error("wrong context")
		}
		choice := "refund"
		if bytes.Contains(data, []byte("invent")) {
			choice = "refund approved!"
		}
		answer, _ := json.Marshal(map[string]string{"id": choice})
		payload, _ := json.Marshal(map[string]any{"status": "completed", "output": []any{map[string]any{"type": "message", "content": []any{map[string]string{"type": "output_text", "text": string(answer)}}}}})
		return string(payload)
	})
	for _, test := range []struct{ q, match string }{{"Refund possible?", "refund request"}, {"invent policy", "Cannot match"}} {
		r := f.send(c, "POST", path, map[string]string{"message": test.q}, "")
		r.want(t, 200, nil)
		if !bytes.Contains(r.body, []byte(test.match)) {
			t.Fatalf("unsafe or inaccurate result %s", r.body)
		}
	}
	f.send(c, "POST", path, map[string]string{"message": "DEMO-00000-00000000"}, "").want(t, 400, nil)
}
func TestSellerConnectReviewAndCompatibility(t *testing.T) {
	f := setup(t)
	a, b := buyer(t), buyer(t)
	u := fixtureAccount(t, f, a, "seller@example.test")
	admin := fixtureAccount(t, f, b, "admin@example.test")
	const base = "/api/sellers/"
	body := map[string]string{"name": "Test business", "country": "LT", "type": "company", "evidence": "test-file"}
	f.send(a, "POST", base+"apply", body, "").want(t, 403, nil)
	f.grant(t, u, "customer")
	f.grant(t, admin, "admin")
	f.send(a, "POST", base+"apply", body, "").want(t, 204, nil)
	f.server.services.StripeKey = "sk_test_fixture"
	f.server.provider.Transport = testNetwork(func(r *http.Request) string {
		switch r.URL.Path {
		case "/v1/accounts":
			return `{"id":"acct_example"}`
		case "/v1/account_links":
			return `{"url":"https://connect.stripe.com/example"}`
		case "/v1/accounts/acct_example":
			return `{"id":"acct_example","requirements":{"currently_due":[],"pending_verification":[]},"charges_enabled":true,"payouts_enabled":true,"capabilities":{"transfers":"active","card_payments":"active"}}`
		}
		t.Error("unexpected endpoint")
		return "{}"
	})
	f.send(a, "POST", base+"onboard", struct{}{}, "").want(t, 200, nil)
	review := map[string]string{"id": u.ID, "seller": "level-cache", "decision": "approved"}
	f.send(a, "POST", base+"review", review, "").want(t, 403, nil)
	f.send(b, "POST", base+"review", review, "").want(t, 400, nil)
	f.send(a, "POST", base+"refresh", struct{}{}, "").want(t, 204, nil)
	f.send(b, "POST", base+"review", review, "").want(t, 204, nil)
	const offer = "neon-divide-cache"
	check := func(country, account, platform, status string) {
		t.Helper()
		var result struct{ Status string }
		f.send(a, "POST", "/api/compatibility", map[string]string{"offer": offer, "country": country, "account": account, "platform": platform}, "").want(t, 200, &result)
		if result.Status != status {
			t.Fatalf("got %s expected %s", result.Status, status)
		}
	}
	check("LT", "LT", "Steam", "unknown")
	check("LT", "LT", "Xbox", "mismatch")
	f.exec(t, "UPDATE inventory_keys SET batch_reference='batch-test',provenance_status='pending' WHERE offer_id=$1", offer)
	f.send(a, "GET", "/api/batches", nil, "").want(t, 403, nil)
	res := f.send(b, "GET", "/api/batches", nil, "")
	res.want(t, 200, nil)
	if !bytes.Contains(res.body, []byte("batch-test")) || bytes.Contains(res.body, []byte("DEMO-")) {
		t.Fatal("review queue exposed keys or missing batch")
	}
	batch := map[string]any{"offer": offer, "batch": "batch-test", "label": "Test", "evidence": "private/test", "decision": "verified", "countries": []string{"LT", "GB"}, "accounts": []string{"LT"}, "validUntil": f.server.now().Unix() + 1000}
	f.send(a, "POST", "/api/batches/review", batch, "").want(t, 403, nil)
	f.send(b, "POST", "/api/batches/review", batch, "").want(t, 200, nil)
	check("LT", "LT", "Steam", "match")
	check("GB", "GB", "Steam", "mismatch")
	check("FR", "LT", "Steam", "mismatch")
	batch["decision"] = "rejected"
	f.send(b, "POST", "/api/batches/review", batch, "").want(t, 200, nil)
	check("LT", "LT", "Steam", "unavailable")
}
