package market

import (
	"fmt"
	"net/http"
	"testing"
)

func TestWatchCrossingAndPrivacy(t *testing.T) {
	f := setup(t)
	a, b := f.demo(t), f.demo(t)
	observe := func() {
		t.Helper()
		if e := f.server.observe(t.Context()); e != nil {
			t.Fatal(e)
		}
	}
	observe()
	watch := map[string]any{"slug": "neon-divide", "region": "EU", "target": 1700, "action": "save"}
	update := func() { t.Helper(); f.send(a, "POST", "/api/watch", watch, "").want(t, 204, nil) }
	feed := func(c *http.Client, items, alerts int) int {
		t.Helper()
		var got struct {
			Items  []struct{ Target int }
			Alerts []struct {
				ID   int
				Seen bool
			}
		}
		f.send(c, "GET", "/api/watch", nil, "").want(t, 200, &got)
		if len(got.Items) != items || len(got.Alerts) != alerts {
			t.Fatalf("watch response %+v", got)
		}
		if alerts == 0 {
			return 0
		}
		return got.Alerts[0].ID
	}
	f.send(buyer(t), "GET", "/api/watch", nil, "").want(t, 401, nil)
	update()
	feed(a, 1, 0)
	f.exec(t, "UPDATE offers SET base_cents=1641 WHERE id='neon-divide-cache'")
	observe()
	observe()
	update()
	id := feed(a, 1, 1)
	feed(b, 0, 0)
	for c, code := range map[*http.Client]int{a: 204, b: 404} {
		f.send(c, "POST", "/api/watch", map[string]any{"action": "read", "alert": id}, "").want(t, code, nil)
	}
	f.exec(t, "UPDATE offers SET base_cents=1800 WHERE id='neon-divide-cache'")
	observe()
	f.exec(t, "UPDATE offers SET base_cents=1630 WHERE id='neon-divide-cache'")
	observe()
	feed(a, 1, 2)
	for region, n := range map[string]int{"EU": 4, "UK": 1} {
		var h struct{ Points []struct{ Total int } }
		f.send(a, "GET", "/api/prices/neon-divide?region="+region, nil, "").want(t, 200, &h)
		if len(h.Points) != n {
			t.Fatalf("%s history %+v", region, h)
		}
	}
	watch["request"] = true
	update()
	observe()
	feed(a, 1, 2)
	watch["target"] = 0
	f.send(a, "POST", "/api/watch", watch, "").want(t, 400, nil)
	watch["action"] = "remove"
	update()
	feed(a, 0, 0)
}
func TestOutcomeEvidence(t *testing.T) {
	f := setup(t)
	c := f.demo(t)
	for _, n := range []int{19, 20} {
		f.exec(t, "INSERT INTO seller_outcomes SELECT 'ref-'||x,'level-cache',extract(epoch FROM now())::bigint-5,true,x=1,true FROM generate_series(1,$1::int) x ON CONFLICT DO NOTHING", n)
		var got map[string]struct{ Sample, Disputed int }
		f.send(c, "GET", "/api/performance/neon-divide", nil, "").want(t, 200, &got)
		if n < 20 && len(got) != 0 || n == 20 && (got["neon-divide-cache"].Sample != 20 || got["neon-divide-cache"].Disputed != 1) {
			t.Fatal(fmt.Sprint(got))
		}
	}
}

func TestPurchaseRequestRequiresCurrentReview(t *testing.T) {
	f := setup(t)
	shopper, shop, moderator := f.demo(t), buyer(t), buyer(t)
	f.approved(t, shop, "merchant@example.test", "level-cache")
	f.grant(t, fixtureAccount(t, f, moderator, "moderator@example.test"), "moderator")
	watch := map[string]any{"slug": "neon-divide", "region": "EU", "target": 1800, "request": true, "action": "save"}
	f.send(shopper, "POST", "/api/watch", watch, "").want(t, 204, nil)
	count := func(want int) {
		t.Helper()
		if e := f.server.observe(t.Context()); e != nil {
			t.Fatal(e)
		}
		var got struct{ Count int }
		f.send(shopper, "GET", "/api/watch/unread", nil, "").want(t, 200, &got)
		if got.Count != want {
			t.Fatalf("expected %d, got %d", want, got.Count)
		}
	}
	count(0)
	f.exec(t, "UPDATE sellers SET verification_status='verified',verified_at=1 WHERE id='level-cache'")
	count(0)
	f.exec(t, "UPDATE inventory_keys SET batch_reference='batch-test',provenance_status='pending' WHERE offer_id='neon-divide-cache'")
	batch := map[string]any{"offer": "neon-divide-cache", "batch": "batch-test", "label": "Test", "evidence": "private/test", "decision": "verified", "countries": []string{"LT"}, "accounts": []string{"LT"}, "validUntil": f.server.now().Unix() + 1000}
	f.send(moderator, "POST", "/api/batches/review", batch, "").want(t, 200, nil)
	count(1)
	count(1)
	var feed struct{ Items []struct{ MatchOffer string } }
	f.send(shopper, "GET", "/api/watch", nil, "").want(t, 200, &feed)
	if len(feed.Items) != 1 || feed.Items[0].MatchOffer != "neon-divide-cache" {
		t.Fatalf("wrong offer %+v", feed)
	}
	f.exec(t, "UPDATE watches SET request_until=1")
	count(1)
	feed.Items = nil
	f.send(shopper, "GET", "/api/watch", nil, "").want(t, 200, &feed)
	if len(feed.Items) != 1 || feed.Items[0].MatchOffer != "" {
		t.Fatal("expired request matched")
	}
}
