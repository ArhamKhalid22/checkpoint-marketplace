package market

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fixture struct {
	server *Server
	base   string
}

func setup(t *testing.T) fixture {
	t.Helper()
	server, err := Open(context.Background(), Config{DBPath: filepath.Join(t.TempDir(), "test.db"), QuoteSecret: "fixture-secret"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	httpServer := httptest.NewServer(server.Handler(nil))
	t.Cleanup(httpServer.Close)
	return fixture{server, httpServer.URL}
}

func buyer(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar, Timeout: 10 * time.Second}
}

type reply struct {
	status  int
	headers http.Header
	body    []byte
	err     error
}

func (f fixture) send(client *http.Client, method, path string, body any, key string) reply {
	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return reply{err: err}
		}
		payload = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, f.base+path, payload)
	if err != nil {
		return reply{err: err}
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	response, err := client.Do(req)
	if err != nil {
		return reply{err: err}
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	return reply{response.StatusCode, response.Header, data, err}
}

func (res reply) want(t *testing.T, status int, out any) {
	t.Helper()
	if res.err != nil {
		t.Fatal(res.err)
	}
	if res.status != status {
		t.Fatalf("want HTTP %d, got %d: %s", status, res.status, res.body)
	}
	if out != nil {
		if err := json.Unmarshal(res.body, out); err != nil {
			t.Fatalf("parse response: %v (%s)", err, res.body)
		}
	}
}

func (f fixture) demo(t *testing.T) *http.Client {
	t.Helper()
	c := buyer(t)
	f.send(c, "POST", "/api/auth/demo", struct{}{}, "").want(t, 200, nil)
	return c
}

func (f fixture) quote(t *testing.T, c *http.Client, region string, ids ...string) string {
	t.Helper()
	var response struct{ Token string }
	f.send(c, "POST", "/api/checkout/quote", cartRequest{ids, region}, "").want(t, 200, &response)
	return response.Token
}

func (f fixture) commit(c *http.Client, token, key, payment string) reply {
	return f.send(c, "POST", "/api/checkout/commit", map[string]string{"token": token, "payment": payment}, key)
}

func TestLastKeyRaceAndRetry(t *testing.T) {
	f := setup(t)
	a, b := f.demo(t), f.demo(t)
	offer := "neon-divide-last-key"
	tokenA, tokenB := f.quote(t, a, "EU", offer), f.quote(t, b, "EU", offer)
	type attempt struct {
		client     *http.Client
		token, key string
		response   reply
	}
	attempts := []attempt{
		{client: a, token: tokenA, key: "d7290b60-09d8-4357-9e05-499a8cf218bd"},
		{client: b, token: tokenB, key: "498859bc-fe5f-45a0-81d0-06e55c3bb6af"},
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range attempts {
		wg.Go(func() {
			<-start
			req := &attempts[i]
			req.response = f.commit(req.client, req.token, req.key, "approve")
		})
	}
	close(start)
	wg.Wait()
	winners, losers := 0, 0
	for _, subject := range attempts {
		if subject.response.err != nil {
			t.Fatal(subject.response.err)
		}
		if subject.response.status == 409 {
			losers++
			var result struct{ Code string }
			subject.response.want(t, 409, &result)
			if result.Code != "cart_changed" {
				t.Fatalf("expected a stale cart, got %q", result.Code)
			}
			var orders struct{ Items []order }
			f.send(subject.client, "GET", "/api/orders", nil, "").want(t, 200, &orders)
			if len(orders.Items) != 0 {
				t.Fatal("losing buyer has an order")
			}
			continue
		}
		winners++
		var receipt, replay order
		subject.response.want(t, 201, &receipt)
		if len(receipt.Items) != 1 || receipt.Items[0].Key == "" {
			t.Fatal("expected exactly one digital key")
		}
		res := f.commit(subject.client, subject.token, subject.key, "approve")
		res.want(t, 200, &replay)
		if res.headers.Get("Idempotent-Replay") != "true" || replay.ID != receipt.ID || replay.Items[0].Key != receipt.Items[0].Key {
			t.Fatal("retry failed to replay the original order and key")
		}
		f.commit(subject.client, subject.token, subject.key, "decline").want(t, 409, nil)
		f.send(buyer(t), "GET", "/api/orders/"+receipt.ID, nil, "").want(t, 401, nil)
		other := a
		if subject.client == a {
			other = b
		}
		f.send(other, "GET", "/api/orders/"+receipt.ID, nil, "").want(t, 404, nil)
	}
	if winners != 1 || losers != 1 {
		t.Fatalf("wanted exactly one winner and one loser, got %d and %d", winners, losers)
	}
	t.Log("Two buyers, one key: 201 + 409. Same request replayed the same receipt and key.")
}

func TestCheckoutRechecksStockFeesAndRegion(t *testing.T) {
	f := setup(t)
	a, b := f.demo(t), f.demo(t)
	regular, last := "ashfall-protocol-vault", "neon-divide-last-key"
	key := func(n int) string { return fmt.Sprintf("%032x", n) }

	f.send(buyer(t), "POST", "/api/checkout/quote", cartRequest{[]string{regular}, "EU"}, "").want(t, 401, nil)
	f.send(a, "POST", "/api/checkout/quote", cartRequest{[]string{"ashfall-protocol-cache"}, "NA"}, "").want(t, 409, nil)

	token := f.quote(t, a, "EU", regular, last)
	f.commit(a, token, key(1), "decline").want(t, 402, nil)
	f.commit(b, f.quote(t, b, "EU", last), key(2), "approve").want(t, 201, nil)
	f.commit(a, token, key(3), "approve").want(t, 409, nil)
	var available int
	err := f.server.db.QueryRow("SELECT COUNT(*) FROM inventory_keys WHERE offer_id=? AND order_id IS NULL", regular).Scan(&available)
	if err != nil || available != 24 {
		t.Fatalf("stale multi-item payment changed stock: %d (%v)", available, err)
	}

	// A fee change is rejected even when the seller decreases the base price by the same amount.
	token = f.quote(t, a, "EU", regular)
	if _, err := f.server.db.Exec("UPDATE offers SET base_cents=base_cents-1,fee_cents=fee_cents+1 WHERE id=?", regular); err != nil {
		t.Fatal(err)
	}
	f.commit(a, token, key(4), "approve").want(t, 409, nil)
	f.commit(a, f.quote(t, a, "EU", regular), key(5), "approve").want(t, 201, nil)
}

func TestQuoteExpiryDoesNotHideCommittedOrders(t *testing.T) {
	f := setup(t)
	var clock atomic.Int64
	clock.Store(time.Now().Unix())
	f.server.now = func() time.Time { return time.Unix(clock.Load(), 0) }
	c := f.demo(t)
	first := f.quote(t, c, "EU", "neon-divide-vault")
	second := f.quote(t, c, "EU", "ashfall-protocol-vault")
	const firstKey = "5c8998e9-ef20-4b54-8464-b33c4cb94d4a"
	const secondKey = "d922d622-ff5c-481b-8b84-e135abbe8daa"
	f.commit(c, first, firstKey, "approve").want(t, 201, nil)
	f.commit(c, first, "e0ad5b2b-f003-4e27-b80c-f7fc32224591", "approve").want(t, 409, nil)
	clock.Add(int64(quoteLife/time.Second) + 1)
	f.commit(c, second, secondKey, "approve").want(t, 409, nil)
	f.commit(c, first, firstKey, "approve").want(t, 200, nil)
}

func TestPartialFulfillmentRollsBackEveryClaim(t *testing.T) {
	f := setup(t)
	c := f.demo(t)
	first, second := "neon-divide-vault", "ashfall-protocol-vault"
	token := f.quote(t, c, "EU", first, second)
	const checkoutKey = "de0c0a99-f1fe-4107-8cb7-c503c4be79b7"
	_, err := f.server.db.Exec(`
		CREATE TRIGGER simulate_receipt_failure BEFORE INSERT ON order_items
		WHEN NEW.position=1 BEGIN SELECT RAISE(ABORT, 'receipt write interrupted'); END
	`)
	if err != nil {
		t.Fatal(err)
	}
	f.commit(c, token, checkoutKey, "approve").want(t, 500, nil)
	var claimed, storedOrders int
	err = f.server.db.QueryRow("SELECT COUNT(*) FROM inventory_keys WHERE order_id IS NOT NULL").Scan(&claimed)
	if err != nil || claimed != 0 {
		t.Fatalf("interrupted payment left %d claimed keys: %v", claimed, err)
	}
	err = f.server.db.QueryRow("SELECT COUNT(*) FROM orders").Scan(&storedOrders)
	if err != nil || storedOrders != 0 {
		t.Fatalf("interrupted payment left %d orders: %v", storedOrders, err)
	}
	if _, err := f.server.db.Exec("DROP TRIGGER simulate_receipt_failure"); err != nil {
		t.Fatal(err)
	}
	var receipt, replay order
	f.commit(c, token, checkoutKey, "approve").want(t, 201, &receipt)
	f.commit(c, token, checkoutKey, "approve").want(t, 200, &replay)
	if len(receipt.Items) != 2 || len(replay.Items) != 2 || replay.ID != receipt.ID ||
		replay.Items[0] != receipt.Items[0] || replay.Items[1] != receipt.Items[1] {
		t.Fatal("retry must restore the same receipt and line order")
	}
}

func TestCatalogSearchAndOfferPrice(t *testing.T) {
	f := setup(t)
	guest := buyer(t)
	for _, q := range []string{"neon+div", "neon+dvie", "N%C3%A9on", "divide+neon"} {
		var result struct{ Items []product }
		f.send(guest, "GET", "/api/products?q="+q+"&platform=Steam&region=EU", nil, "").want(t, 200, &result)
		if len(result.Items) != 1 || result.Items[0].Slug != "neon-divide" || result.Items[0].Price == nil || *result.Items[0].Price != 1733 {
			t.Fatalf("unexpected result for %q: %+v", q, result.Items)
		}
	}
	var result struct{ Items []product }
	f.send(guest, "GET", "/api/products?platform=Xbox&region=EU&max=900&sort=price-asc", nil, "").want(t, 200, &result)
	if len(result.Items) != 1 || result.Items[0].Slug != "hollow-circuit" {
		t.Fatalf("catalog filters returned %+v", result.Items)
	}
}

func TestRegisterSignOutAndSignBackIn(t *testing.T) {
	f := setup(t)
	c := buyer(t)
	creds := map[string]string{"email": "reviewer@example.test", "password": "reusable-test-passphrase"}
	var first, second struct{ User user }
	registered := f.send(c, "POST", "/api/auth/register", creds, "")
	registered.want(t, 200, &first)
	raw := registered.headers.Get("Set-Cookie")
	if !bytes.Contains([]byte(raw), []byte("HttpOnly")) || !bytes.Contains([]byte(raw), []byte("SameSite=Lax")) {
		t.Fatal("missing session cookie flags")
	}
	f.send(c, "POST", "/api/auth/logout", struct{}{}, "").want(t, 204, nil)
	f.send(c, "GET", "/api/orders", nil, "").want(t, 401, nil)
	f.send(c, "POST", "/api/auth/login", creds, "").want(t, 200, &second)
	if first.User.ID == "" || second.User.ID != first.User.ID {
		t.Fatal("sign-in issued the wrong user")
	}
}
