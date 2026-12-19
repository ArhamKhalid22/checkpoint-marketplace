package market

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"golang.org/x/crypto/bcrypt"
)

func hashText(value string) []byte { h := sha256.Sum256([]byte(value)); return h[:] }
func sessionHash(r *http.Request) []byte {
	if v, e := r.Cookie(sessionName); e == nil {
		return hashText(v.Value)
	}
	return nil
}
func device(r *http.Request) string {
	ua := r.UserAgent()
	browser, os := "Browser", "unknown device"
	for _, item := range []string{"Firefox", "Edg", "Chrome", "Safari"} {
		if strings.Contains(ua, item+"/") {
			browser = item
			break
		}
	}
	for _, item := range []string{"Android", "iPhone", "iPad", "Macintosh", "Windows", "Linux"} {
		if strings.Contains(ua, item) {
			os = item
			break
		}
	}
	return browser + " · " + os
}

func (s *Server) audit(tx *sql.Tx, r *http.Request, id, action string) error {
	_, e := tx.ExecContext(r.Context(), "INSERT INTO security_events(user_id,action,device,created) VALUES($1,$2,$3,$4)", id, action, device(r), s.now().Unix())
	return e
}

var badFactor = problem(401, "factor_required", "Enter a fresh authenticator code or an unused recovery code.")

func (s *Server) factor(ctx context.Context, tx *sql.Tx, id, code string, secret []byte, previous int64, recovery bool) error {
	if len(secret) == 0 {
		return nil
	}
	code = strings.TrimSpace(code)
	if recovery && len(code) == 20 {
		result, e := tx.ExecContext(ctx, "DELETE FROM backup_codes WHERE user_id=$1 AND digest=$2", id, hashText(code))
		if e != nil {
			return e
		}
		if n, _ := result.RowsAffected(); n == 1 {
			return nil
		}
		return badFactor
	}
	if s.mfaVault == nil {
		return errors.New("account vault unavailable")
	}
	clear, e := s.mfaVault.Open(nil, nil, secret, []byte("mfa:"+id))
	if e != nil {
		return e
	}
	step := s.now().Unix() / 30
	for _, i := range []int64{step, step - 1, step + 1} {
		if i <= previous {
			continue
		}
		valid, e := totp.ValidateCustom(code, string(clear), time.Unix(i*30, 0), totp.ValidateOpts{Period: 30, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1})
		if e == nil && valid {
			_, e = tx.ExecContext(ctx, "UPDATE users SET mfa_step=$2 WHERE id=$1", id, i)
			return e
		}
	}
	return badFactor
}
func (s *Server) issueSession(w http.ResponseWriter, r *http.Request, tx *sql.Tx, id string, version int64, code, method string) error {
	ctx := r.Context()
	var secret []byte
	var step, current int64
	if e := tx.QueryRowContext(ctx, "SELECT mfa_secret,mfa_step,credential_version FROM users WHERE id=$1 FOR UPDATE", id).Scan(&secret, &step, &current); e != nil {
		return e
	}
	if current != version {
		return problem(401, "expired_login", "Please sign in again.")
	}
	if e := s.factor(ctx, tx, id, code, secret, step, true); e != nil {
		return e
	}
	token, e := randomHex(32)
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at<=$1 OR token_hash=$2", s.now().Unix(), sessionHash(r)); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO sessions(token_hash,user_id,expires_at,device,started,second_factor)
 VALUES($1,$2,$3,$4,$5,$6)`, hashText(token), id, s.now().Add(sessionLife).Unix(), device(r), s.now().Unix(), len(secret) > 0); e != nil {
		return e
	}
	if e = s.audit(tx, r, id, "Sign-in · "+method); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	s.setSession(w, token, int(sessionLife.Seconds()))
	return nil
}

func (s *Server) account(w http.ResponseWriter, r *http.Request) error {
	u, e := s.requireUser(r)
	if e != nil {
		return e
	}
	ctx := r.Context()
	var verified, mfa, google, demo, second bool
	var role string
	e = s.db.QueryRowContext(ctx, `SELECT verified_at IS NOT NULL,mfa_secret IS NOT NULL,google_subject IS NOT NULL,password_hash=$2,role,second_factor FROM users JOIN sessions ON users.id=user_id WHERE id=$1 AND token_hash=$3`, u.ID, []byte(demoPasswordMarker), sessionHash(r)).Scan(&verified, &mfa, &google, &demo, &role, &second)
	if e != nil {
		return e
	}
	rows, e := s.db.QueryContext(ctx, `SELECT device_id::text,device,started,token_hash=$2 FROM sessions WHERE user_id=$1 AND expires_at>$3 ORDER BY started DESC`, u.ID, sessionHash(r), s.now().Unix())
	if e != nil {
		return e
	}
	defer rows.Close()
	sessions := []map[string]any{}
	events := []map[string]any{}
	for rows.Next() {
		var id, label string
		var t int64
		var current bool
		if e = rows.Scan(&id, &label, &t, &current); e != nil {
			return e
		}
		sessions = append(sessions, map[string]any{"id": id, "device": label, "time": t, "current": current})
	}
	if e = rows.Err(); e != nil {
		return e
	}
	rows, e = s.db.QueryContext(ctx, "SELECT action,device,created FROM security_events WHERE user_id=$1 ORDER BY id DESC LIMIT 20", u.ID)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var action, label string
		var t int64
		if e = rows.Scan(&action, &label, &t); e != nil {
			return e
		}
		events = append(events, map[string]any{"action": action, "device": label, "time": t})
	}
	if e = rows.Err(); e != nil {
		return e
	}
	writeJSON(w, 200, map[string]any{"user": u, "verified": verified, "mfa": mfa, "google": google, "demo": demo, "role": role, "secondFactor": second, "sessions": sessions, "events": events})
	return nil
}

func (s *Server) changeAccount(w http.ResponseWriter, r *http.Request) error {
	u, e := s.requireUser(r)
	if e != nil {
		return e
	}
	var b struct{ Device, Code, Password string }
	if e = readJSON(w, r, &b); e != nil {
		return e
	}
	if e = s.limit(r, "security:"+u.ID, 12); e != nil {
		return e
	}
	ctx := r.Context()
	action := r.PathValue("action")
	if action == "verify" {
		if e = s.limit(r, "verify:"+u.ID, 2); e != nil {
			return e
		}
		if e = s.mailToken(r.Context(), *u, "verify"); e != nil {
			return e
		}
		w.WriteHeader(204)
		return nil
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var hash, secret []byte
	var step int64
	var role string
	var verified bool
	if e = tx.QueryRowContext(ctx, `SELECT password_hash,mfa_secret,mfa_step,role,verified_at IS NOT NULL FROM users JOIN sessions ON user_id=id WHERE id=$1 AND token_hash=$2 FOR UPDATE OF users`, u.ID, sessionHash(r)).Scan(&hash, &secret, &step, &role, &verified); e != nil {
		return e
	}
	response := map[string]any{}
	switch action {
	case "revoke":
		res, e := tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id=$1 AND device_id::text=$2 AND token_hash<>$3", u.ID, b.Device, sessionHash(r))
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return missing("Session not found.")
		}
	case "logout-all":
		if _, e = tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id=$1", u.ID); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "DELETE FROM account_tokens WHERE user_id=$1 AND kind IN ('google_mfa','enroll')", u.ID); e != nil {
			return e
		}
	case "enroll", "enable", "disable":
		if action != "disable" && s.services.ResendKey != "" && !verified {
			return problem(403, "verify_email", "Verify your email before setting up an authenticator.")
		}
		if s.mfaVault == nil {
			return problem(503, "vault_required", "The account vault is not configured.")
		}
		if bcrypt.CompareHashAndPassword(hash, []byte(b.Password)) != nil {
			return problem(403, "credentials", "Enter your current password.")
		}
		if action == "disable" {
			if role != "customer" || secret == nil {
				return problem(403, "mfa_required", "This account cannot disable two-step verification.")
			}
			if e = s.factor(ctx, tx, u.ID, b.Code, secret, step, true); e != nil {
				return e
			}
			if _, e = tx.ExecContext(ctx, "UPDATE users SET mfa_secret=NULL,mfa_step=-1 WHERE id=$1", u.ID); e != nil {
				return e
			}
			if _, e = tx.ExecContext(ctx, "DELETE FROM backup_codes WHERE user_id=$1", u.ID); e != nil {
				return e
			}
		} else if secret != nil {
			return invalid("Two-step verification is already enabled.")
		} else if action == "enroll" {
			k, e := totp.Generate(totp.GenerateOpts{Issuer: "Checkpoint", AccountName: u.Email})
			if e != nil {
				return e
			}
			sealed := s.mfaVault.Seal(nil, nil, []byte(k.Secret()), []byte("mfa:"+u.ID))
			_, e = tx.ExecContext(ctx, `INSERT INTO account_tokens(digest,user_id,kind,expires,data) VALUES($1,$2,'enroll',$3,$4)
   ON CONFLICT(user_id,kind) DO UPDATE SET digest=excluded.digest,expires=excluded.expires,data=excluded.data`, hashText("enroll:"+string(sessionHash(r))), u.ID, s.now().Unix()+600, sealed)
			if e != nil {
				return e
			}
			response["secret"] = k.Secret()
		} else {
			e = tx.QueryRowContext(ctx, "DELETE FROM account_tokens WHERE user_id=$1 AND kind='enroll' AND digest=$2 AND expires>$3 RETURNING data", u.ID, hashText("enroll:"+string(sessionHash(r))), s.now().Unix()).Scan(&secret)
			if errors.Is(e, sql.ErrNoRows) {
				return invalid("Start setup again.")
			}
			if e != nil {
				return e
			}
			if e = s.factor(ctx, tx, u.ID, b.Code, secret, -1, false); e != nil {
				return e
			}
			if _, e = tx.ExecContext(ctx, "UPDATE users SET mfa_secret=$2 WHERE id=$1", u.ID, secret); e != nil {
				return e
			}
			codes := []string{}
			for range 8 {
				code, e := randomHex(10)
				if e != nil {
					return e
				}
				if _, e = tx.ExecContext(ctx, "INSERT INTO backup_codes VALUES($1,$2)", u.ID, hashText(code)); e != nil {
					return e
				}
				codes = append(codes, code)
			}
			response["codes"] = codes
		}
		if action != "enroll" {
			if _, e = tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id=$1 AND token_hash<>$2", u.ID, sessionHash(r)); e != nil {
				return e
			}
			if _, e = tx.ExecContext(ctx, "UPDATE sessions SET second_factor=$2 WHERE token_hash=$1", sessionHash(r), action == "enable"); e != nil {
				return e
			}
			if _, e = tx.ExecContext(ctx, "UPDATE users SET credential_version=credential_version+1 WHERE id=$1", u.ID); e != nil {
				return e
			}
			if _, e = tx.ExecContext(ctx, "DELETE FROM account_tokens WHERE user_id=$1", u.ID); e != nil {
				return e
			}
		}
	default:
		return missing("Unknown account action.")
	}
	if e = s.audit(tx, r, u.ID, "Security · "+action); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	if action == "logout-all" {
		s.setSession(w, "", -1)
	}
	writeJSON(w, 200, response)
	return nil
}
