package market

import (
	"net/http"
	"testing"
)

func (f fixture) approved(t *testing.T, c *http.Client, mail, id string) user {
	t.Helper()
	seller := fixtureAccount(t, f, c, mail)
	f.grant(t, seller, "seller")
	f.exec(t, "INSERT INTO merchant_applications(user_id,legal_name,country,business_type,evidence_ref,seller_id,decision,checked_at,enabled) VALUES($1,'Fixture','LT','company','test',$2,'approved',$3,true)", seller.ID, id, f.server.now().Unix())
	return seller
}
func TestMerchantControlsAndInsights(t *testing.T) {
	f := setup(t)
	c, admin, b := buyer(t), buyer(t), f.demo(t)
	f.approved(t, c, "merchant@example.test", "level-cache")
	f.grant(t, fixtureAccount(t, f, admin, "reviewer@example.test"), "admin")
	const desk = "/api/merchant/desk"
	f.send(b, "GET", desk, nil, "").want(t, 403, nil)
	f.send(c, "GET", "/api/insights", nil, "").want(t, 403, nil)
	f.exec(t, "UPDATE offers SET region='EU',base_cents=1100 WHERE id='neon-divide-vault'")
	var cfg = map[string]any{"offer": "neon-divide-loot", "cost": 1400, "low": 1450, "high": 1800, "enabled": true, "base": 1674}
	f.send(c, "POST", desk, cfg, "").want(t, 404, nil)
	cfg["offer"] = "neon-divide-cache"
	cfg["cost"] = 1600
	f.send(c, "POST", desk, cfg, "").want(t, 400, nil)
	cfg["cost"] = 1400
	f.send(c, "POST", desk, cfg, "").want(t, 204, nil)
	old := f.quote(t, b, "EU", "neon-divide-cache")
	for i := 0; i < 2; i++ {
		if e := f.server.reprice(t.Context()); e != nil {
			t.Fatal(e)
		}
	}
	var offers []struct {
		ID                string
		Base, Cost, Stock int
	}
	f.send(c, "GET", desk, nil, "").want(t, 200, &offers)
	found := false
	for _, o := range offers {
		if o.ID == "neon-divide-cache" {
			found = o.Base == 1591 && o.Cost == 1400 && o.Stock > 0
		}
	}
	if !found {
		t.Fatalf("expected 5 percent cap and cooldown, got %+v", offers)
	}
	f.commit(b, old, "62c90b92-8382-48e9-abd1-1bfa48782535", "approve").want(t, 409, nil)
	f.commit(b, f.quote(t, b, "EU", "neon-divide-cache"), "62c90b92-8382-48e9-abd1-1bfa48782536", "approve").want(t, 201, nil)
	var stats struct {
		Orders, Quotes, Converted, Delivered int
		Contribution                         *int
	}
	f.send(admin, "GET", "/api/insights", nil, "").want(t, 200, &stats)
	if stats.Orders != 1 || stats.Quotes != 2 || stats.Converted != 1 || stats.Delivered != 1 || stats.Contribution != nil {
		t.Fatalf("unexpected metrics %+v", stats)
	}
	f.exec(t, "INSERT INTO sale_costs SELECT id,10 FROM orders")
	f.send(admin, "GET", "/api/insights", nil, "").want(t, 200, &stats)
	if stats.Contribution == nil || *stats.Contribution != 49 {
		t.Fatal("incorrect contribution")
	}
	f.exec(t, "UPDATE merchant_applications SET decision='suspended'")
	f.send(c, "GET", desk, nil, "").want(t, 403, nil)
}
