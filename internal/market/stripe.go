package market

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/stripe/stripe-go/v85/webhook"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

var stripeDown = problem(502, "stripe_unavailable", "Stripe sandbox did not confirm this request. Retry with the same cart.")

func (s *Server) stripe(ctx context.Context, path, account, key string, form url.Values, out any) error {
	if !strings.HasPrefix(s.services.StripeKey, "sk_test_") {
		return missing("Stripe sandbox is disabled.")
	}
	method := "POST"
	if form == nil {
		method = "GET"
	}
	req, e := http.NewRequestWithContext(ctx, method, "https://api.stripe.com/v1/"+path, strings.NewReader(form.Encode()))
	if e != nil {
		return e
	}
	req.SetBasicAuth(s.services.StripeKey, "")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if key != "" {
		req.Header.Set("Idempotency-Key", "checkpoint-"+key)
	}
	if account != "" {
		req.Header.Set("Stripe-Account", account)
	}
	res, e := s.provider.Do(req)
	if e != nil {
		return stripeDown
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out) != nil {
		return stripeDown
	}
	return nil
}

type checkoutSession struct {
	ID, URL, Mode, Currency string
	Ref                     string `json:"client_reference_id"`
	Status                  string `json:"payment_status"`
	Intent                  string `json:"payment_intent"`
	Amount                  int    `json:"amount_total"`
	Live                    *bool  `json:"livemode"`
}

func (s *Server) createCheckout(w http.ResponseWriter, r *http.Request) error {
	c := s.services
	if c.StripeKey == "" {
		return missing("Stripe sandbox is disabled.")
	}
	actor, e := s.requireUser(r)
	if e != nil {
		return e
	}
	if e = s.limit(r, "checkout:"+actor.ID, 6); e != nil {
		return e
	}
	var b struct{ Token string }
	if e = readJSON(w, r, &b); e != nil {
		return e
	}
	q, e := s.verifyQuote(b.Token, actor.ID)
	if e != nil {
		return e
	}
	if q.CartID == "" {
		return invalid("A cart revision is required.")
	}
	ctx := r.Context()
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var verified bool
	if e = tx.QueryRowContext(ctx, "SELECT verified_at IS NOT NULL FROM users WHERE id=$1 FOR NO KEY UPDATE", actor.ID).Scan(&verified); e != nil {
		return e
	}
	if !verified {
		return problem(403, "verify_email", "Verify your email before using Stripe sandbox.")
	}
	var existing, link string
	var previous []byte
	e = tx.QueryRowContext(ctx, `SELECT id,coalesce(checkout_url,''),quote FROM sandbox_payments WHERE user_id=$1 AND cart_id=$2 AND status IN ('pending','paid')`, actor.ID, q.CartID).Scan(&existing, &link, &previous)
	if e == nil {
		var old lockedQuote
		if json.Unmarshal(previous, &old) != nil || q.Region != old.Region || !slices.Equal(q.Lines, old.Lines) {
			return cartChanged()
		}
		if link == "" {
			link = "/payments"
		}
		writeJSON(w, 200, map[string]string{"id": existing, "url": link})
		return nil
	}
	if e != sql.ErrNoRows {
		return e
	}
	if q.ExpiresAt <= s.now().Unix() {
		return problem(409, "quote_expired", "Request a new quote.")
	}
	var blocked bool
	if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM orders WHERE user_id=$1 AND cart_id=$2) OR
 EXISTS(SELECT 1 FROM sandbox_payments WHERE user_id=$1 AND quote->>'n'=$3) OR
 (SELECT count(*) FROM sandbox_payments WHERE user_id=$1 AND status='pending')>=3`, actor.ID, q.CartID, q.Nonce).Scan(&blocked); e != nil {
		return e
	}
	if blocked {
		return problem(409, "check_payments", "Check your payment history before starting a new checkout.")
	}
	ids := []string{}
	for _, line := range q.Lines {
		ids = append(ids, line.ID)
	}
	if _, e = tx.ExecContext(ctx, "SELECT id FROM offers WHERE id=ANY($1::text[]) ORDER BY id FOR NO KEY UPDATE", ids); e != nil {
		return e
	}
	basket, e := loadCart(ctx, tx, cartRequest{ids, q.Region})
	if e != nil {
		return e
	}
	if !basket.Ready || !slices.Equal(q.Lines, lockedLines(basket)) {
		return cartChanged()
	}
	account := ""
	merchant := c.LegalName
	if merchant == "" {
		merchant = "Checkpoint"
	}
	if c.Merchant == "seller" {
		var count int
		if e = tx.QueryRowContext(ctx, `SELECT count(DISTINCT o.seller_id),coalesce(min(a.account),''),coalesce(min(a.legal_name),'') FROM offers o LEFT JOIN merchant_applications a ON o.seller_id=a.seller_id AND a.enabled AND a.checked_at>extract(epoch FROM now())-86400 AND a.decision='approved' WHERE o.id=ANY($1::text[])`, ids).Scan(&count, &account, &merchant); e != nil {
			return e
		}
		if count != 1 {
			return invalid("Direct checkout requires one seller per payment. Split your cart by seller.")
		}
		if account == "" {
			return invalid("This seller has no approved sandbox account.")
		}
	}
	id := fmt.Sprintf("%x", hashText("checkout:"+actor.ID+":"+q.Nonce))[:32]
	v := url.Values{"mode": {"payment"}, "client_reference_id": {id}, "success_url": {c.Origin + "/payments?review=" + id}, "cancel_url": {c.Origin + "/payments"}}
	if c.HostedLab {
		v.Set("payment_method_types[0]", "card")
	}
	for i, line := range basket.Lines {
		prefix := fmt.Sprintf("line_items[%d]", i)
		v.Set(prefix+"[quantity]", "1")
		v.Set(prefix+"[price_data][currency]", "eur")
		v.Set(prefix+"[price_data][unit_amount]", strconv.Itoa(line.Offer.Total))
		v.Set(prefix+"[price_data][product_data][name]", line.Offer.Title+" · "+line.Offer.Platform+" · "+line.Offer.Region+" (test)")
	}
	if account != "" && basket.Fee > 0 {
		v.Set("payment_intent_data[application_fee_amount]", strconv.Itoa(basket.Fee))
	}
	var session checkoutSession
	if e = s.stripe(ctx, "checkout/sessions", account, id, v, &session); e != nil {
		return e
	}
	if session.Live == nil || *session.Live || !strings.HasPrefix(session.ID, "cs_test_") || session.Ref != id || session.Amount != basket.Total || session.Currency != "eur" || !strings.HasPrefix(session.URL, "https://checkout.stripe.com/") {
		return stripeDown
	}
	// The URL is private until the transaction commits. Rollback never exposes a payable session.
	quoteJSON, e := json.Marshal(q)
	if e != nil {
		return e
	}
	snapshot, e := json.Marshal(basket)
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO sandbox_payments(id,user_id,cart_id,session_id,account,amount,quote,basket,status,created,checkout_url,merchant_name)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,'pending',$9,$10,$11)`, id, actor.ID, q.CartID, session.ID, account, basket.Total, quoteJSON, snapshot, s.now().Unix(), session.URL, merchant); e != nil {
		return e
	}
	for _, offer := range ids {
		res, e := tx.ExecContext(ctx, `UPDATE inventory_keys SET hold=$1 WHERE id=(SELECT id FROM eligible_inventory WHERE offer_id=$2 AND hold IS NULL ORDER BY id LIMIT 1) AND hold IS NULL AND order_id IS NULL`, id, offer)
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return cartChanged()
		}
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO sandbox_shares SELECT $1,seller_id,sum(base_cents),sum(fee_cents) FROM offers WHERE id=ANY($2::text[]) GROUP BY seller_id`, id, ids); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	writeJSON(w, 201, map[string]string{"id": id, "url": session.URL})
	return nil
}

type stripeEvent struct {
	ID, Type, Account string
	Live              *bool `json:"livemode"`
	Created           int64
	Data              struct{ Object json.RawMessage }
}

func (s *Server) stripeWebhook(w http.ResponseWriter, r *http.Request) error {
	if s.services.WebhookSecret == "" {
		return missing("Webhook is disabled.")
	}
	payload, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if e != nil || webhook.ValidatePayload(payload, r.Header.Get("Stripe-Signature"), s.services.WebhookSecret) != nil {
		return invalid("Invalid Stripe signature.")
	}
	var event stripeEvent
	if json.Unmarshal(payload, &event) != nil || event.ID == "" || event.Live == nil || *event.Live || event.Created > s.now().Unix()+300 {
		return invalid("Invalid sandbox event.")
	}
	ctx := r.Context()
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	res, e := tx.ExecContext(ctx, `INSERT INTO stripe_events(event_id,kind,event_time,received) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, event.ID, event.Type, event.Created, s.now().Unix())
	if e != nil {
		return e
	}
	if n, _ := res.RowsAffected(); n == 0 {
		w.WriteHeader(204)
		return nil
	}
	var id string
	switch event.Type {
	case "checkout.session.completed", "checkout.session.async_payment_succeeded", "checkout.session.expired", "checkout.session.async_payment_failed":
		var obj checkoutSession
		if json.Unmarshal(event.Data.Object, &obj) != nil || obj.Live == nil || *obj.Live || obj.Mode != "payment" || obj.Ref == "" {
			return invalid("Invalid checkout event.")
		}
		id = obj.Ref
		var qJSON, bJSON []byte
		var state, owner, session, account string
		var total int
		e = tx.QueryRowContext(ctx, `SELECT quote,basket,status,user_id,session_id,account,amount FROM sandbox_payments WHERE id=$1 FOR UPDATE`, id).Scan(&qJSON, &bJSON, &state, &owner, &session, &account, &total)
		if e == sql.ErrNoRows {
			return problem(409, "unmatched", "No matching sandbox payment.")
		}
		if e != nil {
			return e
		}
		if obj.ID != session || account != event.Account || obj.Amount != total || obj.Currency != "eur" {
			return invalid("Checkout does not match the reservation.")
		}
		success := event.Type == "checkout.session.completed" || event.Type == "checkout.session.async_payment_succeeded"
		if state == "pending" && success && obj.Status == "paid" {
			var q lockedQuote
			var basket cart
			if obj.Intent == "" || json.Unmarshal(qJSON, &q) != nil || json.Unmarshal(bJSON, &basket) != nil || basket.Total != total || q.User != owner || !slices.Equal(q.Lines, lockedLines(basket)) {
				return errors.New("invalid stored payment snapshot")
			}
			receipt, e := s.fulfill(ctx, tx, owner, q, basket, "stripe-"+id, hashText(session), id)
			if e != nil {
				return e
			}
			_, e = tx.ExecContext(ctx, "UPDATE sandbox_payments SET status='paid',order_id=$2,intent=$3,checkout_url=NULL WHERE id=$1", id, receipt.ID, obj.Intent)
			if e != nil {
				return e
			}
		} else if state == "pending" && !success && obj.Status != "paid" {
			status := "failed"
			if event.Type == "checkout.session.expired" {
				status = "expired"
			}
			if _, e = tx.ExecContext(ctx, "UPDATE sandbox_payments SET status=$2,checkout_url=NULL WHERE id=$1", id, status); e != nil {
				return e
			}
			if _, e = tx.ExecContext(ctx, "UPDATE inventory_keys SET hold=NULL WHERE hold=$1 AND order_id IS NULL", id); e != nil {
				return e
			}
		} else if state != "pending" && state != "paid" && success && obj.Status == "paid" {
			return problem(409, "needs_review", "Payment requires manual reconciliation.")
		}
	case "charge.refunded", "charge.dispute.created", "charge.dispute.updated", "charge.dispute.closed":
		var obj struct {
			Intent           string `json:"payment_intent"`
			Refunded         int    `json:"amount_refunded"`
			Currency, Status string
		}
		if json.Unmarshal(event.Data.Object, &obj) != nil || obj.Intent == "" || obj.Currency != "eur" {
			return invalid("Invalid charge event.")
		}
		if event.Type == "charge.refunded" {
			e = tx.QueryRowContext(ctx, "UPDATE sandbox_payments SET refunded=greatest(refunded,$3) WHERE intent=$1 AND account=$2 AND amount>=$3 RETURNING id", obj.Intent, event.Account, obj.Refunded).Scan(&id)
		} else {
			e = tx.QueryRowContext(ctx, `UPDATE sandbox_payments SET dispute=CASE WHEN dispute IN ('lost','won') THEN dispute ELSE $3 END WHERE intent=$1 AND account=$2 RETURNING id`, obj.Intent, event.Account, obj.Status).Scan(&id)
		}
		if e == sql.ErrNoRows {
			return problem(409, "unmatched", "Waiting for the payment event.")
		}
		if e != nil {
			return e
		}
	default:
		w.WriteHeader(204)
		return nil
	}
	if _, e = tx.ExecContext(ctx, "UPDATE stripe_events SET payment_id=$1 WHERE event_id=$2", id, event.ID); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	w.WriteHeader(204)
	return nil
}

func (s *Server) payments(w http.ResponseWriter, r *http.Request) error {
	u, e := s.requireUser(r)
	if e != nil {
		return e
	}
	all := r.URL.Query().Get("scope") == "finance"
	if all {
		if e = s.privileged(r, "finance", "admin", "super_admin"); e != nil {
			return e
		}
	}
	rows, e := s.db.QueryContext(r.Context(), `SELECT id,status,amount,created,order_id,refunded,dispute,CASE WHEN user_id=$1 THEN checkout_url END,cart_id,basket->'lines',account<>'',
    EXISTS(SELECT 1 FROM sandbox_refund_requests rr WHERE rr.payment_id=sandbox_payments.id AND rr.target_total>refunded)
    FROM sandbox_payments WHERE user_id=$1 OR $2 ORDER BY created DESC LIMIT 100`, u.ID, all)
	if e != nil {
		return e
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, status, cartID string
		var orderID, dispute, link *string
		var amount, refunded int
		var created int64
		var raw []byte
		var lines []cartLine
		var direct, refundPending bool
		if e = rows.Scan(&id, &status, &amount, &created, &orderID, &refunded, &dispute, &link, &cartID, &raw, &direct, &refundPending); e != nil {
			return e
		}
		if e = json.Unmarshal(raw, &lines); e != nil {
			return e
		}
		ids := []string{}
		for _, line := range lines {
			ids = append(ids, line.ID)
		}
		items = append(items, map[string]any{"id": id, "status": status, "amount": amount, "created": created, "orderId": orderID, "refunded": refunded, "dispute": dispute, "url": link, "cart": cartID, "offers": ids, "direct": direct, "refundPending": refundPending})
	}
	if e = rows.Err(); e != nil {
		return e
	}
	writeJSON(w, 200, map[string]any{"items": items})
	return nil
}

func (s *Server) refund(w http.ResponseWriter, r *http.Request) error {
	if e := s.privileged(r, "finance", "admin", "super_admin"); e != nil {
		return e
	}
	var b struct {
		ID     string
		Amount int
	}
	key, ok := checkoutID(r.Header.Get("Idempotency-Key"))
	if e := readJSON(w, r, &b); e != nil {
		return e
	}
	if !ok || b.Amount <= 0 {
		return invalid("Choose a positive amount and request ID.")
	}
	actor, e := s.requireUser(r)
	if e != nil {
		return e
	}
	ctx := r.Context()
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var intent, account string
	var total, refunded int
	e = tx.QueryRowContext(ctx, "SELECT intent,account,amount,refunded FROM sandbox_payments WHERE id=$1 AND status='paid' AND dispute IS NULL FOR UPDATE", b.ID).Scan(&intent, &account, &total, &refunded)
	if e == sql.ErrNoRows {
		return invalid("Check payment status and disputes.")
	}
	if e != nil {
		return e
	}
	var refund struct{ ID string }
	var previousID, requestedBy string
	var previousAmount int
	e = tx.QueryRowContext(ctx, "SELECT payment_id,requested_by,amount,provider_id FROM sandbox_refund_requests WHERE request_id=$1", key).Scan(&previousID, &requestedBy, &previousAmount, &refund.ID)
	if e == nil {
		if previousID != b.ID || previousAmount != b.Amount || requestedBy != actor.ID {
			return problem(409, "refund_conflict", "This request ID has already been used.")
		}
		writeJSON(w, 202, map[string]string{"refundId": refund.ID})
		return nil
	}
	if e != sql.ErrNoRows {
		return e
	}
	if b.Amount > total-refunded {
		return invalid("Check available refund amount.")
	}
	var pending bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sandbox_refund_requests WHERE payment_id=$1 AND target_total>$2)", b.ID, refunded).Scan(&pending); e != nil {
		return e
	}
	if pending {
		return problem(409, "refund_pending", "Wait for the previous refund to be confirmed.")
	}
	// Keep retries stable even if the client loses its request ID during an
	// ambiguous provider response. A new refund needs a new signed balance.
	stripeKey := fmt.Sprintf("refund-%s-%d", b.ID, refunded)
	e = s.stripe(ctx, "refunds", account, stripeKey, url.Values{"payment_intent": {intent}, "amount": {strconv.Itoa(b.Amount)}}, &refund)
	if e != nil {
		return e
	}
	if !strings.HasPrefix(refund.ID, "re_") {
		return stripeDown
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO sandbox_refund_requests(request_id,payment_id,requested_by,requested_at,amount,target_total,provider_id)
        VALUES($1,$2,$3,$4,$5,$6,$7)`, key, b.ID, actor.ID, s.now().Unix(), b.Amount, refunded+b.Amount, refund.ID); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	writeJSON(w, 202, map[string]string{"refundId": refund.ID})
	return nil
}
