package market

import (
	"database/sql"
	"net/http"
	"regexp"
	"slices"
	"strings"
)

var handlePattern = regexp.MustCompile("^[a-z][a-z0-9-]{2,31}$")

func (s *Server) creatorDirectory(w http.ResponseWriter, r *http.Request) error {
	h := r.URL.Query().Get("handle")
	if h != "" && !handlePattern.MatchString(h) {
		return invalid("Invalid storefront.")
	}
	return s.result(w, r, `SELECT coalesce(json_agg(p ORDER BY handle),'[]') FROM (
 SELECT c.handle,c.display_name AS name,c.introduction AS bio,c.developer,c.picks,c.reviewed
 FROM creator_pages c JOIN users u ON u.id=c.owner_id
 WHERE c.status='approved' AND u.verified_at IS NOT NULL AND ($1='' OR c.handle=$1) ORDER BY c.handle LIMIT 100) p`, h)
}
func (s *Server) creatorStudio(w http.ResponseWriter, r *http.Request) error {
	u, e := s.requireUser(r)
	if e != nil {
		return e
	}
	review := r.URL.Query().Get("scope") == "review"
	if review {
		if e = s.privileged(r, "admin", "super_admin"); e != nil {
			return e
		}
	} else if e = s.privileged(r); e != nil {
		return e
	}
	if r.Method == "GET" {
		return s.result(w, r, `SELECT coalesce(json_agg(p),'[]') FROM (
   SELECT handle,display_name AS name,introduction AS bio,developer,picks,status,version,evidence_ref AS evidence,
    (SELECT count(*) FROM credited_orders WHERE creator=owner_id) AS referrals,
    (SELECT count(receipt) FROM credited_orders WHERE creator=owner_id) AS orders
   FROM creator_pages WHERE ($2 OR owner_id=$1) ORDER BY status='pending' DESC,handle LIMIT 100) p`, u.ID, review)
	}
	if e = s.limit(r, "storefront:"+u.ID, 8); e != nil {
		return e
	}
	var b struct {
		Handle, Name, Bio, Evidence, Decision string
		Developer                             bool
		Picks                                 []string
		Version                               int
	}
	if e = readJSON(w, r, &b); e != nil {
		return e
	}
	if !handlePattern.MatchString(b.Handle) {
		return invalid("Use 3–32 lowercase letters, digits or hyphens, starting with a letter.")
	}
	ctx := r.Context()
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	now := s.now().Unix()
	var res sql.Result
	if review {
		if !slices.Contains([]string{"approved", "rejected", "suspended"}, b.Decision) {
			return invalid("Choose a review decision.")
		}
		res, e = tx.ExecContext(ctx, `UPDATE creator_pages SET status=$1,reviewer=$2,reviewed=$3,version=version+1
  WHERE handle=$4 AND version=$5 AND owner_id<>$2 AND (status='pending' OR (status='approved' AND $1='suspended'))`, b.Decision, u.ID, now, b.Handle, b.Version)
		if e == nil && b.Decision == "suspended" {
			if n, _ := res.RowsAffected(); n == 1 {
				_, e = tx.ExecContext(ctx, `UPDATE creator_optins SET ends=greatest(started,$2::bigint) WHERE ends>$2 AND creator=(SELECT owner_id FROM creator_pages WHERE handle=$1)`, b.Handle, now)
			}
		}
	} else {
		b.Name = strings.TrimSpace(b.Name)
		b.Bio = strings.TrimSpace(b.Bio)
		if len(b.Name) < 2 || len(b.Name) > 60 || len(b.Bio) < 5 || len(b.Bio) > 350 || !refPattern.MatchString(b.Evidence) ||
			sensitive.MatchString(b.Name+" "+b.Bio) || len(b.Picks) < 1 || len(b.Picks) > 12 {
			return invalid("Provide a display name, a short description, a private evidence reference and 1–12 games.")
		}
		if e = lockStartup(ctx, tx, ":creators"); e != nil {
			return e
		}
		if b.Version == 0 {
			res, e = tx.ExecContext(ctx, `INSERT INTO creator_pages(owner_id,handle,display_name,introduction,developer,evidence_ref,picks)
   SELECT $1,$2,$3,$4,$5,$6,$7::text[] WHERE cardinality($7::text[])=(SELECT count(*) FROM products WHERE slug=ANY($7::text[]))
   ON CONFLICT DO NOTHING`, u.ID, b.Handle, b.Name, b.Bio, b.Developer, b.Evidence, b.Picks)
		} else {
			res, e = tx.ExecContext(ctx, `UPDATE creator_pages SET display_name=$3,introduction=$4,developer=$5,evidence_ref=$6,picks=$7::text[],
    status='pending',reviewer=NULL,reviewed=NULL,version=version+1 WHERE owner_id=$1 AND handle=$2 AND version=$8 AND status='rejected'
    AND cardinality($7::text[])=(SELECT count(*) FROM products WHERE slug=ANY($7::text[]))`, u.ID, b.Handle, b.Name, b.Bio, b.Developer, b.Evidence, b.Picks, b.Version)
		}
	}
	if e != nil {
		return e
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return problem(409, "creator_conflict", "Check the handle, product choices and current review status. Self-review is unavailable.")
	}
	if e = s.audit(tx, r, u.ID, "Storefront "+b.Handle+" "+b.Decision); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	w.WriteHeader(204)
	return nil
}

func (s *Server) attribution(w http.ResponseWriter, r *http.Request) error {
	u, e := s.requireUser(r)
	if e != nil {
		return e
	}
	now := s.now().Unix()
	if r.Method == "GET" {
		return s.result(w, r, `SELECT coalesce((SELECT json_build_object('handle',handle,'ends',ends) FROM creator_optins
  JOIN creator_pages ON creator=owner_id WHERE buyer=$1 AND ends>$2 AND status='approved' LIMIT 1),'{}')`, u.ID, now)
	}
	var b struct{ Action, Handle string }
	if e = readJSON(w, r, &b); e != nil {
		return e
	}
	if e = s.limit(r, "attribution:"+u.ID, 8); e != nil {
		return e
	}
	ctx := r.Context()
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = lockStartup(ctx, tx, ":attribution:"+u.ID); e != nil {
		return e
	}
	switch b.Action {
	case "stop":
		_, e = tx.ExecContext(ctx, "UPDATE creator_optins SET ends=greatest(started,$2::bigint) WHERE buyer=$1 AND ends>=$2", u.ID, now)
	case "credit":
		var res sql.Result
		res, e = tx.ExecContext(ctx, `INSERT INTO creator_optins (buyer,creator,started,ends,picks)
   SELECT $1,p.owner_id,$3,$3::bigint+604800,p.picks FROM creator_pages p JOIN users u ON p.owner_id=u.id
   WHERE u.verified_at IS NOT NULL AND p.handle=$2 AND p.status='approved' AND p.owner_id<>$1
   AND NOT EXISTS(SELECT 1 FROM creator_optins WHERE buyer=$1 AND ends>$3)
   FOR SHARE OF p ON CONFLICT DO NOTHING`, u.ID, b.Handle, now)
		if e == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				return problem(409, "attribution_unavailable", "Check the storefront and your current referral. Self-referrals are unavailable.")
			}
		}
	default:
		return invalid("Choose whether to credit a creator.")
	}
	if e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	w.WriteHeader(204)
	return nil
}
