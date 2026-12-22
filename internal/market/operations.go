package market

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

var forbidden = problem(403, "access_denied", "This action requires an authorized account and two-step sign-in.")

func (s *Server) privileged(r *http.Request, roles ...string) error {
	var role string
	e := s.db.QueryRowContext(r.Context(), `SELECT role FROM users JOIN sessions ON user_id=id WHERE token_hash=$1 AND expires_at>$2 AND verified_at IS NOT NULL AND mfa_secret IS NOT NULL AND second_factor`, sessionHash(r), s.now().Unix()).Scan(&role)
	if e == sql.ErrNoRows {
		return forbidden
	}
	if e != nil {
		return e
	}
	if len(roles) > 0 && !slices.Contains(roles, role) {
		return forbidden
	}
	return nil
}
func (s *Server) sellers(w http.ResponseWriter, r *http.Request) error {
	u, e := s.requireUser(r)
	if e != nil {
		return e
	}
	all := r.URL.Query().Get("scope") == "review"
	if all {
		if e = s.privileged(r, "admin", "super_admin"); e != nil {
			return e
		}
	}
	rows, e := s.db.QueryContext(r.Context(), `SELECT user_id,legal_name,country,business_type,evidence_ref,account IS NOT NULL,decision,enabled,seller_id FROM merchant_applications WHERE user_id=$1 OR $2 ORDER BY legal_name`, u.ID, all)
	if e != nil {
		return e
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, name, country, kind, ref, status string
		var connected, enabled bool
		var seller *string
		if e = rows.Scan(&id, &name, &country, &kind, &ref, &connected, &status, &enabled, &seller); e != nil {
			return e
		}
		items = append(items, map[string]any{"id": id, "name": name, "country": country, "type": kind, "evidence": ref, "connected": connected, "status": status, "enabled": enabled, "seller": seller})
	}
	if e = rows.Err(); e != nil {
		return e
	}
	writeJSON(w, 200, map[string]any{"items": items})
	return nil
}

var refPattern = regexp.MustCompile("^[A-Za-z0-9._/-]{3,100}$")
var countries = strings.Fields("AT BE BG HR CY CZ DK EE FI FR DE GR HU IE IT LV LT LU MT NL PL PT RO SK SI ES SE IS LI NO GB")

func (s *Server) sellerAction(w http.ResponseWriter, r *http.Request) error {
	u, e := s.requireUser(r)
	if e != nil {
		return e
	}
	if e = s.privileged(r); e != nil {
		return e
	}
	if e = s.limit(r, "seller:"+u.ID, 10); e != nil {
		return e
	}
	var b struct{ Name, Country, Type, Evidence, ID, Seller, Decision string }
	if e = readJSON(w, r, &b); e != nil {
		return e
	}
	ctx := r.Context()
	c := s.services
	now := s.now().Unix()
	switch r.PathValue("action") {
	case "apply":
		b.Name = strings.TrimSpace(b.Name)
		if len(b.Name) < 2 || len(b.Name) > 150 || !slices.Contains(countries, b.Country) || !slices.Contains([]string{"company", "individual"}, b.Type) || !refPattern.MatchString(b.Evidence) {
			return invalid("Check the seller details and private evidence reference.")
		}
		res, e := s.db.ExecContext(ctx, "INSERT INTO merchant_applications(user_id,legal_name,country,business_type,evidence_ref) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING", u.ID, b.Name, b.Country, b.Type, b.Evidence)
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return invalid("Application already submitted.")
		}
	case "onboard", "refresh":
		if c.StripeKey == "" {
			return missing("Connect sandbox is unavailable.")
		}
		var account, kind, country string
		e = s.db.QueryRowContext(ctx, "SELECT coalesce(account,''),business_type,country FROM merchant_applications WHERE user_id=$1 AND decision IN ('pending','approved')", u.ID).Scan(&account, &kind, &country)
		if e == sql.ErrNoRows {
			return missing("Active application required.")
		}
		if e != nil {
			return e
		}
		if account == "" {
			var result struct{ ID string }
			if e = s.stripe(ctx, "accounts", "", "seller-"+u.ID, url.Values{"type": {"express"}, "country": {country}, "business_type": {kind}, "capabilities[transfers][requested]": {"true"}, "capabilities[card_payments][requested]": {"true"}}, &result); e != nil {
				return e
			}
			if !strings.HasPrefix(result.ID, "acct_") {
				return stripeDown
			}
			account = result.ID
			res, e := s.db.ExecContext(ctx, "UPDATE merchant_applications SET account=$1 WHERE user_id=$2 AND (account IS NULL OR account=$1)", account, u.ID)
			if e != nil {
				return e
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return stripeDown
			}
		}
		if r.PathValue("action") == "onboard" {
			var link struct{ URL string }
			if e = s.stripe(ctx, "account_links", "", "", url.Values{"type": {"account_onboarding"}, "account": {account}, "refresh_url": {c.Origin + "/sell"}, "return_url": {c.Origin + "/sell"}}, &link); e != nil {
				return e
			}
			if !strings.HasPrefix(link.URL, "https://connect.stripe.com/") {
				return stripeDown
			}
			writeJSON(w, 200, map[string]string{"url": link.URL})
			return nil
		}
		var result struct {
			ID           string
			Charges      bool `json:"charges_enabled"`
			Payouts      bool `json:"payouts_enabled"`
			Capabilities struct {
				Transfers string
				Cards     string `json:"card_payments"`
			}
			Requirements struct {
				Due     []string `json:"currently_due"`
				Pending []string `json:"pending_verification"`
			}
		}
		if e = s.stripe(ctx, "accounts/"+account, "", "", nil, &result); e != nil {
			return e
		}
		enabled := result.ID == account && result.Charges && result.Payouts && result.Capabilities.Transfers == "active" && result.Capabilities.Cards == "active" && len(result.Requirements.Due)+len(result.Requirements.Pending) == 0
		if _, e = s.db.ExecContext(ctx, "UPDATE merchant_applications SET checked_at=$1,enabled=$2 WHERE user_id=$3", now, enabled, u.ID); e != nil {
			return e
		}
	case "review":
		if e = s.privileged(r, "admin", "super_admin"); e != nil {
			return e
		}
		if b.ID == u.ID || !slices.Contains([]string{"approved", "suspended", "rejected"}, b.Decision) {
			return invalid("Choose another applicant and a decision.")
		}
		tx, e := s.db.BeginTx(ctx, nil)
		if e != nil {
			return e
		}
		defer tx.Rollback()
		res, e := tx.ExecContext(ctx, `UPDATE merchant_applications SET decision=$1,reviewed_by=$2,reviewed_at=$3,seller_id=CASE WHEN $1='approved' THEN $4 ELSE seller_id END
   WHERE user_id=$5 AND ($1<>'approved' OR (enabled AND account IS NOT NULL AND checked_at>$3::bigint-86400 AND EXISTS(SELECT 1 FROM sellers WHERE id=$4)
     AND (seller_id IS NULL OR seller_id=$4) AND NOT EXISTS(SELECT 1 FROM merchant_applications other WHERE other.seller_id=$4 AND other.user_id<>$5)))`, b.Decision, u.ID, now, b.Seller, b.ID)
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return invalid("Check seller ID, account status and last Connect refresh.")
		}
		if e = s.audit(tx, r, u.ID, "Sandbox seller "+b.ID+" · "+b.Decision); e != nil {
			return e
		}
		if e = tx.Commit(); e != nil {
			return e
		}
	default:
		return missing("Unknown seller action.")
	}
	w.WriteHeader(204)
	return nil
}

func (s *Server) tickets(w http.ResponseWriter, r *http.Request) error {
	u, e := s.requireUser(r)
	if e != nil {
		return e
	}
	staff := r.URL.Query().Get("scope") == "staff"
	if staff {
		if e = s.privileged(r, "support", "admin", "super_admin"); e != nil {
			return e
		}
	}
	ctx := r.Context()
	if r.Method == "GET" {
		rows, e := s.db.QueryContext(ctx, `SELECT t.id,t.category,t.order_id,t.status,t.priority,t.assigned=$1,t.escalated IS NOT NULL,
   coalesce(json_agg(json_build_object('staff',m.staff,'internal',m.internal,'body',m.body,'time',m.created) ORDER BY m.id) FILTER(WHERE m.id IS NOT NULL),'[]')
   FROM tickets t LEFT JOIN ticket_messages m ON m.ticket=t.id AND ($2 OR NOT m.internal)
   WHERE t.user_id=$1 OR $2 GROUP BY t.id ORDER BY t.updated DESC LIMIT 100`, u.ID, staff)
		if e != nil {
			return e
		}
		defer rows.Close()
		items := []map[string]any{}
		for rows.Next() {
			var id, category, status, priority string
			var order *string
			var mine *bool
			var escalated bool
			var raw []byte
			if e = rows.Scan(&id, &category, &order, &status, &priority, &mine, &escalated, &raw); e != nil {
				return e
			}
			items = append(items, map[string]any{"id": id, "category": category, "order": order, "status": status, "priority": priority, "escalated": escalated, "mine": mine, "messages": json.RawMessage(raw)})
		}
		if e = rows.Err(); e != nil {
			return e
		}
		writeJSON(w, 200, map[string]any{"items": items})
		return nil
	}
	if e = s.limit(r, "tickets:"+u.ID, 8); e != nil {
		return e
	}
	var b struct {
		ID, Category, Order, Message, Status, Priority string
		Internal, Assign                               bool
	}
	if e = readJSON(w, r, &b); e != nil {
		return e
	}
	b.Message = strings.TrimSpace(b.Message)
	if len(b.Message) < 3 || len(b.Message) > 2500 || sensitive.MatchString(b.Message) {
		return invalid("Use 3–2500 bytes. Remove private codes and payment details.")
	}
	if !staff && (b.Internal || b.Assign || b.Priority != "" || b.Status != "") {
		return forbidden
	}
	admin := false
	if staff {
		admin = s.privileged(r, "admin", "super_admin") == nil
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	now := s.now().Unix()
	if b.ID == "" {
		if staff || !slices.Contains([]string{"account", "refund", "activation", "delivery", "payment", "dispute", "seller", "privacy", "other"}, b.Category) {
			return invalid("Choose a support topic.")
		}
		if b.Order == "" && slices.Contains([]string{"refund", "dispute", "activation"}, b.Category) {
			return invalid("Choose an order.")
		}
		b.ID, e = randomHex(10)
		if e != nil {
			return e
		}
		res, e := tx.ExecContext(ctx, `INSERT INTO tickets(id,user_id,order_id,category,created,updated)
  SELECT $1,$2,NULLIF($3,''),$4,$5,$5 WHERE $3='' OR EXISTS(SELECT 1 FROM orders WHERE id=$3 AND user_id=$2)`, b.ID, u.ID, b.Order, b.Category, now)
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return missing("Order not found.")
		}
	} else {
		if staff && (!slices.Contains([]string{"open", "pending", "resolved", "closed"}, b.Status) || !slices.Contains([]string{"normal", "high", "urgent"}, b.Priority)) {
			return invalid("Choose status and priority.")
		}
		res, e := tx.ExecContext(ctx, `UPDATE tickets SET updated=$3,status=COALESCE(NULLIF($4,''),'open'),priority=COALESCE(NULLIF($5,''),priority),assigned=CASE WHEN $6 THEN $2 ELSE assigned END
   WHERE id=$1 AND ($7 OR (user_id=$2 AND status<>'closed'))
 AND (escalated IS NULL OR NOT $7 OR $8)`, b.ID, u.ID, now, b.Status, b.Priority, b.Assign, staff, admin)
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return missing("Ticket not available.")
		}
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO ticket_messages(ticket,author,staff,internal,body,created) VALUES($1,$2,$3,$4,$5,$6)", b.ID, u.ID, staff, b.Internal, b.Message, now); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	writeJSON(w, 201, map[string]string{"id": b.ID})
	return nil
}
