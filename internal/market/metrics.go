package market

import (
	"context"
	"database/sql"
	"net/http"
)

// Only approved sellers with a fresh, second-factor authenticated session can use the console.
func (s *Server) merchant(r *http.Request) (string, string, error) {
	u, e := s.requireUser(r)
	if e != nil {
		return "", "", e
	}
	if e = s.privileged(r); e != nil {
		return "", "", e
	}
	var id string
	e = s.db.QueryRowContext(r.Context(), `SELECT seller_id FROM merchant_applications WHERE user_id=$1
 AND decision='approved' AND seller_id IS NOT NULL AND enabled AND checked_at>$2`, u.ID, s.now().Unix()-86400).Scan(&id)
	if e == sql.ErrNoRows {
		return "", "", forbidden
	}
	return u.ID, id, e
}

func (s *Server) merchantDesk(w http.ResponseWriter, r *http.Request) error {
	owner, id, e := s.merchant(r)
	if e != nil {
		return e
	}
	now := s.now().Unix()
	if r.Method == "GET" {
		return s.result(w, r, `WITH sales AS (
   SELECT i.offer_id,count(*) AS units, sum(i.base_cents) AS gross
   FROM order_items i JOIN orders p ON p.id=i.order_id WHERE p.created_at>=$2::bigint-2592000 GROUP BY i.offer_id
  ), lines AS (
   SELECT o.*,p.title,coalesce(s.units,0) units,coalesce(s.gross,0) gross,
    (SELECT count(*) FROM eligible_inventory k WHERE k.offer_id=o.id AND hold IS NULL) stock,
    (SELECT count(*) FROM watches w WHERE w.request_until>$2 AND w.slug=o.product_slug AND o.region IN ('GLOBAL',w.region)) demand,
    (SELECT max(changed) FROM price_edits WHERE offer=o.id) AS last_update
   FROM seller_pricing o JOIN products p ON p.slug=o.product_slug LEFT JOIN sales s ON s.offer_id=o.id WHERE o.seller_id=$1
  ) SELECT coalesce(json_agg(json_build_object(
   'id',id,'title',title,'region',region,'base',base_cents,'fee',fee_cents,
   'stock',stock,'units',units,'gross',gross,'requests',demand,'cost',cost,'low',low,'high',high,
   'enabled',coalesce(enabled,false),'proposal',proposal,'lastEdit',last_update,
   'days',CASE WHEN units>=5 THEN ceil(stock*30.0/units) END,
   'estimate',gross-units*cost) ORDER BY stock,title,id),'[]') FROM lines`, id, now)
	}
	var b struct {
		Offer                 string
		Cost, Low, High, Base int
		Enabled               bool
	}
	if e = readJSON(w, r, &b); e != nil {
		return e
	}
	if b.Cost < 0 || b.Low < 1 || b.Low < b.Cost || b.High > 100000 || b.High < b.Low || b.Base < b.Low || b.Base > b.High {
		return invalid("Include the current base in the range and cover the unit cost. Maximum €1,000.")
	}
	tx, e := s.db.BeginTx(r.Context(), nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var current int
	e = tx.QueryRowContext(r.Context(), `SELECT o.base_cents FROM offers o JOIN merchant_applications a ON o.seller_id=a.seller_id
 WHERE o.id=$1 AND o.seller_id=$2 AND a.user_id=$3 AND a.decision='approved' AND a.enabled AND a.checked_at>$4
 FOR UPDATE OF o,a`, b.Offer, id, owner, now-86400).Scan(&current)
	if e == sql.ErrNoRows {
		return missing("Offer unavailable.")
	}
	if e != nil {
		return e
	}
	if current != b.Base {
		return cartChanged()
	}
	_, e = tx.ExecContext(r.Context(), `INSERT INTO price_rules(offer,cost,low,high,enabled,editor,changed) VALUES($1,$2,$3,$4,$5,$6,$7)
 ON CONFLICT(offer) DO UPDATE SET cost=$2,low=$3,high=$4,enabled=$5,editor=$6,changed=$7`, b.Offer, b.Cost, b.Low, b.High, b.Enabled, owner, now)
	if e != nil {
		return e
	}
	if e = s.audit(tx, r, owner, "Saved pricing rule for "+b.Offer); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	w.WriteHeader(204)
	return nil
}

// Workers serialize independently of checkout. Bound the changes even if the
// market moves abruptly. Match an available rival, never undercut it.
func (s *Server) reprice(ctx context.Context) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = lockStartup(ctx, tx, ":pricing"); e != nil {
		return e
	}
	now := s.now().Unix()
	_, e = tx.ExecContext(ctx, `WITH candidates AS MATERIALIZED (
 SELECT o.id,o.base_cents,p.proposal,r.editor FROM offers o JOIN price_rules r ON r.offer=o.id
 JOIN seller_pricing p ON p.id=o.id JOIN merchant_applications a ON a.seller_id=o.seller_id AND a.user_id=r.editor
 JOIN users u ON u.id=a.user_id
 WHERE r.enabled AND a.decision='approved' AND a.enabled AND a.checked_at>$1::bigint-86400
 AND u.mfa_secret IS NOT NULL AND u.verified_at IS NOT NULL
 AND p.proposal<>o.base_cents AND p.proposal BETWEEN r.low AND r.high AND p.proposal>=r.cost
 AND abs(p.proposal-o.base_cents)<=o.base_cents/20
 AND EXISTS(SELECT 1 FROM eligible_inventory k WHERE k.offer_id=o.id AND hold IS NULL)
 AND NOT EXISTS(SELECT 1 FROM inventory_keys k WHERE k.offer_id=o.id AND hold IS NOT NULL AND order_id IS NULL)
 AND NOT EXISTS(SELECT 1 FROM price_edits WHERE offer=o.id AND changed>$1::bigint-86400)
 ORDER BY o.id FOR UPDATE OF o,r,a SKIP LOCKED
 ), applied AS (
 UPDATE offers o SET base_cents=c.proposal FROM candidates c WHERE o.id=c.id AND o.base_cents=c.base_cents
 RETURNING o.id,c.editor,c.base_cents,o.base_cents AS revised
 ) INSERT INTO price_edits(offer,editor,old_base,new_base,changed)
 SELECT id,editor,base_cents,revised,$1 FROM applied`, now)
	if e != nil {
		return e
	}
	return tx.Commit()
}

func (s *Server) insights(w http.ResponseWriter, r *http.Request) error {
	if e := s.privileged(r, "admin", "super_admin", "finance"); e != nil {
		return e
	}
	return s.result(w, r, `WITH recent AS (
 SELECT o.id,o.user_id,o.total_cents,sp.refunded,sp.dispute,
 (SELECT sum(i.fee_cents) FROM order_items i WHERE i.order_id=o.id) AS fees,
 (SELECT count(*) FROM order_items i WHERE i.order_id=o.id AND i.delivered_at IS NOT NULL) AS delivered,
 (SELECT count(*) FROM order_items i WHERE i.order_id=o.id) AS items,
 c.variable_cents
 FROM orders o LEFT JOIN sandbox_payments sp ON sp.order_id=o.id
 LEFT JOIN sale_costs c ON c.order_id=o.id WHERE o.created_at >= $1::bigint-2592000
 ), buyers AS (SELECT user_id,count(*) n FROM recent GROUP BY user_id),
 cohort AS (SELECT user_id,min(created_at) AS first_at FROM orders GROUP BY user_id
 HAVING min(created_at)>=$1::bigint-5184000 AND min(created_at)<$1::bigint-2592000),
 funnel AS (SELECT q.buyer,o.id FROM quoted_carts q LEFT JOIN orders o ON o.user_id=q.buyer AND
 q.revision=coalesce(o.cart_id,o.quote_nonce) WHERE q.started >= $1::bigint-2592000),
 by_seller AS (SELECT i.seller,count(*) AS units,sum(i.base_cents) AS gross,
 count(*) FILTER(WHERE i.delivered_at IS NOT NULL) AS shipped
 FROM order_items i JOIN recent r ON r.id=i.order_id GROUP BY i.seller)
 SELECT json_build_object(
 'orders',count(*),'total',coalesce(sum(total_cents),0),'fees',coalesce(sum(fees),0),
 'refunds',coalesce(sum(refunded),0),'disputes',count(dispute),
 'contribution',CASE WHEN count(*)>0 AND count(variable_cents)=count(*) AND coalesce(sum(refunded),0)=0
 AND count(dispute)=0 THEN sum(fees-variable_cents) END,
 'buyers',(SELECT count(*) FROM buyers),'repeat',(SELECT count(*) FROM buyers WHERE n>=2),
 'cohort',(SELECT count(*) FROM cohort),'retained',(SELECT count(*) FROM cohort c WHERE EXISTS(
 SELECT 1 FROM orders o WHERE o.user_id=c.user_id AND o.created_at>c.first_at AND o.created_at<=c.first_at+2592000)),
 'quotes',(SELECT count(*) FROM funnel),'converted',(SELECT count(id) FROM funnel),
 'delivered',coalesce(sum(delivered),0),'items',coalesce(sum(items),0),
 'open',(SELECT count(*) FROM tickets WHERE status IN ('open','pending')),
 'pending',(SELECT count(*) FROM merchant_applications WHERE decision='pending'),
 'requests',(SELECT count(*) FROM watches WHERE request_until>$1),
 'sellers',coalesce((SELECT json_agg(b ORDER BY units DESC,seller) FROM by_seller b),'[]'))
 FROM recent`, s.now().Unix())
}
