package market

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"errors"
	"net"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const sessionName = "checkpoint_session"
const sessionLife = 72 * time.Hour
const demoPasswordMarker = "demo accounts have no password"

type user struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

func passwordHash(value string) ([]byte, error) {
	return bcrypt.GenerateFromPassword([]byte(value), bcrypt.DefaultCost)
}

func clientIP(r *http.Request) string {
	// Render routes public traffic through Cloudflare and overwrites this header.
	// X-Forwarded-For can contain caller-supplied values, so it is not trusted here.
	if address := net.ParseIP(strings.TrimSpace(r.Header.Get("CF-Connecting-IP"))); address != nil {
		return address.String()
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		if address := net.ParseIP(host); address != nil {
			return address.String()
		}
		return host
	}
	return r.RemoteAddr
}

func (s *Server) allowAuthAttempt(r *http.Request, key string, limit int) (bool, error) {
	now := s.now().Unix()
	digest := sha256.Sum256([]byte("checkpoint-auth:" + key))
	var attempts int
	err := s.db.QueryRowContext(r.Context(), `
		INSERT INTO auth_attempt_buckets(key_hash, window_start, attempts, expires_at)
		VALUES ($1, $2::BIGINT, 1, $2::BIGINT + 60)
		ON CONFLICT(key_hash) DO UPDATE SET
			window_start = CASE WHEN auth_attempt_buckets.window_start <= EXCLUDED.window_start - 60 THEN EXCLUDED.window_start ELSE auth_attempt_buckets.window_start END,
			attempts = CASE WHEN auth_attempt_buckets.window_start <= EXCLUDED.window_start - 60 THEN 1 ELSE auth_attempt_buckets.attempts + 1 END,
			expires_at = CASE WHEN auth_attempt_buckets.window_start <= EXCLUDED.window_start - 60 THEN EXCLUDED.expires_at ELSE auth_attempt_buckets.expires_at END
		WHERE auth_attempt_buckets.window_start <= EXCLUDED.window_start - 60 OR auth_attempt_buckets.attempts < $3::INTEGER
		RETURNING attempts
	`, digest[:], now, limit).Scan(&attempts)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// Expired buckets contain only one-way digests. Opportunistic cleanup keeps the
	// shared limiter bounded without a background goroutine or external cache.
	s.authCleanupMu.Lock()
	defer s.authCleanupMu.Unlock()
	if now-s.lastAuthCleanup >= 60 {
		if _, err := s.db.ExecContext(r.Context(), "DELETE FROM auth_attempt_buckets WHERE expires_at <= $1", now); err != nil {
			return false, err
		}
		s.lastAuthCleanup = now
	}
	return true, nil
}

func (s *Server) auth(mode string) endpoint {
	return func(w http.ResponseWriter, r *http.Request) error {
		body := struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}{}
		if err := readJSON(w, r, &body); err != nil {
			return err
		}
		ctx := r.Context()
		email := strings.ToLower(strings.TrimSpace(body.Email))
		throttled := problem(http.StatusTooManyRequests, "auth_limit", "Too many attempts. Try again in a minute.")
		allowed, err := s.allowAuthAttempt(r, "ip:"+clientIP(r), 60)
		if err != nil {
			return err
		}
		if !allowed {
			return throttled
		}
		switch mode {
		case "demo":
			if body.Email != "" || body.Password != "" {
				return invalid("Use an empty object to start a demo session.")
			}
			alias, err := randomHex(6)
			if err != nil {
				return err
			}
			email = "demo-" + alias + "@example.test"
		default:
			address, err := mail.ParseAddress(email)
			if err != nil || address.Address != email || len(email) > 254 {
				return invalid("Enter a valid email address.")
			}
			if len(body.Password) > 72 || len(body.Password) == 0 {
				return invalid("Enter a password of up to 72 bytes.")
			}
			allowed, err := s.allowAuthAttempt(r, "email:"+email, 12)
			if err != nil {
				return err
			}
			if !allowed {
				return throttled
			}
		}

		u := user{Email: email}
		var signupHash []byte
		if mode == "login" {
			var hash []byte
			err := s.db.QueryRowContext(ctx, "SELECT id,password_hash FROM users WHERE email=$1", email).Scan(&u.ID, &hash)
			if errors.Is(err, sql.ErrNoRows) {
				hash = s.dummyHash
			} else if err != nil {
				return err
			} else if bytes.Equal(hash, []byte(demoPasswordMarker)) {
				u.ID = ""
				hash = s.dummyHash
			}
			if bcrypt.CompareHashAndPassword(hash, []byte(body.Password)) != nil || u.ID == "" {
				return problem(http.StatusUnauthorized, "bad_credentials", "Email or password is incorrect.")
			}
		} else {
			signupHash = []byte(demoPasswordMarker)
			if mode == "register" {
				if len([]rune(body.Password)) < 10 {
					return invalid("Use at least 10 characters for your password.")
				}
				generated, err := passwordHash(body.Password)
				if err != nil {
					return err
				}
				signupHash = generated
			}
			id, err := randomHex(16)
			if err != nil {
				return err
			}
			u.ID = id
		}
		token, err := randomHex(32)
		if err != nil {
			return err
		}
		digest := sha256.Sum256([]byte(token))
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if signupHash != nil {
			result, err := tx.ExecContext(ctx, "INSERT INTO users VALUES ($1,$2,$3,$4) ON CONFLICT(email) DO NOTHING", u.ID, email, signupHash, s.now().Unix())
			if err != nil {
				return err
			}
			count, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if count != 1 {
				return problem(http.StatusConflict, "email_in_use", "An account with that email already exists.")
			}
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at<=$1", s.now().Unix()); err != nil {
			return err
		}
		if prior, err := r.Cookie(sessionName); err == nil {
			priorDigest := sha256.Sum256([]byte(prior.Value))
			if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash=$1", priorDigest[:]); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO sessions VALUES ($1,$2,$3)", digest[:], u.ID, s.now().Add(sessionLife).Unix()); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		s.setSession(w, token, int(sessionLife.Seconds()))
		writeJSON(w, http.StatusOK, map[string]user{"user": u})
		return nil
	}
}

func (s *Server) setSession(w http.ResponseWriter, value string, seconds int) {
	http.SetCookie(w, &http.Cookie{Name: sessionName, Value: value, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: s.secureCookies, MaxAge: seconds})
}

func (s *Server) currentUser(r *http.Request) (*user, error) {
	cookie, err := r.Cookie(sessionName)
	if err != nil || len(cookie.Value) != 64 {
		return nil, nil
	}
	digest := sha256.Sum256([]byte(cookie.Value))
	var u user
	err = s.db.QueryRowContext(r.Context(), `
		SELECT u.id,u.email FROM users u JOIN sessions s ON s.user_id=u.id
		WHERE s.token_hash=$1 AND s.expires_at>$2
	`, digest[:], s.now().Unix()).Scan(&u.ID, &u.Email)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Server) requireUser(r *http.Request) (*user, error) {
	u, err := s.currentUser(r)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, problem(http.StatusUnauthorized, "sign_in_required", "Sign in to continue.")
	}
	return u, nil
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) error {
	u, err := s.currentUser(r)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]*user{"user": u})
	return nil
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) error {
	var body struct{}
	if err := readJSON(w, r, &body); err != nil {
		return err
	}
	if cookie, err := r.Cookie(sessionName); err == nil {
		digest := sha256.Sum256([]byte(cookie.Value))
		if _, err := s.db.ExecContext(r.Context(), "DELETE FROM sessions WHERE token_hash=$1", digest[:]); err != nil {
			return err
		}
	}
	s.setSession(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
	return nil
}
