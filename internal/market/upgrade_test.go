package market

import (
	"context"
	"database/sql"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Start at the original published schema with a delivered key and an active
// session. Never read or modify the deployed database.
func TestUpgradePublishedDemo(t *testing.T) {
	ctx := context.Background()
	config := Config{DatabaseURL: testDatabaseURL(t)}
	old, err := sql.Open("pgx", config.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, e := old.ExecContext(ctx, query, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec("CREATE TABLE schema_migrations(version TEXT PRIMARY KEY,checksum TEXT NOT NULL,applied_at TIMESTAMPTZ NOT NULL DEFAULT now())")
	for _, file := range []string{"001_initial.sql", "002_trigram_search.sql", "003_cart_checkout.sql"} {
		name := "migrations/" + file
		body, e := migrations.ReadFile(name)
		if e != nil {
			t.Fatal(e)
		}
		exec(string(body))
		exec("INSERT INTO schema_migrations(version,checksum) VALUES($1,$2)", name, fmt.Sprintf("%x", hashText(string(body))))
	}
	if err = seed(ctx, old); err != nil {
		t.Fatal(err)
	}
	const userID = "be7c0e0e052c0842968ae2269ca55380"
	const receipt = "130905d75d5ba1a5d2445228"
	raw := strings.Repeat("a", 64)
	exec("INSERT INTO users VALUES($1,'legacy@example.test',$2,1)", userID, []byte(demoPasswordMarker))
	exec("INSERT INTO sessions VALUES($1,$2,extract(epoch FROM now())::bigint+3600)", hashText(raw), userID)
	exec("INSERT INTO orders(id,user_id,request_key,request_hash,quote_nonce,created_at,region,total_cents) VALUES($1,$2,'test',$3,'old',2,'EU',1733)", receipt, userID, hashText("old"))
	var code string
	var keyID int64
	if err = old.QueryRow("UPDATE inventory_keys SET order_id=$1 WHERE id=(SELECT min(id) FROM inventory_keys WHERE offer_id='neon-divide-cache') RETURNING id,code", receipt).Scan(&keyID, &code); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO order_items VALUES($1,'neon-divide-cache',$2,'neon-divide','Neon Divide','Level Cache','Steam','EU','/art/neon-divide.webp',1674,59,0)`, receipt, keyID)
	config.Services.MFAKey = base64.StdEncoding.EncodeToString(hashText("temporary mfa"))
	verify := func(protected bool) {
		t.Helper()
		s, e := Open(ctx, config)
		if e != nil {
			t.Fatal(e)
		}
		defer s.Close()
		server := httptest.NewServer(s.Handler(nil))
		defer server.Close()
		f := fixture{s, server.URL}
		client := buyer(t)
		req, _ := http.NewRequest("GET", server.URL, nil)
		client.Jar.SetCookies(req.URL, []*http.Cookie{{Name: sessionName, Value: raw, Path: "/"}})
		var got order
		f.send(client, "GET", "/api/orders/"+receipt, nil, "").want(t, 200, &got)
		if len(got.Items) != 1 || got.Items[0].Key != code || got.Items[0].Passport.DeliveryStatus != "delivered" || got.Total != 1733 {
			t.Fatal("original receipt changed after upgrade")
		}
		var stored string
		if e = s.db.QueryRow("SELECT code FROM inventory_keys WHERE id=$1", keyID).Scan(&stored); e != nil || (stored != code) != protected {
			t.Fatal("unexpected key storage", e)
		}
	}
	verify(false)
	verify(false)
	original := config.Services.MFAKey
	config.Services.MFAKey = base64.StdEncoding.EncodeToString(hashText("wrong"))
	if s, e := Open(ctx, config); e == nil {
		s.Close()
		t.Fatal("wrong MFA key accepted")
	}
	config.Services.MFAKey = original
	config.Services.VaultKey = base64.StdEncoding.EncodeToString(hashText("temporary inventory"))
	verify(true)
	verify(true)
}
