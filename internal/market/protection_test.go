package market

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"testing"
)

func TestProtectionIsolation(t *testing.T) {
	f := setup(t)
	f.secure(t)
	a, b, shop, agent, admin := f.demo(t), f.demo(t), buyer(t), buyer(t), buyer(t)
	f.approved(t, shop, "store@example.test", "level-cache")
	f.grant(t, fixtureAccount(t, f, agent, "support@example.test"), "support")
	f.grant(t, fixtureAccount(t, f, admin, "admin@example.test"), "admin")
	var purchase order
	f.commit(a, f.quote(t, a, "EU", "neon-divide-cache"), "62c90b92-8382-48e9-abd1-1bfa48782535", "approve").want(t, 201, &purchase)
	var ticket struct{ ID string }
	f.send(a, "POST", "/api/tickets", map[string]string{"category": "dispute", "message": "Private support question", "order": purchase.ID}, "").want(t, 201, &ticket)
	path := "/api/cases/" + ticket.ID
	do := func(c *http.Client, action string, code int) {
		t.Helper()
		f.send(c, "POST", path, map[string]string{"action": action, "seller": "level-cache", "message": "Seller channel test"}, "").want(t, code, nil)
	}
	do(b, "escalate", 404)
	do(shop, "reply", 404)
	do(a, "message", 204)
	do(shop, "reply", 204)
	f.send(a, "POST", path, map[string]string{"action": "message", "message": "Wrong store", "seller": "pixel-vault"}, "").want(t, 404, nil)
	f.send(b, "GET", path, nil, "").want(t, 404, nil)
	f.send(shop, "GET", path, nil, "").want(t, 404, nil)
	f.send(a, "POST", path, map[string]any{"action": "upload", "image": []byte("bad file")}, "").want(t, 400, nil)
	var buf bytes.Buffer
	_ = png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	f.send(a, "POST", path, map[string]any{"action": "upload", "image": buf.Bytes()}, "").want(t, 204, nil)
	do(a, "escalate", 204)
	do(a, "escalate", 204)
	var state struct {
		Images   []struct{ ID string }
		Events   []struct{ State string }
		Messages []struct{ Body string }
	}
	f.send(a, "GET", path, nil, "").want(t, 200, &state)
	if len(state.Images) != 1 || len(state.Events) != 2 || len(state.Messages) != 2 {
		t.Fatalf("%+v", state)
	}
	file := "/api/case-images/" + state.Images[0].ID
	for _, c := range []*http.Client{b, shop} {
		f.send(c, "GET", file, nil, "").want(t, 404, nil)
	}
	resp := f.send(agent, "GET", file+"?scope=staff", nil, "")
	resp.want(t, 200, nil)
	if !bytes.HasPrefix(resp.body, []byte{255, 216}) {
		t.Fatal("expected sanitized JPEG")
	}
	ch := f.send(shop, "GET", "/api/merchant/cases", nil, "")
	ch.want(t, 200, nil)
	if bytes.Contains(ch.body, []byte("Private support")) || !bytes.Contains(ch.body, []byte("channel test")) {
		t.Fatal("seller boundary")
	}
	close := map[string]string{"id": ticket.ID, "message": "Resolution provided", "status": "closed", "priority": "urgent"}
	f.send(agent, "POST", "/api/tickets?scope=staff", close, "").want(t, 404, nil)
	f.send(admin, "POST", "/api/tickets?scope=staff", close, "").want(t, 201, nil)
	do(a, "message", 404)
}
