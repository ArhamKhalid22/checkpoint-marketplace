package market

import (
	"database/sql"
	"net/http"
	"slices"
	"strings"
)

func (s *Server) reviewBatch(w http.ResponseWriter, r *http.Request) error {
	u, e := s.requireUser(r)
	if e != nil {
		return e
	}
	if e = s.privileged(r, "moderator", "admin", "super_admin"); e != nil {
		return e
	}
	var b struct {
		Offer, Batch, Evidence, Label, Decision string
		Countries, Accounts                     []string
		ValidUntil                              int64
	}
	if e = readJSON(w, r, &b); e != nil {
		return e
	}
	now := s.now().Unix()
	if !refPattern.MatchString(b.Batch) || !refPattern.MatchString(b.Evidence) || len(b.Label) > 80 || b.ValidUntil <= now || !slices.Contains([]string{"verified", "rejected"}, b.Decision) || (b.Decision == "verified" && (len(b.Countries) == 0 || len(b.Accounts) == 0)) {
		return invalid("Provide the recorded batch, evidence, expiry and both territory lists.")
	}
	if b.Decision == "rejected" {
		b.Label = ""
		b.Countries = []string{}
		b.Accounts = []string{}
	}
	for _, list := range [][]string{b.Countries, b.Accounts} {
		for _, v := range list {
			if !slices.Contains(countries, v) {
				return invalid("Use supported country codes.")
			}
		}
	}
	ctx := r.Context()
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var seller string
	e = tx.QueryRowContext(ctx, "SELECT seller_id FROM offers WHERE id=$1 FOR NO KEY UPDATE", b.Offer).Scan(&seller)
	if e == sql.ErrNoRows {
		return missing("Offer not found.")
	}
	if e != nil {
		return e
	}
	var own bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM merchant_applications WHERE seller_id=$1 AND user_id=$2)", seller, u.ID).Scan(&own); e != nil {
		return e
	}
	if own {
		return forbidden
	}
	var reserved bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM inventory_keys WHERE offer_id=$1 AND batch_reference=$2 AND hold IS NOT NULL)", b.Offer, b.Batch).Scan(&reserved); e != nil {
		return e
	}
	if reserved {
		return problem(409, "batch_reserved", "Resolve outstanding payments before changing this batch.")
	}
	var id int64
	if e = tx.QueryRowContext(ctx, `INSERT INTO batch_reviews(offer_id,batch,evidence_ref,supplier_label,decision,reviewer,checked,valid_until,countries,accounts)
 VALUES($1,$2,$3,NULLIF($4,''),$5,$6,$7,$8,$9,$10) RETURNING id`, b.Offer, b.Batch, b.Evidence, b.Label, b.Decision, u.ID, now, b.ValidUntil, b.Countries, b.Accounts).Scan(&id); e != nil {
		return e
	}
	res, e := tx.ExecContext(ctx, `UPDATE inventory_keys SET review_id=$1,provenance_status=$2,provenance_reviewed_at=$3,supplier_name=NULLIF($4,'')
 WHERE offer_id=$5 AND batch_reference=$6 AND order_id IS NULL AND hold IS NULL`, id, b.Decision, now, b.Label, b.Offer, b.Batch)
	if e != nil {
		return e
	}
	n, e := res.RowsAffected()
	if e != nil {
		return e
	}
	if n == 0 {
		return missing("No unreserved inventory in this batch.")
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	writeJSON(w, 200, map[string]any{"review": id, "count": n})
	return nil
}

// Any allocatable key could be selected. A positive result requires unanimous evidence.
func (s *Server) checkCompatibility(w http.ResponseWriter, r *http.Request) error {
	var b struct{ Offer, Country, Account, Platform string }
	if e := readJSON(w, r, &b); e != nil {
		return e
	}
	if !slices.Contains(countries, b.Country) || !slices.Contains(countries, b.Account) || !slices.Contains([]string{"Steam", "Xbox", "PlayStation"}, b.Platform) {
		return invalid("Select country, gaming account country and platform.")
	}
	var platform string
	var total, known, matches int
	e := s.db.QueryRowContext(r.Context(), `SELECT p.platform,count(k.id),count(br.id),
 count(br.id) FILTER(WHERE $2=ANY(br.countries) AND $3=ANY(br.accounts))
 FROM offers o JOIN products p ON o.product_slug=p.slug
 LEFT JOIN eligible_inventory k ON k.offer_id=o.id AND k.hold IS NULL
 LEFT JOIN batch_reviews br ON br.id=k.review_id AND br.decision='verified' AND br.valid_until>$4 AND br.offer_id=o.id AND br.batch=k.batch_reference
 WHERE o.id=$1 GROUP BY p.platform`, b.Offer, b.Country, b.Account, s.now().Unix()).Scan(&platform, &total, &known, &matches)
	if e == sql.ErrNoRows {
		return missing("Unknown offer.")
	}
	if e != nil {
		return e
	}
	status, message := "unknown", "Country and account rules are missing, expired or vary by batch."
	switch {
	case platform != b.Platform:
		status, message = "mismatch", "Requires "+platform+"."
	case total == 0:
		status, message = "unavailable", "No available inventory."
	case total == matches:
		status, message = "match", "Reviewed inventory covers both selected countries for "+platform+"."
	case known == total && matches == 0:
		status, message = "mismatch", "The reviewed territories exclude your country or account."
	}
	writeJSON(w, 200, map[string]string{"status": status, "message": strings.TrimSpace(message)})
	return nil
}

// Reviewers see batch references and counts, never keys or customer records.
func (s *Server) batches(w http.ResponseWriter, r *http.Request) error {
	if e := s.privileged(r, "moderator", "admin", "super_admin"); e != nil {
		return e
	}
	rows, e := s.db.QueryContext(r.Context(), `SELECT k.offer_id,k.batch_reference,o.seller_id,
    count(*),count(*) FILTER(WHERE k.hold IS NOT NULL),
    CASE WHEN count(DISTINCT k.provenance_status)=1 THEN min(k.provenance_status) ELSE 'mixed' END,
    min(br.valid_until)
    FROM inventory_keys k JOIN offers o ON o.id=k.offer_id LEFT JOIN batch_reviews br ON br.id=k.review_id
    WHERE k.order_id IS NULL AND k.batch_reference IS NOT NULL
    GROUP BY k.offer_id,k.batch_reference,o.seller_id ORDER BY min(br.valid_until) NULLS FIRST,k.offer_id,k.batch_reference LIMIT 100`)
	if e != nil {
		return e
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var offer, batch, seller, status string
		var stock, held int
		var expiry *int64
		if e = rows.Scan(&offer, &batch, &seller, &stock, &held, &status, &expiry); e != nil {
			return e
		}
		items = append(items, map[string]any{"offer": offer, "batch": batch, "seller": seller, "stock": stock, "held": held, "status": status, "expiry": expiry})
	}
	if e = rows.Err(); e != nil {
		return e
	}
	writeJSON(w, 200, map[string]any{"items": items})
	return nil
}
