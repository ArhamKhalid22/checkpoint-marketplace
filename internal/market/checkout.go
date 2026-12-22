package market

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
)

const quoteLife = 5 * time.Minute

type cartRequest struct {
	OfferIDs []string `json:"offerIds"`
	Region   string   `json:"region"`
}

type cartLine struct {
	ID    string `json:"id"`
	Offer *offer `json:"offer,omitempty"`
	Issue string `json:"issue,omitempty"`
}

type cart struct {
	Lines []cartLine `json:"lines"`
	Base  int        `json:"baseCents"`
	Fee   int        `json:"feeCents"`
	Total int        `json:"totalCents"`
	Ready bool       `json:"ready"`
}

func checkCart(req cartRequest) error {
	if !activationRegion(req.Region) {
		return invalid("Select a supported activation region.")
	}
	if req.OfferIDs == nil {
		return invalid("Send offer IDs as an array.")
	}
	if len(req.OfferIDs) > 12 {
		return invalid("A cart can hold up to 12 offers.")
	}
	seen := make(map[string]bool, len(req.OfferIDs))
	for _, id := range req.OfferIDs {
		if id == "" || len(id) > 100 || seen[id] {
			return invalid("Each offer must appear once in the cart.")
		}
		seen[id] = true
	}
	return nil
}

func loadCart(ctx context.Context, db queryer, req cartRequest) (cart, error) {
	out := cart{Lines: make([]cartLine, 0, len(req.OfferIDs)), Ready: len(req.OfferIDs) > 0}
	if !out.Ready {
		return out, nil
	}
	offers, err := listOffers(ctx, db, " WHERE o.id = ANY($1::text[])", req.OfferIDs)
	if err != nil {
		return out, err
	}
	byID := make(map[string]*offer, len(offers))
	for i := range offers {
		byID[offers[i].ID] = &offers[i]
	}
	for _, id := range req.OfferIDs {
		o := byID[id]
		line := cartLine{ID: id, Offer: o}
		switch {
		case o == nil:
			line.Issue = "This offer was removed."
		case o.Stock == 0:
			line.Issue = "This offer has sold out."
		case !compatible(o.Region, req.Region):
			line.Issue = "This key cannot activate in your selected region."
		default:
			out.Base += o.Base
			out.Fee += o.Fee
			out.Total += o.Total
		}
		if line.Issue != "" {
			out.Ready = false
		}
		out.Lines = append(out.Lines, line)
	}
	return out, nil
}

func (s *Server) previewCart(w http.ResponseWriter, r *http.Request) error {
	var req cartRequest
	if err := readJSON(w, r, &req); err != nil {
		return err
	}
	if err := checkCart(req); err != nil {
		return err
	}
	result, err := loadCart(r.Context(), s.db, req)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, result)
	return nil
}

type lockedLine struct {
	ID   string `json:"i"`
	Base int    `json:"b"`
	Fee  int    `json:"f"`
}

type lockedQuote struct {
	User      string       `json:"u"`
	Region    string       `json:"r"`
	ExpiresAt int64        `json:"e"`
	Nonce     string       `json:"n"`
	CartID    string       `json:"c,omitempty"`
	Lines     []lockedLine `json:"l"`
}

func lockedLines(cart cart) []lockedLine {
	result := make([]lockedLine, 0, len(cart.Lines))
	for _, line := range cart.Lines {
		if line.Issue == "" {
			result = append(result, lockedLine{line.ID, line.Offer.Base, line.Offer.Fee})
		}
	}
	return result
}

func (s *Server) sign(data []byte) []byte {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write(data)
	return mac.Sum(nil)
}

func (s *Server) quote(w http.ResponseWriter, r *http.Request) error {
	actor, err := s.requireUser(r)
	if err != nil {
		return err
	}
	var req struct {
		cartRequest
		CartID string `json:"cartId,omitempty"`
	}
	if err := readJSON(w, r, &req); err != nil {
		return err
	}
	if err := checkCart(req.cartRequest); err != nil {
		return err
	}
	var cartID string
	if req.CartID != "" {
		var ok bool
		cartID, ok = checkoutID(req.CartID)
		if !ok {
			return invalid("Send a UUID for the cart revision.")
		}
	}
	basket, err := loadCart(r.Context(), s.db, req.cartRequest)
	if err != nil {
		return err
	}
	if !basket.Ready {
		return cartChanged()
	}
	expires := s.now().Add(quoteLife).Unix()
	nonce, err := randomHex(12)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(lockedQuote{User: actor.ID, Region: req.Region, ExpiresAt: expires, Nonce: nonce, CartID: cartID, Lines: lockedLines(basket)})
	if err != nil {
		return err
	}
	// Do not make delivery depend on analytics. Discard a delayed observation.
	revision := cartID
	if revision == "" {
		revision = nonce
	}
	track, stop := context.WithTimeout(r.Context(), 100*time.Millisecond)
	_, trackErr := s.db.ExecContext(track, "INSERT INTO quoted_carts VALUES($1,$2,$3) ON CONFLICT DO NOTHING", actor.ID, revision, s.now().Unix())
	stop()
	if trackErr != nil {
		slog.Warn("quote observation missed")
	}
	codec := base64.RawURLEncoding
	token := codec.EncodeToString(payload) + "." + codec.EncodeToString(s.sign(payload))
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "expiresAt": expires, "cart": basket})
	return nil
}

func (s *Server) verifyQuote(token, userID string) (lockedQuote, error) {
	var quote lockedQuote
	codec := base64.RawURLEncoding
	body, signature, hasDelimiter := strings.Cut(token, ".")
	if !hasDelimiter {
		return quote, invalid("The price quote is invalid.")
	}
	data, err1 := codec.DecodeString(body)
	mac, err2 := codec.DecodeString(signature)
	if err1 != nil || err2 != nil || !hmac.Equal(s.sign(data), mac) || json.Unmarshal(data, &quote) != nil {
		return quote, invalid("The price quote does not belong to this session.")
	}
	if quote.User != userID {
		return quote, problem(http.StatusForbidden, "quote_owner_mismatch", "Sign in with the account that started this checkout.")
	}
	return quote, nil
}

func cartChanged() *fault {
	return problem(http.StatusConflict, "cart_changed", "Your cart changed. Review current prices and availability before paying.")
}

func checkoutID(raw string) (string, bool) {
	decoded, err := hex.DecodeString(strings.ReplaceAll(raw, "-", ""))
	if err != nil || len(decoded) != 16 || len(raw) > 36 {
		return "", false
	}
	return hex.EncodeToString(decoded), true
}

type orderItem struct {
	OfferID     string      `json:"offerId"`
	ProductSlug string      `json:"productSlug"`
	Title       string      `json:"title"`
	Seller      string      `json:"seller"`
	Platform    string      `json:"platform"`
	Region      string      `json:"region"`
	Image       string      `json:"image"`
	Base        int         `json:"baseCents"`
	Fee         int         `json:"feeCents"`
	Key         string      `json:"key"`
	Passport    keyPassport `json:"passport"`
}

type keyPassport struct {
	SellerVerification   string  `json:"sellerVerification"`
	SellerVerifiedAt     *int64  `json:"sellerVerifiedAt,omitempty"`
	SupplierProvenance   string  `json:"supplierProvenance"`
	SupplierName         *string `json:"supplierName,omitempty"`
	ProvenanceReviewedAt *int64  `json:"provenanceReviewedAt,omitempty"`
	ProductRegion        string  `json:"productRegion"`
	Platform             string  `json:"platform"`
	InventoryBatch       *string `json:"inventoryBatch,omitempty"`
	DeliveryStatus       string  `json:"deliveryStatus"`
	DeliveredAt          *int64  `json:"deliveredAt,omitempty"`
}

func nullInt64(value sql.NullInt64) *int64 {
	if !value.Valid {
		return nil
	}
	return &value.Int64
}

func nullString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

type order struct {
	Merchant    string      `json:"merchant,omitempty"`
	PaymentMode string      `json:"paymentMode,omitempty"`
	ID          string      `json:"id"`
	CreatedAt   int64       `json:"createdAt"`
	Region      string      `json:"region"`
	Total       int         `json:"totalCents"`
	Items       []orderItem `json:"items"`
}

func (s *Server) checkout(w http.ResponseWriter, r *http.Request) error {
	if s.services.StripeKey != "" {
		return problem(403, "sandbox_only", "This environment only supports Stripe test checkout.")
	}
	actor, err := s.requireUser(r)
	if err != nil {
		return err
	}
	var req struct {
		Token   string `json:"token"`
		Payment string `json:"payment"`
	}
	if err := readJSON(w, r, &req); err != nil {
		return err
	}
	idem, validID := checkoutID(r.Header.Get("Idempotency-Key"))
	if !validID || req.Token == "" || (req.Payment != "approve" && req.Payment != "decline") {
		return invalid("Send a payment scenario, a quote and a UUID idempotency key.")
	}
	requestHash := sha256.Sum256([]byte(req.Payment + "\x00" + req.Token))
	ctx := r.Context()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// All commits for one buyer inspect existing attempts in order.
	var lockedBuyer string
	if err := tx.QueryRowContext(ctx, "SELECT id FROM users WHERE id=$1 FOR NO KEY UPDATE", actor.ID).Scan(&lockedBuyer); err != nil {
		return err
	}
	var existingID string
	var existingHash []byte
	err = tx.QueryRowContext(ctx, "SELECT id,request_hash FROM orders WHERE user_id=$1 AND request_key=$2", actor.ID, idem).Scan(&existingID, &existingHash)
	if err == nil {
		if !bytes.Equal(existingHash, requestHash[:]) {
			return problem(http.StatusConflict, "idempotency_conflict", "This payment identifier already belongs to a different attempt.")
		}
		return s.replayOrder(w, ctx, tx, actor.ID, existingID)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	quote, err := s.verifyQuote(req.Token, actor.ID)
	if err != nil {
		return err
	}
	if quote.CartID != "" {
		var held bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sandbox_payments WHERE user_id=$1 AND cart_id=$2 AND status='pending')", actor.ID, quote.CartID).Scan(&held); err != nil {
			return err
		}
		if held {
			return cartChanged()
		}
		err := tx.QueryRowContext(ctx, "SELECT id FROM orders WHERE user_id=$1 AND cart_id=$2", actor.ID, quote.CartID).Scan(&existingID)
		if err == nil {
			if req.Payment == "decline" {
				return problem(http.StatusConflict, "quote_used", "This cart was already paid. Your keys are available in order history.")
			}
			return s.replayOrder(w, ctx, tx, actor.ID, existingID)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	if quote.ExpiresAt <= s.now().Unix() {
		return problem(http.StatusConflict, "quote_expired", "Your price quote expired. Review a new quote to continue.")
	}
	var consumed bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM orders WHERE user_id=$1 AND quote_nonce=$2)", actor.ID, quote.Nonce).Scan(&consumed); err != nil {
		return err
	}
	if consumed {
		return problem(http.StatusConflict, "quote_used", "This quote was already paid. Your keys are available in order history.")
	}
	ids := make([]string, 0, len(quote.Lines))
	for _, line := range quote.Lines {
		ids = append(ids, line.ID)
	}
	// Sort lock acquisition so buyers with overlapping carts cannot deadlock on opposite line order.
	// The separate cart read below sees stock committed by a preceding lock holder.
	var lockedOffers int
	if err := tx.QueryRowContext(ctx, `
		SELECT count(*) FROM (
			SELECT id FROM offers WHERE id=ANY($1::text[]) ORDER BY id FOR NO KEY UPDATE
		) locked
	`, ids).Scan(&lockedOffers); err != nil {
		return err
	}
	if lockedOffers != len(ids) {
		return cartChanged()
	}
	basket, err := loadCart(ctx, tx, cartRequest{OfferIDs: ids, Region: quote.Region})
	if err != nil {
		return err
	}
	if !basket.Ready || !slices.Equal(quote.Lines, lockedLines(basket)) {
		return cartChanged()
	}
	if req.Payment == "decline" {
		return problem(http.StatusPaymentRequired, "payment_declined", "The test payment was declined. Your cart is ready for another attempt.")
	}
	result, err := s.fulfill(ctx, tx, actor.ID, quote, basket, idem, requestHash[:], "")
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, result)
	return nil
}

func (s *Server) fulfill(ctx context.Context, tx *sql.Tx, buyerID string, quote lockedQuote, basket cart, idem string, requestHash []byte, hold string) (order, error) {
	id, err := randomHex(12)
	if err != nil {
		return order{}, err
	}
	when := s.now().Unix()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO orders (id,user_id,request_key,request_hash,quote_nonce,created_at,region,total_cents,cart_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,NULLIF($9,''))
	`, id, buyerID, idem, requestHash[:], quote.Nonce, when, quote.Region, basket.Total, quote.CartID); err != nil {
		return order{}, err
	}
	result := order{ID: id, CreatedAt: when, Region: quote.Region, Total: basket.Total, Items: make([]orderItem, 0, len(basket.Lines))}
	for position, line := range basket.Lines {
		o := line.Offer
		var keyID int64
		var code string
		var sealed []byte
		var verifiedAt, provenanceReviewedAt, deliveredAt sql.NullInt64
		var supplierName, batchReference sql.NullString
		var sellerVerification, provenance string
		err = tx.QueryRowContext(ctx, `
			WITH claimed AS (
				UPDATE inventory_keys SET order_id=$1, delivered_at=$3, hold=NULL WHERE id=(
					SELECT id FROM eligible_inventory WHERE offer_id=$2
                      AND hold IS NOT DISTINCT FROM NULLIF($4::text,'') ORDER BY id LIMIT 1
                ) AND order_id IS NULL AND hold IS NOT DISTINCT FROM NULLIF($4::text,'')
				RETURNING id,offer_id,code,sealed_code,provenance_status,provenance_reviewed_at,batch_reference,delivered_at,supplier_name
			)
			SELECT claimed.id,claimed.code,claimed.sealed_code,s.verification_status,s.verified_at,claimed.provenance_status,
				claimed.provenance_reviewed_at,
				CASE WHEN claimed.provenance_status='verified' THEN claimed.supplier_name ELSE NULL END,
				CASE WHEN claimed.provenance_status='verified' THEN claimed.batch_reference ELSE NULL END,
				claimed.delivered_at
			FROM claimed JOIN offers o ON o.id=claimed.offer_id JOIN sellers s ON s.id=o.seller_id
		`, id, o.ID, when, hold).Scan(&keyID, &code, &sealed, &sellerVerification, &verifiedAt, &provenance,
			&provenanceReviewedAt, &supplierName, &batchReference, &deliveredAt)
		if errors.Is(err, sql.ErrNoRows) {
			return order{}, cartChanged()
		}
		if err != nil {
			return order{}, err
		}
		if sealed != nil {
			code, err = s.unseal(sealed, fmt.Sprintf("inventory:%s:%d", o.ID, keyID))
			if err != nil {
				return order{}, err
			}
		}
		passport := keyPassport{SellerVerification: sellerVerification, SellerVerifiedAt: nullInt64(verifiedAt),
			SupplierProvenance: provenance, SupplierName: nullString(supplierName), ProvenanceReviewedAt: nullInt64(provenanceReviewedAt),
			ProductRegion: o.Region, Platform: o.Platform, InventoryBatch: nullString(batchReference),
			DeliveryStatus: "delivered", DeliveredAt: nullInt64(deliveredAt)}
		item := orderItem{OfferID: o.ID, ProductSlug: o.ProductSlug, Title: o.Title, Seller: o.Seller, Platform: o.Platform,
			Region: o.Region, Image: o.Image, Base: o.Base, Fee: o.Fee, Key: code, Passport: passport}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO order_items (order_id,offer_id,key_id,product_slug,title,seller,platform,region,image,base_cents,fee_cents,position,
				seller_verification_status,seller_verified_at,supplier_name,provenance_status,provenance_reviewed_at,batch_reference,delivered_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
		`, id, o.ID, keyID, item.ProductSlug, item.Title, item.Seller, item.Platform, item.Region, item.Image, item.Base, item.Fee, position,
			passport.SellerVerification, passport.SellerVerifiedAt, passport.SupplierName, passport.SupplierProvenance,
			passport.ProvenanceReviewedAt, passport.InventoryBatch, passport.DeliveredAt); err != nil {
			return order{}, err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE order_items SET review_id=(SELECT review_id FROM inventory_keys WHERE id=$1) WHERE key_id=$1", keyID); err != nil {
			return order{}, err
		}
		result.Items = append(result.Items, item)
	}
	return result, nil
}

func (s *Server) replayOrder(w http.ResponseWriter, ctx context.Context, tx *sql.Tx, userID, orderID string) error {
	result, err := s.fetchOrders(ctx, tx, userID, orderID)
	if err != nil {
		return err
	}
	if len(result) != 1 {
		return errors.New("committed attempt has no receipt")
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	w.Header().Set("Idempotent-Replay", "true")
	writeJSON(w, http.StatusOK, result[0])
	return nil
}

func (s *Server) fetchOrders(ctx context.Context, db queryer, userID, id string) ([]order, error) {
	rows, err := db.QueryContext(ctx, `
			SELECT o.id,o.created_at,o.region,o.total_cents,coalesce(pay.merchant_name,''),
                CASE WHEN pay.id IS NULL THEN '' WHEN pay.account='' THEN 'platform' ELSE 'seller' END,
				i.offer_id,i.product_slug,i.title,i.seller,i.platform,i.region,i.image,i.base_cents,i.fee_cents,CASE WHEN $2='' THEN '' ELSE k.code END,CASE WHEN $2<>'' THEN k.sealed_code END,k.id,
				i.seller_verification_status,i.seller_verified_at,i.provenance_status,i.provenance_reviewed_at,
				CASE WHEN i.provenance_status='verified' THEN i.supplier_name ELSE NULL END,
				CASE WHEN i.provenance_status='verified' THEN i.batch_reference ELSE NULL END,i.delivered_at
		FROM orders o JOIN order_items i ON i.order_id=o.id
		JOIN inventory_keys k ON k.id=i.key_id AND k.order_id=o.id
 LEFT JOIN sandbox_payments pay ON pay.order_id=o.id
		WHERE o.user_id=$1 AND ($2='' OR o.id=$2)
		ORDER BY o.created_at DESC,o.id,i.position
	`, userID, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]order, 0)
	for rows.Next() {
		var o order
		var i orderItem
		var sealed []byte
		var keyID int64
		var sellerVerifiedAt, provenanceReviewedAt, deliveredAt sql.NullInt64
		var supplierName, batchReference sql.NullString
		if err := rows.Scan(&o.ID, &o.CreatedAt, &o.Region, &o.Total, &o.Merchant, &o.PaymentMode, &i.OfferID, &i.ProductSlug, &i.Title, &i.Seller,
			&i.Platform, &i.Region, &i.Image, &i.Base, &i.Fee, &i.Key, &sealed, &keyID, &i.Passport.SellerVerification, &sellerVerifiedAt,
			&i.Passport.SupplierProvenance, &provenanceReviewedAt, &supplierName, &batchReference, &deliveredAt); err != nil {
			return nil, err
		}
		if sealed != nil {
			i.Key, err = s.unseal(sealed, fmt.Sprintf("inventory:%s:%d", i.OfferID, keyID))
			if err != nil {
				return nil, err
			}
		}
		i.Passport.SellerVerifiedAt = nullInt64(sellerVerifiedAt)
		i.Passport.SupplierName = nullString(supplierName)
		i.Passport.ProvenanceReviewedAt = nullInt64(provenanceReviewedAt)
		i.Passport.ProductRegion, i.Passport.Platform = i.Region, i.Platform
		i.Passport.InventoryBatch = nullString(batchReference)
		i.Passport.DeliveryStatus = "not_delivered"
		if deliveredAt.Valid {
			i.Passport.DeliveryStatus = "delivered"
			i.Passport.DeliveredAt = nullInt64(deliveredAt)
		}
		last := len(result) - 1
		if last >= 0 && result[last].ID == o.ID {
			result[last].Items = append(result[last].Items, i)
		} else {
			o.Items = []orderItem{i}
			result = append(result, o)
		}
	}
	return result, rows.Err()
}

func (s *Server) orderHistory(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	orders, err := s.fetchOrders(r.Context(), s.db, u.ID, "")
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": orders})
	return nil
}

func (s *Server) orderDetails(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	orders, err := s.fetchOrders(r.Context(), s.db, u.ID, r.PathValue("id"))
	if err != nil {
		return err
	}
	if len(orders) == 0 {
		return missing("This order was not found.")
	}
	writeJSON(w, http.StatusOK, orders[0])
	return nil
}
