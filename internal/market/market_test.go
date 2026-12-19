package market

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fixture struct {
	server *Server
	base   string
}

func testDatabaseURL(t *testing.T) string {
	t.Helper()
	connection := os.Getenv("CHECKPOINT_TEST_DATABASE_URL")
	if connection == "" {
		t.Skip("set CHECKPOINT_TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	admin, err := sql.Open("pgx", connection)
	if err != nil {
		t.Fatal("invalid CHECKPOINT_TEST_DATABASE_URL")
	}
	t.Cleanup(func() { _ = admin.Close() })
	suffix, err := randomHex(8)
	if err != nil {
		t.Fatal(err)
	}
	schema := "checkpoint_test_" + suffix
	if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Error(err)
		}
	})
	address, err := url.Parse(connection)
	if err != nil || address.Host == "" {
		t.Fatal("use a PostgreSQL connection URL with a host")
	}
	options := address.Query()
	options.Set("search_path", schema+",public")
	address.RawQuery = options.Encode()
	return address.String()
}

func setup(t *testing.T) fixture {
	t.Helper()
	server, err := Open(context.Background(), Config{DatabaseURL: testDatabaseURL(t), QuoteSecret: "fixture-secret"})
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
		passport := receipt.Items[0].Passport
		if passport.SellerVerification != "unrecorded" || passport.SupplierProvenance != "unrecorded" ||
			passport.ProductRegion != "GLOBAL" || passport.Platform != "Steam" || passport.DeliveryStatus != "delivered" || passport.DeliveredAt == nil ||
			passport.SupplierName != nil || passport.InventoryBatch != nil {
			t.Fatalf("passport invented or omitted facts: %+v", passport)
		}
		res := f.commit(subject.client, subject.token, subject.key, "approve")
		res.want(t, 200, &replay)
		if res.headers.Get("Idempotent-Replay") != "true" || replay.ID != receipt.ID || replay.Items[0].Key != receipt.Items[0].Key ||
			!reflect.DeepEqual(replay.Items[0].Passport, receipt.Items[0].Passport) {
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

func TestKeyPassportReleasesReviewedSupplierAndBatch(t *testing.T) {
	f := setup(t)
	c := f.demo(t)
	sellerVerifiedAt := time.Now().Unix()
	provenanceReviewedAt := sellerVerifiedAt + 1
	if _, err := f.server.db.Exec(`UPDATE sellers SET verification_status='verified',verified_at=$1 WHERE id='level-cache'`, sellerVerifiedAt); err != nil {
		t.Fatal(err)
	}
	if _, err := f.server.db.Exec(`
		UPDATE inventory_keys SET supplier_name='Fixture Supplier',provenance_status='verified',
			provenance_reviewed_at=$1,batch_reference='fixture-batch-01'
		WHERE id=(SELECT id FROM inventory_keys WHERE offer_id='neon-divide-cache' AND order_id IS NULL ORDER BY id LIMIT 1)
	`, provenanceReviewedAt); err != nil {
		t.Fatal(err)
	}
	token := f.quote(t, c, "EU", "neon-divide-cache")
	var receipt order
	f.commit(c, token, "2ca34d9d-db10-429c-9a7a-f00e55d4174c", "approve").want(t, 201, &receipt)
	passport := receipt.Items[0].Passport
	if passport.SellerVerification != "verified" || passport.SellerVerifiedAt == nil || *passport.SellerVerifiedAt != sellerVerifiedAt ||
		passport.SupplierProvenance != "verified" || passport.SupplierName == nil || *passport.SupplierName != "Fixture Supplier" ||
		passport.ProvenanceReviewedAt == nil || *passport.ProvenanceReviewedAt != provenanceReviewedAt ||
		passport.InventoryBatch == nil || *passport.InventoryBatch != "fixture-batch-01" {
		t.Fatalf("reviewed passport data was not preserved: %+v", passport)
	}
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
	err := f.server.db.QueryRow("SELECT COUNT(*) FROM inventory_keys WHERE offer_id=$1 AND order_id IS NULL", regular).Scan(&available)
	if err != nil || available != 24 {
		t.Fatalf("stale multi-item payment changed stock: %d (%v)", available, err)
	}

	// A fee change is rejected even when the seller decreases the base price by the same amount.
	token = f.quote(t, a, "EU", regular)
	if _, err := f.server.db.Exec("UPDATE offers SET base_cents=base_cents-1,fee_cents=fee_cents+1 WHERE id=$1", regular); err != nil {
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
		CREATE FUNCTION simulate_receipt_failure() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			RAISE EXCEPTION 'receipt write interrupted';
		END;
		$$;
		CREATE TRIGGER simulate_receipt_failure BEFORE INSERT ON order_items
		FOR EACH ROW WHEN (NEW.position=1) EXECUTE FUNCTION simulate_receipt_failure()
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
	if _, err := f.server.db.Exec("DROP TRIGGER simulate_receipt_failure ON order_items"); err != nil {
		t.Fatal(err)
	}
	var receipt, replay order
	f.commit(c, token, checkoutKey, "approve").want(t, 201, &receipt)
	f.commit(c, token, checkoutKey, "approve").want(t, 200, &replay)
	if len(receipt.Items) != 2 || len(replay.Items) != 2 || replay.ID != receipt.ID ||
		!reflect.DeepEqual(replay.Items, receipt.Items) {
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

func TestAuthAttemptLimitIsSharedAndWindowed(t *testing.T) {
	f := setup(t)
	request := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	allowed := int32(0)
	var wg sync.WaitGroup
	for range 24 {
		wg.Go(func() {
			ok, err := f.server.allowAuthAttempt(request, "email:shared@example.test", 12)
			if err != nil {
				t.Errorf("record auth attempt: %v", err)
				return
			}
			if ok {
				atomic.AddInt32(&allowed, 1)
			}
		})
	}
	wg.Wait()
	if allowed != 12 {
		t.Fatalf("allowed %d attempts, want exactly 12", allowed)
	}
	rows, err := f.server.db.Query("SELECT key_hash, attempts FROM auth_attempt_buckets")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var buckets int
	for rows.Next() {
		var digest []byte
		var attempts int
		if err := rows.Scan(&digest, &attempts); err != nil {
			t.Fatal(err)
		}
		if len(digest) != 32 || attempts != 12 {
			t.Fatalf("unexpected rate limit row: digest length %d, attempts %d", len(digest), attempts)
		}
		buckets++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if buckets != 1 {
		t.Fatalf("stored %d buckets, want one", buckets)
	}
	f.server.now = func() time.Time { return time.Now().Add(61 * time.Second) }
	if ok, err := f.server.allowAuthAttempt(request, "email:shared@example.test", 12); err != nil || !ok {
		t.Fatalf("expired window did not reset: allowed=%v err=%v", ok, err)
	}
}

func TestClientIPUsesTrustedRenderHeader(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	request.RemoteAddr = "10.0.0.12:1000"
	request.Header.Set("X-Forwarded-For", "198.51.100.45")
	if got := clientIP(request); got != "10.0.0.12" {
		t.Fatalf("untrusted forwarded header selected client IP %q", got)
	}
	request.Header.Set("CF-Connecting-IP", "203.0.113.8")
	if got := clientIP(request); got != "203.0.113.8" {
		t.Fatalf("Render client IP header returned %q", got)
	}
	request.Header.Set("CF-Connecting-IP", "invalid")
	if got := clientIP(request); got != "10.0.0.12" {
		t.Fatalf("invalid trusted header should fall back to socket IP, got %q", got)
	}
}

func TestOppositeCartOrderAndConcurrentReplay(t *testing.T) {
	f := setup(t)
	first := "neon-divide-vault"
	second := "ashfall-protocol-vault"
	a, b := f.demo(t), f.demo(t)
	firstQuote, secondQuote := f.quote(t, a, "EU", first, second), f.quote(t, b, "EU", second, first)
	type payment struct {
		buyer  *http.Client
		quote  string
		key    string
		result reply
	}
	payments := []payment{
		{buyer: a, quote: firstQuote, key: "4da34d9d-db10-429c-9a7a-f00e55d4174c"},
		{buyer: b, quote: secondQuote, key: "430e74e4-c26d-4cfd-a71b-e3539e94f3bf"},
		{buyer: a, quote: firstQuote, key: "4da34d9d-db10-429c-9a7a-f00e55d4174c"},
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range payments {
		wg.Go(func() {
			<-start
			p := &payments[i]
			p.result = f.commit(p.buyer, p.quote, p.key, "approve")
		})
	}
	close(start)
	wg.Wait()

	// The repeated buyer's two concurrent requests return one fresh receipt and one replay.
	var a0, a1, other order
	fresh, replay := payments[0].result, payments[2].result
	if fresh.status == 200 {
		fresh, replay = replay, fresh
	}
	fresh.want(t, 201, &a0)
	replay.want(t, 200, &a1)
	payments[1].result.want(t, 201, &other)
	if a0.ID != a1.ID || a0.Items[0].Key != a1.Items[0].Key || a0.Items[1].Key != a1.Items[1].Key {
		t.Fatal("simultaneous replay must return the original order and keys")
	}
	codes := map[string]bool{}
	for _, item := range append(a0.Items, other.Items...) {
		if codes[item.Key] {
			t.Fatal("two fulfilled orders share a key")
		}
		codes[item.Key] = true
	}
	if len(codes) != 4 {
		t.Fatal("expected four distinct keys across two orders")
	}
}

func TestLockedOfferDoesNotBlockUnrelatedCheckout(t *testing.T) {
	f := setup(t)
	client := f.demo(t)
	quote := f.quote(t, client, "EU", "ashfall-protocol-vault")
	tx, err := f.server.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("SELECT id FROM offers WHERE id=$1 FOR NO KEY UPDATE", "neon-divide-vault"); err != nil {
		t.Fatal(err)
	}
	client.Timeout = 3 * time.Second
	f.commit(client, quote, "78659be0-fc62-43bd-8777-126ce5e1566b", "approve").want(t, 201, nil)
}

func TestRequestValidationAndReadiness(t *testing.T) {
	f := setup(t)
	c := buyer(t)
	const sha = "0123456789abcdef0123456789abcdef01234567"
	for _, spec := range []struct{ input, want string }{
		{"", ""}, {"bad", ""}, {sha[:39] + "z", ""}, {sha, sha},
	} {
		f.server.services.Revision = spec.input
		res := f.send(c, "GET", "/healthz", nil, "")
		res.want(t, 200, nil)
		if res.headers.Get("X-Checkpoint-Revision") != spec.want || res.headers.Get("Cache-Control") != "no-store" {
			t.Fatal("invalid public deployment metadata")
		}
	}
	offerResponse := f.send(c, "GET", "/api/products/neon-divide", nil, "")
	offerResponse.want(t, 200, nil)
	if bytes.Contains(offerResponse.body, []byte(`"rating"`)) || bytes.Contains(offerResponse.body, []byte(`"sales"`)) {
		t.Fatal("fictional seller performance metrics must not leave the API")
	}
	f.send(c, "GET", "/api/products?max=-1", nil, "").want(t, 400, nil)
	f.send(c, "GET", "/api/products?region=INVALID", nil, "").want(t, 400, nil)
	f.send(c, "POST", "/api/auth/demo", json.RawMessage("null"), "").want(t, 400, nil)
	f.send(c, "POST", "/api/cart", map[string]any{"offerIds": []string{"a", "a"}, "region": "EU"}, "").want(t, 400, nil)
	f.send(c, "POST", "/api/cart", map[string]any{"offerIds": []string{}, "region": "EU", "priceCents": 1}, "").want(t, 400, nil)
	if err := f.server.Close(); err != nil {
		t.Fatal(err)
	}
	f.send(c, "GET", "/healthz", nil, "").want(t, 503, nil)
}

func TestSearchRankingUnit(t *testing.T) {
	if normalize("  Néon--DÍVIDE  ") != "neon divide" {
		t.Fatal("normalization should strip accents and collapse punctuation")
	}
	exact := searchScore("neon divide", "neon divide")
	prefix := searchScore("neon divide", "neon div")
	typo := searchScore("neon divide", "neon dvie")
	if exact <= prefix || prefix <= typo || typo <= 0 || searchScore("neon divide", "hollow circuit") != 0 {
		t.Fatal("a full title, prefix, typo and unrelated query should have descending relevance")
	}
}

func TestSignupRollsBackIfSessionCannotBeSaved(t *testing.T) {
	f := setup(t)
	c := buyer(t)
	cred := map[string]string{"email": "new-buyer@example.test", "password": "long-demo-passphrase"}
	_, err := f.server.db.Exec(`
		CREATE FUNCTION reject_session() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			RAISE EXCEPTION 'session write interrupted';
		END;
		$$;
		CREATE TRIGGER reject_session BEFORE INSERT ON sessions
		FOR EACH ROW EXECUTE FUNCTION reject_session()
	`)
	if err != nil {
		t.Fatal(err)
	}
	f.send(c, "POST", "/api/auth/register", cred, "").want(t, 500, nil)
	var users int
	if err := f.server.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&users); err != nil || users != 0 {
		t.Fatalf("failed registration left %d accounts: %v", users, err)
	}
	if _, err := f.server.db.Exec("DROP TRIGGER reject_session ON sessions"); err != nil {
		t.Fatal(err)
	}
	f.send(c, "POST", "/api/auth/register", cred, "").want(t, 200, nil)
}

func TestWriteOriginPolicy(t *testing.T) {
	f := setup(t)
	c := buyer(t)
	for _, item := range []struct {
		origin string
		status int
	}{
		{f.base, 200},
		{"https" + f.base[4:], 403},
		{"http://other.example.test", 403},
	} {
		req, err := http.NewRequest("POST", f.base+"/api/cart", bytes.NewBufferString(`{"offerIds":[],"region":"EU"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", item.origin)
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != item.status {
			t.Fatalf("origin %q: want %d, got %d", item.origin, item.status, res.StatusCode)
		}
	}
}

func TestAssistantRequiresProviderConfigurationAndValidQuestion(t *testing.T) {
	f := setup(t)
	c := buyer(t)
	f.send(c, "POST", "/api/support/assistant", map[string]string{"message": "What can I buy?"}, "").want(t, http.StatusServiceUnavailable, nil)
	f.send(c, "POST", "/api/support/assistant", map[string]string{"message": "x"}, "").want(t, http.StatusBadRequest, nil)
}

func TestAssistantRejectsInvalidInputBeforeUsingDatabase(t *testing.T) {
	for _, payload := range []string{
		`{"message":"x","language":"en"}`,
		`{"message":"How do I pay?","language":"fr"}`,
	} {
		s := &Server{}
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/api/support/assistant", bytes.NewBufferString(payload))
		if err := s.supportAssistant(w, r); err == nil {
			t.Fatalf("expected invalid input error for %s", payload)
		} else if apiErr, ok := err.(*fault); !ok || apiErr.Status != http.StatusBadRequest {
			t.Fatalf("expected HTTP 400 fault for %s, got %v", payload, err)
		}
	}
}

func TestCartRevisionReusesOrderAcrossQuotesAndAllowsNewPurchase(t *testing.T) {
	f := setup(t)
	var clock atomic.Int64
	clock.Store(time.Now().Unix())
	f.server.now = func() time.Time { return time.Unix(clock.Load(), 0) }
	c := f.demo(t)
	const offer = "neon-divide-cache"
	const cartID = "62c90b92-8382-48e9-abd1-1bfa48782535"
	const nextCartID = "ff5c809a-661d-4594-903a-40cf26a91c47"

	quote := func(client *http.Client, id string) string {
		t.Helper()
		var result struct{ Token string }
		f.send(client, "POST", "/api/checkout/quote", map[string]any{
			"region": "EU", "offerIds": []string{offer}, "cartId": id,
		}, "").want(t, 200, &result)
		return result.Token
	}
	q1, q2 := quote(c, cartID), quote(c, cartID)
	if q1 == q2 {
		t.Fatal("expected independently issued quotes")
	}
	var first, replay order
	f.commit(c, q1, "b95e0f8e-ba87-4236-a223-2d8d561ff419", "approve").want(t, 201, &first)
	clock.Add(int64(quoteLife/time.Second) + 1)
	second := f.commit(c, q2, "f68d9a30-710a-4073-8d81-7c385ce78222", "approve")
	second.want(t, 200, &replay)
	if second.headers.Get("Idempotent-Replay") != "true" || replay.ID != first.ID || replay.Items[0].Key != first.Items[0].Key {
		t.Fatal("the second quote for the same cart did not replay the first receipt")
	}
	var ownOrders struct{ Items []order }
	f.send(c, "GET", "/api/orders", nil, "").want(t, 200, &ownOrders)
	if len(ownOrders.Items) != 1 {
		t.Fatalf("same cart produced %d orders", len(ownOrders.Items))
	}
	var next, other order
	f.commit(c, quote(c, nextCartID), "c3704a45-4dd7-4e99-9215-e96844afc6e8", "approve").want(t, 201, &next)
	otherBuyer := f.demo(t)
	f.commit(otherBuyer, q2, "15ef56b4-7331-497f-81ff-b7c1bcab2203", "approve").want(t, 403, nil)
	f.commit(otherBuyer, quote(otherBuyer, cartID), "3e72cbf9-b685-4397-a2d9-17827b6bc9d9", "approve").want(t, 201, &other)
	if next.ID == first.ID || other.ID == first.ID || next.Items[0].Key == first.Items[0].Key || other.Items[0].Key == first.Items[0].Key {
		t.Fatal("a new cart or different buyer should receive a distinct receipt and key")
	}
}

func TestCatalogReturnsRegionOfLowestAvailablePrice(t *testing.T) {
	f := setup(t)
	c := buyer(t)
	for _, scope := range []struct {
		query, offerRegion string
		price              int
	}{
		{"", "UK", 1699},
		{"&region=EU", "EU", 1733},
		{"&region=NA", "GLOBAL", 1899},
	} {
		var result struct{ Items []product }
		f.send(c, "GET", "/api/products?q=Neon+Divide"+scope.query, nil, "").want(t, 200, &result)
		if len(result.Items) != 1 {
			t.Fatalf("expected one title for %q", scope.query)
		}
		p := result.Items[0]
		if p.Price == nil || *p.Price != scope.price || p.PriceRegion == nil || *p.PriceRegion != scope.offerRegion {
			t.Fatalf("wrong price or price region for %q", scope.query)
		}
	}
}
