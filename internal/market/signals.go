package market

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"
)

// Read an aggregate in one statement so totals and their explanations share a snapshot.
func (s *Server) result(w http.ResponseWriter, r *http.Request, q string, args ...any) error {
	var raw json.RawMessage
	if e := s.db.QueryRowContext(r.Context(), q, args...).Scan(&raw); e != nil {
		if e == sql.ErrNoRows {
			return missing("Record not available.")
		}
		return e
	}
	writeJSON(w, 200, raw)
	return nil
}

func (s *Server) observe(ctx context.Context) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = lockStartup(ctx, tx, ":watch"); e != nil {
		return e
	}
	now := s.now().Unix()
	_, e = tx.ExecContext(ctx, `INSERT INTO price_points(slug,region,observed,total)
 SELECT f.slug,f.region,$1,f.total FROM regional_floor f LEFT JOIN LATERAL
 (SELECT id,total FROM price_points WHERE slug=f.slug AND region=f.region ORDER BY id DESC LIMIT 1) p ON true
 WHERE p.id IS NULL OR p.total IS DISTINCT FROM f.total`, now)
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM quoted_carts WHERE started<$1", now-31*86400); e != nil {
		return e
	}
	if e = refreshTargets(ctx, tx, now, ""); e != nil {
		return e
	}
	return tx.Commit()
}

// Only a transition into the target range adds a notification. A request never
// falls back to an unreviewed offer, including after its deadline.
func refreshTargets(ctx context.Context, tx *sql.Tx, now int64, buyer string) error {
	_, e := tx.ExecContext(ctx, `WITH candidates AS (
 SELECT w.buyer,w.slug,w.region,w.target,w.request_until IS NOT NULL AS requested,
 CASE WHEN w.request_until IS NULL THEN f.total WHEN w.request_until>$1 THEN f.reviewed END AS total
 FROM watches w JOIN regional_floor f USING(slug,region)
 WHERE w.target IS NOT NULL AND ($2='' OR w.buyer=$2)
 ), transitions AS (
 UPDATE watches w SET matched=coalesce(c.total<=c.target,false) FROM candidates c
 WHERE (w.buyer,w.slug,w.region)=(c.buyer,c.slug,c.region)
 AND w.matched<>coalesce(c.total<=c.target,false)
 RETURNING w.buyer,w.slug,w.region,w.matched,c.total,c.target,c.requested
 )
 INSERT INTO price_alerts(buyer,slug,region,total,target,requested,created)
 SELECT buyer,slug,region,total,target,requested,$1 FROM transitions WHERE matched`, now, buyer)
	return e
}

func (s *Server) Monitor(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		step, cancel := context.WithTimeout(ctx, 10*time.Second)
		if e := s.reprice(step); e != nil && ctx.Err() == nil {
			slog.Warn("repricing deferred", "error", e)
		}
		if e := s.observe(step); e != nil && ctx.Err() == nil {
			slog.Warn("price observation deferred", "error", e)
		}
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func (s *Server) prices(w http.ResponseWriter, r *http.Request) error {
	region := r.URL.Query().Get("region")
	if !activationRegion(region) {
		return invalid("Select an activation market.")
	}
	return s.result(w, r, `SELECT json_build_object('current',f.total,'reviewed',f.reviewed,'points',
 COALESCE((SELECT json_agg(json_build_object('at',a.observed,'total',a.total) ORDER BY a.id)
 FROM (SELECT * FROM price_points WHERE slug=f.slug AND region=f.region ORDER BY id DESC LIMIT 90) a),'[]'))
 FROM regional_floor f WHERE slug=$1 AND region=$2`, r.PathValue("slug"), region)
}
func (s *Server) watchCount(w http.ResponseWriter, r *http.Request) error {
	u, e := s.requireUser(r)
	if e != nil {
		return e
	}
	return s.result(w, r, "SELECT json_build_object('count',count(*)) FROM price_alerts WHERE buyer=$1 AND NOT seen", u.ID)
}

func (s *Server) watches(w http.ResponseWriter, r *http.Request) error {
	u, e := s.requireUser(r)
	if e != nil {
		return e
	}
	if r.Method == "GET" {
		return s.result(w, r, `SELECT json_build_object('items',coalesce((
   SELECT json_agg(json_build_object('slug',w.slug,'title',p.title,'image',p.image,'region',w.region,'target',w.target,
   'until',w.request_until,'current',f.total,'reviewed',f.reviewed,
   'matchOffer',CASE WHEN w.request_until>extract(epoch FROM now()) AND f.reviewed<=w.target THEN f.match_offer END) ORDER BY w.updated DESC,w.slug,w.region)
   FROM watches w JOIN products p USING(slug) JOIN regional_floor f USING(slug,region) WHERE w.buyer=$1),'[]'),
   'alerts',coalesce((SELECT json_agg(json_build_object('id',a.id,'title',p.title,'slug',a.slug,'region',a.region,
   'total',a.total,'target',a.target,'at',a.created,'requested',a.requested,'seen',a.seen) ORDER BY a.id DESC)
   FROM (SELECT * FROM price_alerts WHERE buyer=$1 ORDER BY seen,id DESC LIMIT 50) a JOIN products p USING(slug)),'[]'))`, u.ID)
	}
	if e = s.limit(r, "watch:"+u.ID, 30); e != nil {
		return e
	}
	var b struct {
		Action, Slug, Region string
		Target               *int
		Request              bool
		Alert                int64
	}
	if e = readJSON(w, r, &b); e != nil {
		return e
	}
	ctx := r.Context()
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = lockStartup(ctx, tx, ":watch"); e != nil {
		return e
	}
	now := s.now().Unix()
	var res sql.Result
	if b.Action == "read" {
		res, e = tx.ExecContext(ctx, "UPDATE price_alerts SET seen=true WHERE buyer=$1 AND id=$2", u.ID, b.Alert)
	} else {
		if !activationRegion(b.Region) || len(b.Slug) > 100 {
			return invalid("Choose a game and region.")
		}
		switch b.Action {
		case "remove":
			res, e = tx.ExecContext(ctx, "DELETE FROM watches WHERE buyer=$1 AND slug=$2 AND region=$3", u.ID, b.Slug, b.Region)
		case "save":
			if (b.Target != nil && (*b.Target < 1 || *b.Target > 100000)) || (b.Request && b.Target == nil) {
				return invalid("Set a target between €0.01 and €1,000.")
			}
			var until *int64
			if b.Request {
				end := now + 30*86400
				until = &end
			}
			res, e = tx.ExecContext(ctx, `INSERT INTO watches(buyer,slug,region,target,request_until,updated)
    SELECT $1,slug,$3,$4,$5,$6 FROM products WHERE slug=$2
    ON CONFLICT(buyer,slug,region) DO UPDATE SET target=excluded.target,request_until=excluded.request_until,
    updated=excluded.updated,matched=CASE WHEN watches.target IS NOT DISTINCT FROM excluded.target
      AND (watches.request_until IS NULL)=(excluded.request_until IS NULL)
      AND (watches.request_until IS NULL OR watches.request_until>$6) THEN watches.matched ELSE false END`,
				u.ID, b.Slug, b.Region, b.Target, until, now)
			if e == nil {
				e = refreshTargets(ctx, tx, now, u.ID)
			}
		default:
			return invalid("Choose a wishlist action.")
		}
	}
	if e != nil {
		return e
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return missing("Wishlist item unavailable.")
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	w.WriteHeader(204)
	return nil
}

func (s *Server) performance(w http.ResponseWriter, r *http.Request) error {
	return s.result(w, r, `WITH history AS (
 SELECT seller_id,count(*) AS sample,count(*) FILTER(WHERE fulfilled) AS sales,
 count(*) FILTER(WHERE disputed) AS disputes,count(*) FILTER(WHERE on_time) AS prompt
 FROM seller_outcomes WHERE occurred BETWEEN $2::bigint-7776000 AND $2 GROUP BY seller_id HAVING count(*)>=20)
 SELECT coalesce(json_object_agg(o.id,json_build_object('sample',h.sample,'fulfilled',h.sales,
 'disputed',h.disputes,'onTime',h.prompt)),'{}')
 FROM offers o JOIN history h USING(seller_id) WHERE o.product_slug=$1`, r.PathValue("slug"), s.now().Unix())
}
