package market

import (
	"bytes"
	"testing"
	"time"
)

func TestCreatorApprovalAndConsent(t *testing.T) {
	f := setup(t)
	a, b, c := buyer(t), buyer(t), f.demo(t)
	f.grant(t, fixtureAccount(t, f, a, "creator@example.test"), "admin")
	f.grant(t, fixtureAccount(t, f, b, "review@example.test"), "admin")
	const studio = "/api/studio"
	const review = studio + "?scope=review"
	const ref = "/api/attribution"
	page := map[string]any{"handle": "first-studio", "name": "Test studio", "bio": "A collection for testing", "developer": true, "picks": []string{"neon-divide"}, "evidence": "private/test-ref"}
	f.send(c, "POST", studio, page, "").want(t, 403, nil)
	f.send(a, "POST", studio, page, "").want(t, 204, nil)
	d := map[string]any{"handle": "first-studio", "decision": "approved", "version": 1}
	f.send(a, "POST", review, d, "").want(t, 409, nil)
	var public []map[string]any
	f.send(c, "GET", "/api/creators", nil, "").want(t, 200, &public)
	if len(public) > 0 {
		t.Fatal("draft published")
	}
	f.send(b, "POST", review, d, "").want(t, 204, nil)
	f.send(b, "POST", review, d, "").want(t, 409, nil)
	r := f.send(c, "GET", "/api/creators?handle=first-studio", nil, "")
	r.want(t, 200, &public)
	if len(public) != 1 || bytes.Contains(r.body, []byte("private")) || public[0]["developer"] != true {
		t.Fatal("profile disclosure")
	}
	consent := map[string]string{"action": "credit", "handle": "first-studio"}
	f.send(a, "POST", ref, consent, "").want(t, 409, nil)
	f.send(c, "POST", ref, consent, "").want(t, 204, nil)
	f.send(c, "POST", ref, consent, "").want(t, 409, nil)
	now := time.Now().Add(2 * time.Second)
	f.server.now = func() time.Time { return now }
	f.commit(c, f.quote(t, c, "EU", "neon-divide-cache"), "62c90b92-8382-48e9-abd1-1bfa48782535", "approve").want(t, 201, nil)
	var stats []struct{ Referrals, Orders int }
	f.send(a, "GET", studio, nil, "").want(t, 200, &stats)
	if len(stats) != 1 || stats[0].Referrals != 1 || stats[0].Orders != 1 {
		t.Fatalf("invalid counts %+v", stats)
	}
	f.send(c, "POST", ref, map[string]string{"action": "stop"}, "").want(t, 204, nil)
	var active map[string]any
	f.send(c, "GET", ref, nil, "").want(t, 200, &active)
	if len(active) != 0 {
		t.Fatal("consent remained active")
	}
}
