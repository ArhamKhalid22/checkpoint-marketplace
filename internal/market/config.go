package market

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
)

type Services struct {
	HostedLab                                                                            bool
	Revision                                                                             string
	Merchant                                                                             string
	Origin, VaultKey, MFAKey, GoogleID, GoogleSecret, ResendKey, MailFrom                string
	StripeKey, WebhookSecret, SupportEmail, LegalName, CompanyNumber, Address, VATNumber string
	TrustCloudflare                                                                      bool
	AILimit                                                                              int
}

// Include scoped sandbox keys. Publishable and live keys must never be used by the server.
func isStripeTestSecret(value string) bool {
	return len(value) > len("rk_test_") && (strings.HasPrefix(value, "rk_test_") || strings.HasPrefix(value, "sk_test_")) && !strings.ContainsAny(value, " \t\n\r")
}

func (c Services) validate(secure bool) error {
	if c.MFAKey != "" && c.MFAKey == c.VaultKey {
		return errors.New("use separate keys for inventory and MFA")
	}
	if c.Origin != "" {
		u, err := url.Parse(c.Origin)
		if err != nil || u.Host == "" || u.User != nil || u.Scheme+"://"+u.Host != c.Origin ||
			!(u.Scheme == "https" && secure || !secure && u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")) {
			return errors.New("PUBLIC_ORIGIN must be the HTTPS origin with APP_HTTPS=true, or loopback HTTP for local testing")
		}
	}
	if (c.GoogleID == "") != (c.GoogleSecret == "") || (c.ResendKey == "") != (c.MailFrom == "") || (c.StripeKey == "") != (c.WebhookSecret == "") {
		return errors.New("incomplete Google, Resend or Stripe configuration")
	}
	if (c.StripeKey != "" || c.GoogleID != "" || c.ResendKey != "") && c.Origin == "" {
		return errors.New("configured providers require PUBLIC_ORIGIN")
	}
	if c.StripeKey != "" && c.Merchant != "platform" && c.Merchant != "seller" {
		return errors.New("set SANDBOX_MERCHANT to platform or seller")
	}
	if c.StripeKey != "" && (!isStripeTestSecret(c.StripeKey) || !strings.HasPrefix(c.WebhookSecret, "whsec_") || c.VaultKey == "") {
		return errors.New("only Stripe sandbox keys with webhook signing and an inventory vault are accepted")
	}
	for _, v := range []string{c.MailFrom, c.SupportEmail} {
		if v != "" {
			if _, e := mail.ParseAddress(v); e != nil {
				return errors.New("invalid sender or support email")
			}
		}
	}
	return nil
}

func (s *Server) capabilities(w http.ResponseWriter, r *http.Request) error {
	c := s.services
	googleMode, stripeMode := "off", "off"
	if c.GoogleID != "" {
		googleMode = "oauth"
	}
	if c.StripeKey != "" {
		stripeMode = "test"
	}
	writeJSON(w, 200, map[string]any{"hostedLab": c.HostedLab, "googleMode": googleMode, "stripeMode": stripeMode, "email": c.ResendKey != "", "google": c.GoogleID != "", "mfa": s.mfaVault != nil, "stripe": c.StripeKey != "", "ai": s.openAIAPIKey != "" && s.openAIModel != "", "country": "LT", "merchant": c.Merchant, "supportEmail": c.SupportEmail, "legalName": c.LegalName, "registration": c.CompanyNumber, "address": c.Address, "vat": c.VATNumber})
	return nil
}

func (s *Server) ip(r *http.Request) string {
	if s.services.TrustCloudflare {
		return clientIP(r)
	}
	direct := r.Clone(r.Context())
	direct.Header.Del("CF-Connecting-IP")
	return clientIP(direct)
}

func (s *Server) limit(r *http.Request, key string, n int) error {
	ok, e := s.allowAuthAttempt(r, key, n)
	if e != nil {
		return e
	}
	if !ok {
		return problem(429, "rate_limited", "Too many requests. Try again in a minute.")
	}
	return nil
}

func (s *Server) unseal(blob []byte, scope string) (string, error) {
	if s.vault == nil {
		return "", errors.New("vault unavailable")
	}
	plain, err := s.vault.Open(nil, nil, blob, []byte(scope))
	return string(plain), err
}

// A marker detects missing or changed keys before handling any login or delivery.
// Keep the two scopes independent so enabling MFA never rewrites existing inventory.
func openVault(ctx context.Context, tx *sql.Tx, name, encoded string) (cipher.AEAD, []byte, error) {
	table := "vault_config"
	if name == "MFA_KEY" {
		table = "mfa_vault_config"
	}
	var check []byte
	e := tx.QueryRowContext(ctx, "SELECT check_value FROM "+table).Scan(&check)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return nil, nil, e
	}
	if encoded == "" {
		if check != nil {
			return nil, nil, fmt.Errorf("%s is required for this database", name)
		}
		return nil, nil, nil
	}
	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(key) != 32 {
		return nil, nil, fmt.Errorf("%s must be 32 random bytes, base64 encoded", name)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, err
	}
	vault, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, nil, err
	}
	if check == nil {
		_, err = tx.ExecContext(ctx, "INSERT INTO "+table+" VALUES(true,$1)", vault.Seal(nil, nil, []byte("checkpoint"), []byte(name)))
		if err != nil {
			return nil, nil, err
		}
	} else if v, e := vault.Open(nil, nil, check, []byte(name)); e != nil || string(v) != "checkpoint" {
		return nil, nil, fmt.Errorf("incorrect %s", name)
	}
	return vault, key, nil
}

func (s *Server) protectInventory(ctx context.Context) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = lockStartup(ctx, tx, ":vault"); e != nil {
		return e
	}
	s.mfaVault, _, e = openVault(ctx, tx, "MFA_KEY", s.services.MFAKey)
	if e != nil {
		return e
	}
	var key []byte
	s.vault, key, e = openVault(ctx, tx, "VAULT_KEY", s.services.VaultKey)
	if e != nil {
		return e
	}
	if s.vault == nil {
		return tx.Commit()
	}
	for {
		rows, e := tx.QueryContext(ctx, "SELECT id,offer_id,code FROM inventory_keys WHERE sealed_code IS NULL ORDER BY id LIMIT 256 FOR UPDATE")
		if e != nil {
			return e
		}
		type entry struct {
			id          int64
			offer, code string
		}
		var batch []entry
		for rows.Next() {
			var a entry
			if e = rows.Scan(&a.id, &a.offer, &a.code); e != nil {
				rows.Close()
				return e
			}
			batch = append(batch, a)
		}
		rows.Close()
		if e = rows.Err(); e != nil {
			return e
		}
		if len(batch) == 0 {
			break
		}
		for _, a := range batch {
			mac := hmac.New(sha256.New, key)
			mac.Write([]byte("inventory:" + a.code))
			enc := s.vault.Seal(nil, nil, []byte(a.code), []byte(fmt.Sprintf("inventory:%s:%d", a.offer, a.id)))
			if _, e = tx.ExecContext(ctx, "UPDATE inventory_keys SET sealed_code=$2,code=$3 WHERE id=$1", a.id, enc, hex.EncodeToString(mac.Sum(nil))); e != nil {
				return e
			}
		}
	}
	return tx.Commit()
}
