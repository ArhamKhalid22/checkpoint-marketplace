package market

import (
	"bytes"
	"database/sql"
	"image"
	"image/jpeg"
	_ "image/png"
	"net/http"
	"strings"
)

func (s *Server) caseDetail(w http.ResponseWriter, r *http.Request) error {
	u, e := s.requireUser(r)
	if e != nil {
		return e
	}
	id := r.PathValue("ticket")
	staff := r.URL.Query().Get("scope") == "staff"
	if staff {
		if e = s.privileged(r, "support", "admin", "super_admin"); e != nil {
			return e
		}
	}
	return s.result(w, r, `SELECT json_build_object('escalated',t.escalated,'canUpload',$4::boolean,
 'events',(SELECT json_agg(json_build_object('at',created,'state',state) ORDER BY id) FROM case_events WHERE ticket=t.id),
 'images',coalesce((SELECT json_agg(json_build_object('id',id,'at',created) ORDER BY created) FROM case_images WHERE ticket=t.id),'[]'),
 'sellers',coalesce((SELECT json_agg(json_build_object('id',a.seller_id,'name',s.name) ORDER BY s.name)
  FROM merchant_applications a JOIN sellers s ON s.id=a.seller_id
  WHERE a.decision='approved' AND a.enabled AND a.checked_at>$5 AND a.user_id<>t.user_id AND EXISTS(
   SELECT 1 FROM order_items i JOIN offers o ON o.id=i.offer_id WHERE i.order_id=t.order_id AND o.seller_id=a.seller_id)),'[]'),
 'messages',coalesce((SELECT json_agg(json_build_object('at',m.created,'seller',s.name,'outbound',NOT m.from_seller,'body',m.body) ORDER BY m.id)
  FROM seller_messages m JOIN sellers s ON s.id=m.seller_id WHERE m.ticket=t.id),'[]'))
 FROM tickets t WHERE t.id=$1 AND (t.user_id=$2 OR $3)`, id, u.ID, staff, s.vault != nil, s.now().Unix()-86400)
}

func (s *Server) evidence(w http.ResponseWriter, r *http.Request) error {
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
	var data []byte
	id := r.PathValue("id")
	e = s.db.QueryRowContext(r.Context(), "SELECT i.data FROM case_images i JOIN tickets t ON t.id=i.ticket WHERE i.id=$1 AND (t.user_id=$2 OR $3)", id, u.ID, staff).Scan(&data)
	if e == sql.ErrNoRows {
		return missing("Attachment unavailable.")
	}
	if e != nil {
		return e
	}
	raw, e := s.unseal(data, "evidence:"+id)
	if e != nil {
		return e
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Disposition", `attachment; filename="evidence.jpg"`)
	_, e = w.Write([]byte(raw))
	return e
}

func cleanImage(raw []byte) ([]byte, error) {
	if len(raw) == 0 || len(raw) > 1048576 {
		return nil, invalid("Use a JPEG or PNG of at most 1 MiB.")
	}
	c, kind, e := image.DecodeConfig(bytes.NewReader(raw))
	if e != nil || (kind != "png" && kind != "jpeg") || c.Width < 1 || c.Height < 1 || c.Width > 2400 || c.Height > 2400 || c.Width*c.Height > 4000000 {
		return nil, invalid("Choose a valid JPEG or PNG up to 2400 pixels per side and four megapixels.")
	}
	v, _, e := image.Decode(bytes.NewReader(raw))
	if e != nil {
		return nil, invalid("Invalid image.")
	}
	var out bytes.Buffer
	if e = jpeg.Encode(&out, v, &jpeg.Options{Quality: 88}); e != nil || out.Len() > 1048576 {
		return nil, invalid("Use a smaller image.")
	}
	return out.Bytes(), nil
}

func (s *Server) caseAction(w http.ResponseWriter, r *http.Request) error {
	u, e := s.requireUser(r)
	if e != nil {
		return e
	}
	if e = s.limit(r, "case:"+u.ID, 8); e != nil {
		return e
	}
	var b struct {
		Action, Seller, Message string
		Image                   []byte
	}
	if e = readBoundedJSON(w, r, &b, 1450000); e != nil {
		return e
	}
	id := r.PathValue("ticket")
	ctx := r.Context()
	sellerReply := b.Action == "reply"
	if sellerReply {
		_, b.Seller, e = s.merchant(r)
		if e != nil {
			return e
		}
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	now := s.now().Unix()
	var owner string
	var order *string
	e = tx.QueryRowContext(ctx, `SELECT user_id,order_id FROM tickets WHERE id=$1 AND status<>'closed'
 AND (user_id=$2 OR ($3 AND EXISTS(SELECT 1 FROM seller_messages WHERE ticket=$1 AND seller_id=$4))) FOR UPDATE`, id, u.ID, sellerReply, b.Seller).Scan(&owner, &order)
	if e == sql.ErrNoRows {
		return missing("Case unavailable.")
	}
	if e != nil {
		return e
	}
	switch b.Action {
	case "escalate":
		if order == nil {
			return invalid("Select an order-linked request.")
		}
		_, e = tx.ExecContext(ctx, "UPDATE tickets SET escalated=$1,status='open',priority='urgent',assigned=NULL,updated=$1 WHERE id=$2 AND escalated IS NULL", now, id)
	case "upload":
		if s.vault == nil {
			return problem(503, "vault_required", "Protected storage is unavailable.")
		}
		var n int
		if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM case_images WHERE ticket=$1", id).Scan(&n); e != nil {
			return e
		}
		if n >= 3 {
			return invalid("Three attachments maximum.")
		}
		raw, err := cleanImage(b.Image)
		if err != nil {
			return err
		}
		attachment, err := randomHex(16)
		if err != nil {
			return err
		}
		sealed := s.vault.Seal(nil, nil, raw, []byte("evidence:"+attachment))
		_, e = tx.ExecContext(ctx, "INSERT INTO case_images VALUES($1,$2,$3,$4)", attachment, id, sealed, now)
		if e == nil {
			_, e = tx.ExecContext(ctx, "UPDATE tickets SET updated=$1 WHERE id=$2", now, id)
		}
	case "message", "reply":
		b.Message = strings.TrimSpace(b.Message)
		if len(b.Message) < 3 || len(b.Message) > 1500 || sensitive.MatchString(b.Message) {
			return invalid("Use 3–1500 bytes and omit private details.")
		}
		var result sql.Result
		result, e = tx.ExecContext(ctx, `INSERT INTO seller_messages(ticket,seller_id,body,from_seller,created)
  SELECT $1,$2,$3,$4,$5 WHERE EXISTS(
    SELECT 1 FROM order_items i JOIN offers o ON i.offer_id=o.id JOIN merchant_applications a ON a.seller_id=o.seller_id
    WHERE i.order_id=$6 AND a.seller_id=$2 AND a.decision='approved' AND a.enabled AND a.checked_at>$5::bigint-86400
    AND a.user_id<>$7 AND (NOT $4 OR a.user_id=$8))
  AND (NOT $4 OR EXISTS (SELECT 1 FROM seller_messages WHERE ticket=$1 AND seller_id=$2 AND NOT from_seller))`, id, b.Seller, b.Message, sellerReply, now, order, owner, u.ID)
		if e != nil {
			return e
		}
		if n, _ := result.RowsAffected(); n == 0 {
			return missing("Seller channel unavailable.")
		}
		_, e = tx.ExecContext(ctx, "UPDATE tickets SET updated=$1 WHERE id=$2", now, id)
	default:
		return invalid("Choose a case action.")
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

func (s *Server) sellerCases(w http.ResponseWriter, r *http.Request) error {
	_, seller, e := s.merchant(r)
	if e != nil {
		return e
	}
	return s.result(w, r, `SELECT coalesce(json_agg(c ORDER BY c.updated DESC),'[]') FROM (
 SELECT t.id,t.status,t.updated,json_agg(json_build_object('body',m.body,'at',m.created,'outbound',m.from_seller) ORDER BY m.id) AS messages
 FROM seller_messages m JOIN tickets t ON t.id=m.ticket WHERE m.seller_id=$1 GROUP BY t.id ORDER BY t.updated DESC LIMIT 100) c`, seller)
}
