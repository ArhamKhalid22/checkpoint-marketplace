package market

import (
	"bytes"
	"database/sql"
	"errors"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/oauth2"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
)

func (s *Server) googleConfig() *oauth2.Config {
	return &oauth2.Config{ClientID: s.services.GoogleID, ClientSecret: s.services.GoogleSecret, RedirectURL: s.services.Origin + "/api/auth/google/callback", Scopes: []string{"openid", "email"}, Endpoint: oauth2.Endpoint{AuthURL: "https://accounts.google.com/o/oauth2/v2/auth", TokenURL: "https://oauth2.googleapis.com/token", AuthStyle: oauth2.AuthStyleInParams}}
}
func (s *Server) flowCookie(w http.ResponseWriter, name, value string, seconds int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/api/auth/", HttpOnly: true, Secure: s.secureCookies, SameSite: http.SameSiteLaxMode, MaxAge: seconds})
}

// Only internal screens are eligible. Never redirect to user-supplied URLs.
func googleDestination(next string) string {
	switch next {
	case "/checkout", "/cart", "/account", "/wishlist", "/support", "/payments", "/sell", "/merchant", "/insights", "/seller-cases", "/creators":
		return next
	}
	return "/orders"
}

func (s *Server) googleStart(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		Link     bool
		Password string
		Next     string
	}
	if e := readJSON(w, r, &b); e != nil {
		return e
	}
	if s.services.GoogleID == "" {
		return missing("Google sign-in is unavailable.")
	}
	if e := s.limit(r, "google:"+s.ip(r), 10); e != nil {
		return e
	}
	ctx := r.Context()
	var link []byte
	if b.Link {
		u, e := s.requireUser(r)
		if e != nil {
			return e
		}
		if e = s.limit(r, "google-link:"+u.ID, 5); e != nil {
			return e
		}
		var hash []byte
		if e = s.db.QueryRowContext(ctx, "SELECT password_hash FROM users WHERE id=$1", u.ID).Scan(&hash); e != nil {
			return e
		}
		if bcrypt.CompareHashAndPassword(hash, []byte(b.Password)) != nil {
			return problem(403, "credentials", "Enter your current password.")
		}
		link = sessionHash(r)
	}
	state, nonce, browser, verifier := oauth2.GenerateVerifier(), oauth2.GenerateVerifier(), oauth2.GenerateVerifier(), oauth2.GenerateVerifier()
	if _, e := s.db.ExecContext(ctx, "DELETE FROM google_flows WHERE expires<=$1", s.now().Unix()); e != nil {
		return e
	}
	_, e := s.db.ExecContext(ctx, "INSERT INTO google_flows(state_hash,browser_hash,verifier,nonce,expires,link_session,destination) VALUES($1,$2,$3,$4,$5,$6,$7)", hashText(state), hashText(browser), verifier, nonce, s.now().Unix()+300, link, googleDestination(b.Next))
	if e != nil {
		return e
	}
	s.flowCookie(w, "google_state", browser, 300)
	writeJSON(w, 200, map[string]string{"url": s.googleConfig().AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier))})
	return nil
}

func (s *Server) googleCallback(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Referrer-Policy", "no-referrer")
	redirect := func(path string) error { http.Redirect(w, r, path, 303); return nil }
	failed := "/signin?google=failed"
	browser, e := r.Cookie("google_state")
	if e != nil || s.services.GoogleID == "" {
		return redirect(failed)
	}
	s.flowCookie(w, "google_state", "", -1)
	ctx := r.Context()
	var verifier, nonce, destination string
	var link []byte
	q := r.URL.Query()
	e = s.db.QueryRowContext(ctx, `DELETE FROM google_flows WHERE state_hash=$1 AND browser_hash=$2 AND expires>$3 RETURNING verifier,nonce,link_session,destination`, hashText(q.Get("state")), hashText(browser.Value), s.now().Unix()).Scan(&verifier, &nonce, &link, &destination)
	destination = googleDestination(destination)
	suffix := ""
	if destination != "/orders" {
		suffix = "&next=" + url.QueryEscape(destination)
		failed += suffix
	}
	if e != nil || q.Get("code") == "" {
		return redirect(failed)
	}
	ctx = oidc.ClientContext(ctx, s.provider)
	token, e := s.googleConfig().Exchange(ctx, q.Get("code"), oauth2.VerifierOption(verifier))
	if e != nil {
		return redirect(failed)
	}
	raw, _ := token.Extra("id_token").(string)
	provider, e := oidc.NewProvider(ctx, "https://accounts.google.com")
	if e != nil {
		return redirect(failed)
	}
	idToken, e := provider.Verifier(&oidc.Config{ClientID: s.services.GoogleID}).Verify(ctx, raw)
	if e != nil || idToken.Nonce != nonce || idToken.Subject == "" {
		return redirect(failed)
	}
	var claims struct {
		Email    string `json:"email"`
		Verified bool   `json:"email_verified"`
	}
	if idToken.Claims(&claims) != nil || !claims.Verified {
		return redirect(failed)
	}
	email := strings.ToLower(claims.Email)
	if a, e := mail.ParseAddress(email); e != nil || a.Address != email || len(email) > 254 {
		return redirect(failed)
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if link != nil {
		if !bytes.Equal(link, sessionHash(r)) {
			return redirect(failed)
		}
		var id string
		e = tx.QueryRowContext(ctx, `UPDATE users SET google_subject=$1,verified_at=coalesce(verified_at,$2)
   WHERE email=$3 AND google_subject IS NULL AND id=(SELECT user_id FROM sessions WHERE token_hash=$4 AND expires_at>$2) RETURNING id`, idToken.Subject, s.now().Unix(), email, link).Scan(&id)
		if e != nil {
			return redirect("/account?link=failed")
		}
		if e = s.audit(tx, r, id, "Linked Google"); e != nil {
			return e
		}
		if e = tx.Commit(); e != nil {
			return e
		}
		return redirect("/account")
	}
	var id string
	var version int64
	var mfa bool
	e = tx.QueryRowContext(ctx, "SELECT id,credential_version,mfa_secret IS NOT NULL FROM users WHERE google_subject=$1 FOR UPDATE", idToken.Subject).Scan(&id, &version, &mfa)
	if errors.Is(e, sql.ErrNoRows) {
		id, e = randomHex(16)
		if e != nil {
			return e
		}
		res, e := tx.ExecContext(ctx, `INSERT INTO users(id,email,password_hash,created_at,verified_at,google_subject) VALUES($1,$2,$3,$4,$4,$5) ON CONFLICT DO NOTHING`, id, email, []byte("google only"), s.now().Unix(), idToken.Subject)
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return redirect("/signin?google=link" + suffix)
		}
	} else if e != nil {
		return e
	}
	if mfa {
		challenge := oauth2.GenerateVerifier()
		_, e = tx.ExecContext(ctx, `INSERT INTO account_tokens(digest,user_id,kind,expires) VALUES($1,$2,'google_mfa',$3)
   ON CONFLICT(user_id,kind) DO UPDATE SET digest=excluded.digest,expires=excluded.expires`, hashText(challenge), id, s.now().Unix()+180)
		if e != nil {
			return e
		}
		if e = tx.Commit(); e != nil {
			return e
		}
		s.flowCookie(w, "google_challenge", challenge, 180)
		return redirect("/signin?google=mfa" + suffix)
	}
	if e = s.issueSession(w, r, tx, id, version, "", "Google"); e != nil {
		return e
	}
	return redirect(destination)
}

func (s *Server) googleFactor(w http.ResponseWriter, r *http.Request) error {
	var b struct{ Code string }
	if e := readJSON(w, r, &b); e != nil {
		return e
	}
	cookie, e := r.Cookie("google_challenge")
	if e != nil {
		return badFactor
	}
	if e = s.limit(r, "google-mfa:"+cookie.Value, 5); e != nil {
		return e
	}
	tx, e := s.db.BeginTx(r.Context(), nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var u user
	var version int64
	e = tx.QueryRowContext(r.Context(), `SELECT id,email,credential_version FROM users JOIN account_tokens ON user_id=id WHERE kind='google_mfa' AND digest=$1 AND expires>$2 AND mfa_secret IS NOT NULL FOR UPDATE OF users`, hashText(cookie.Value), s.now().Unix()).Scan(&u.ID, &u.Email, &version)
	if e != nil {
		return badFactor
	}
	res, e := tx.ExecContext(r.Context(), "DELETE FROM account_tokens WHERE digest=$1", hashText(cookie.Value))
	if e != nil {
		return e
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return badFactor
	}
	if e = s.issueSession(w, r, tx, u.ID, version, b.Code, "Google"); e != nil {
		return e
	}
	s.flowCookie(w, "google_challenge", "", -1)
	writeJSON(w, 200, map[string]user{"user": u})
	return nil
}
