package market

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"time"
)

func (s *Server) mailToken(ctx context.Context, u user, kind string) error {
	c := s.services
	if c.ResendKey == "" {
		return problem(503, "mail_unavailable", "Email delivery is not configured.")
	}
	token, e := randomHex(32)
	if e != nil {
		return e
	}
	subject := "Confirm your Checkpoint email"
	ttl := 86400
	if kind == "reset" {
		subject = "Reset your Checkpoint password"
		ttl = 1800
	}
	res, e := s.db.ExecContext(ctx, `INSERT INTO account_tokens(digest,user_id,kind,expires)
 SELECT $1,id,$3,$4 FROM users WHERE id=$2 AND password_hash<>$5 AND ($3='reset' OR verified_at IS NULL)
 ON CONFLICT(user_id,kind) DO UPDATE SET digest=excluded.digest,expires=excluded.expires`, hashText(token), u.ID, kind, s.now().Unix()+int64(ttl), []byte(demoPasswordMarker))
	if e != nil {
		return e
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil
	}
	payload, e := json.Marshal(map[string]any{"from": c.MailFrom, "to": []string{u.Email}, "subject": subject, "text": subject + "\n\n" + c.Origin + "/recover#" + kind + "=" + token + "\n\nUse this link once. If you did not request it, ignore this email."})
	if e != nil {
		return e
	}
	req, e := http.NewRequestWithContext(ctx, "POST", "https://api.resend.com/emails", bytes.NewReader(payload))
	if e != nil {
		return e
	}
	req.Header.Set("Authorization", "Bearer "+c.ResendKey)
	req.Header.Set("Content-Type", "application/json")
	resp, e := s.provider.Do(req)
	if e == nil {
		defer resp.Body.Close()
		if resp.StatusCode/100 == 2 {
			return nil
		}
	}
	return problem(502, "delivery_failed", "Email delivery is unavailable. Try again later.")
}

func (s *Server) forgot(w http.ResponseWriter, r *http.Request) error {
	var b struct{ Email string }
	if e := readJSON(w, r, &b); e != nil {
		return e
	}
	if s.services.ResendKey == "" {
		return problem(503, "mail_unavailable", "Email delivery is not configured.")
	}
	if e := s.limit(r, "recover:"+s.ip(r), 8); e != nil {
		return e
	}
	address := strings.ToLower(strings.TrimSpace(b.Email))
	if a, e := mail.ParseAddress(address); e != nil || a.Address != address || len(address) > 254 {
		return invalid("Enter your account email.")
	}
	if e := s.limit(r, "recover-email:"+address, 2); e != nil {
		return e
	}
	// Make the same bounded dispatch for every valid address. Never reveal
	// account existence by waiting for the remote mail provider on one path.
	select {
	case s.recoverySlots <- struct{}{}:
	default:
		return problem(503, "mail_busy", "Please retry in a minute.")
	}
	s.recoveryJobs.Add(1)
	go func() {
		defer s.recoveryJobs.Done()
		defer func() { <-s.recoverySlots }()
		ctx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
		defer cancel()
		var u user
		e := s.db.QueryRowContext(ctx, "SELECT id,email FROM users WHERE email=$1", address).Scan(&u.ID, &u.Email)
		if errors.Is(e, sql.ErrNoRows) {
			return
		}
		if e == nil {
			e = s.mailToken(ctx, u, "reset")
		}
		if e != nil {
			slog.Warn("recovery email dispatch failed")
		}
	}()
	w.WriteHeader(202)
	return nil
}

func (s *Server) redeem(w http.ResponseWriter, r *http.Request) error {
	var b struct{ Kind, Password, Token string }
	if e := readJSON(w, r, &b); e != nil {
		return e
	}
	if e := s.limit(r, "redeem:"+s.ip(r), 10); e != nil {
		return e
	}
	if (b.Kind != "reset" && b.Kind != "verify") || len(b.Token) != 64 {
		return invalid("Invalid recovery link.")
	}
	ctx := r.Context()
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var id string
	e = tx.QueryRowContext(ctx, "SELECT id FROM users JOIN account_tokens ON id=user_id WHERE kind=$1 AND digest=$2 AND expires>$3 FOR UPDATE OF users", b.Kind, hashText(b.Token), s.now().Unix()).Scan(&id)
	if errors.Is(e, sql.ErrNoRows) {
		return invalid("This link has expired or was already used.")
	}
	if e != nil {
		return e
	}
	if b.Kind == "verify" {
		var active bool
		if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sessions WHERE token_hash=$1 AND user_id=$2 AND expires_at>$3)", sessionHash(r), id, s.now().Unix()).Scan(&active); e != nil {
			return e
		}
		if !active {
			return problem(403, "verify_session", "Sign in to the matching account first, then reopen this link.")
		}
	}
	res, e := tx.ExecContext(ctx, "DELETE FROM account_tokens WHERE digest=$1 AND kind=$2 AND expires>$3", hashText(b.Token), b.Kind, s.now().Unix())
	if e != nil {
		return e
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return invalid("Request another link.")
	}
	if b.Kind == "reset" {
		if len([]rune(b.Password)) < 10 || len(b.Password) > 72 {
			return invalid("Use at least 10 characters and at most 72 bytes.")
		}
		h, e := passwordHash(b.Password)
		if e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "UPDATE users SET password_hash=$2,credential_version=credential_version+1,verified_at=COALESCE(verified_at,$3) WHERE id=$1", id, h, s.now().Unix()); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id=$1", id); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "DELETE FROM account_tokens WHERE user_id=$1", id); e != nil {
			return e
		}
	} else {
		if _, e = tx.ExecContext(ctx, "UPDATE users SET verified_at=$2 WHERE id=$1", id, s.now().Unix()); e != nil {
			return e
		}
	}
	if e = s.audit(tx, r, id, b.Kind); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	w.WriteHeader(204)
	return nil
}
