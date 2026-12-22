# Operating the Checkpoint demo

For the advanced Render service use [the four provider settings](CONNECT_PROVIDERS.md). The normal standalone service below supports a persistent database and additional operator roles.

The default path uses local FAQ and catalog search, a payment simulator and synthetic keys. Keep real customer, payment and supplier information out of this deployment. A green test run verifies application logic against PostgreSQL and provider fixtures. It does not establish a working external provider account.

## Review without signing up for a provider

For a browser demonstration of the Google and Stripe workflows, see the [isolated provider simulation](PROVIDER_DEMO.md). The default app below runs the normal checkout simulator.

1. Use the [local setup](../README.md#run-locally). Run `openssl rand -base64 32` separately for `MFA_KEY` and `VAULT_KEY` for a **disposable** database. Store values in a private local environment. Compose forwards these two optional settings. For native development, export variables in the Go process environment.
2. Open `/help`, switch languages, then ask the chat about “Neon Divide”, a pending payment or a refund. Product answers use the selected activation region. The product page offers a separate country, gaming account country and platform check. Missing rules produce an unknown answer.
3. Register with a test address, open Orders → Account security, add the setup key to a test authenticator and verify the code. Save the eight recovery codes privately. Test session revocation from another tab. The guest demo account has no password and cannot enroll.
4. Use the simulated decline and approve paths, open the Key Passport, then start a ticket from a receipt. Support cases persist. The public demo has no promised support response or real refund service.
5. For full integration tests run the [verification commands](../README.md#verify). Playwright starts two Go processes on loopback ports 18188 and 18189 with separate schemas, fresh keys and disabled provider calls. This isolates the last-key recovery test from price comparison. Use a test database and leave both URL overrides unset. For external test installations, point `CHECKPOINT_E2E_BASE_URL` and `CHECKPOINT_RECOVERY_BASE_URL` at distinct disposable stores. Tests consume finite synthetic inventory.

## Storage and deployment

The Blueprint uses the root Dockerfile on `main`. After a deployment, compare `git rev-parse origin/main` with the `X-Checkpoint-Revision` header from `curl -fsSI https://checkpoint-marketplace.onrender.com/healthz`. The app takes this value from [Render's commit metadata](https://render.com/docs/environment-variables#render_git_commit). Health alone only confirms database connectivity. Verify the served revision and the simulator flag at `/api/config` before testing checkout. A missing header means the revision is unconfirmed.

- The Render Blueprint asks for a one-time generated `MFA_KEY`. The existing `QUOTE_SECRET` signs checkout quotes. The two secrets serve different purposes. See [Render secret generation](https://render.com/docs/blueprint-spec#generating-random-secrets).
- `VAULT_KEY` is a separate, optional inventory migration. Back up the database and rehearse a restore with the matching keys before enabling it on an existing store. Stop old binaries before the change. Startup replaces inventory codes with keyed fingerprints and authenticated ciphertext in one transaction. Historical keys remain available to their owners. Backups made before this step can contain plaintext.
- Vault keys must be distinct, stable, base64-encoded random 32-byte values. Missing or incorrect keys after initialization stop startup. Restore the original matching key from your secrets manager. No automatic rotation or recovery bypass exists. Avoid rolling back to a binary that cannot interpret the newer MFA or inventory schema.
- The API exposes feature flags and public contact fields at `/api/config`. Set only confirmed public details from [the example environment](../.env.example). `APP_HTTPS=true` enables secure cookies and HSTS. Use `PUBLIC_ORIGIN` with scheme and host, no trailing slash. Loopback HTTP is supported for local testing. Leave `TRUST_CLOUDFLARE` off unless all traffic passes a trusted edge which overwrites the client IP header.
- Secrets belong in server configuration. Never use Vite variables or browser storage for provider credentials. Host development and Render read process variables. Compose runs the simulator by default.

## Account providers

For [Google OpenID Connect](https://developers.google.com/identity/openid-connect/openid-connect) configure `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET` together. Register the exact return URL `<PUBLIC_ORIGIN>/api/auth/google/callback`. Check cancellation, wrong account, new account, explicit linking and second-factor prompts with dedicated test users. A matching email alone cannot merge two accounts. To link, sign in with the password first. A Google-only account needs the email reset flow to set a password before authenticator enrollment.

For [Resend](https://resend.com/docs/api-reference/emails/send-email) set `RESEND_API_KEY` and `MAIL_FROM` using a verified test sender. Test email confirmation in the same signed-in browser, expiry, link replay, delivery failure and password reset with MFA enabled. Links use URL fragments and single-use hashed tokens. Verification lasts 24 hours and password recovery lasts 30 minutes. Reset invalidates sessions and outstanding tokens while preserving MFA. Recovery dispatch uses a bounded in-process worker pool. A restart can interrupt delivery. Commercial rollout needs durable delivery, retry and bounce handling.

## Two payment models

Choose the customer contract first. The merchant on checkout, receipts, the card statement and customer support information must be consistent. A Stripe setting alone cannot decide the contracting party or VAT liability. See [Stripe merchant of record](https://docs.stripe.com/connect/merchant-of-record) and [Article 9a for electronically supplied services](https://eur-lex.europa.eu/legal-content/EN/TXT/HTML/?uri=CELEX%3A02011R0282-20250414).

| Test setting | Customer experience and processing | Remaining commercial work |
| --- | --- | --- |
| `SANDBOX_MERCHANT=seller` | A [direct charge](https://docs.stripe.com/connect/direct-charges) goes to one approved connected seller. The test receipt uses that applicant's name. A mixed cart must be separated by the buyer. Listed fees become the application fee in this test model. | Agree seller obligations and refund, dispute, application-fee and negative-balance rules. Implement guided cart splitting. |
| `SANDBOX_MERCHANT=platform` | One platform charge can include multiple sellers. The receipt uses the configured business name or Checkpoint demo label. Per-seller base and fee allocations are recorded. | If Checkpoint contracts with the buyer, arrange customer recourse, supplier settlement, tax and accounting. [Separate transfers](https://docs.stripe.com/connect/separate-charges-and-transfers) and payouts are absent. |

Keep both Stripe variables blank to retain the simulator. No merchant setting has been selected for the public demo. To run provider tests in isolated staging, supply `STRIPE_TEST_KEY` with an `rk_test_` or `sk_test_` prefix and permissions for the workflows being tested, `STRIPE_WEBHOOK_SECRET` with a `whsec_` prefix, the merchant setting, `PUBLIC_ORIGIN` and `VAULT_KEY`. Use a verified test buyer via email or Google. Use separate environments or drain pending events before switching modes. Connect and platform event destinations can have different signing secrets.

1. Configure `POST /api/stripe/webhook` for platform events in platform mode or connected-account events in seller mode. Subscribe to `checkout.session.completed`, `checkout.session.async_payment_succeeded`, `checkout.session.expired`, `checkout.session.async_payment_failed`, `charge.refunded` and `charge.dispute.created`, `charge.dispute.updated`, `charge.dispute.closed`. See [Stripe webhook verification](https://docs.stripe.com/webhooks).
2. In seller mode sign in with verified email and MFA. Apply at `/sell` using test evidence. Continue through hosted Express onboarding, refresh the status, then have an independent administrator link the application to a catalog seller at `/sell?review`. The capability check must be less than 24 hours old. Test onboarding never certifies a real trader.
3. Check signed-quote totals and the Stripe-hosted [test checkout](https://docs.stripe.com/testing). The simulator commit endpoint is disabled in this configuration. Returning to `/payments` is informational. Only a signed, matching paid event can trigger delivery. Canceled browser sessions stay reserved until a terminal event. Retry missing events through Stripe and reconcile holds before changing inventory.
4. Test partial refunds from `/payments?finance`. An accepted request remains pending until a signed cumulative refund event arrives. Check the original request in Stripe after ambiguous responses. Investigate stale holds, expired reviews, rejected refunds and disputed payments manually. Never force a paid state, reissue a delivered key or release a pending reservation based on a browser redirect.
5. This staging implementation makes bounded provider calls under database locks and lacks a durable reconciliation worker. Test load, provider outages, event ordering, delayed payment, account revocation and ledger reconciliation before expanding beyond the sandbox. The application rejects live payment keys and live events.

## Operator roles and evidence

No account can assign its own role through the API. In an isolated test database, an authorized database operator can grant a role to an independently identified, verified test account with MFA. Use a bound user ID and a least-privilege role in the following parameterized query. Record the change outside the application and sign in again.

```sql
UPDATE users SET role = $1
WHERE id = $2 AND verified_at IS NOT NULL AND mfa_secret IS NOT NULL
RETURNING id, role;
```

| Role | Workspace |
| --- | --- |
| `support` | `/support?staff` for tickets, internal notes, assignment, priority and status |
| `moderator` | `/sell?batches` for inventory evidence review |
| `finance` | `/payments?finance` for sandbox refunds |
| `admin` or `super_admin` | The above and `/sell?review` for independent application decisions |

Use only private reference IDs for independently stored evidence. No upload or arbitrary URL fetch takes place. Batch approval requires the exact recorded offer and batch, private evidence reference, review expiry and separate territory lists for the buyer and gaming account. Previously delivered snapshots remain immutable. The review queue intentionally starts empty on unbatched fixtures. A hold prevents changing the affected batch. A verified review that expires before fulfillment requires reconciliation. No real supplier evidence has been entered. See [the evidence policy](TRUST_EVIDENCE_POLICY.md).

## Optional AI matching

The chat defaults to local search. Set both `OPENAI_API_KEY` and `OPENAI_MODEL` on the server for optional [structured output](https://platform.openai.com/docs/guides/structured-outputs). The external path sends the current question and public record titles with `store: false`. The model selects a permitted ID. The server renders the actual answer from the catalog or bilingual FAQ. It has no tools for reading personal records or performing transactions. There is no transcript database. Pattern filters miss some secrets, so avoid sending personal information. Review provider retention and disclosures, use a test project with limits and verify opt-in, timeouts and unknown answers before inviting customers. `AI_LIMIT` sets the shared local and external per-IP minute allowance from 1 through 60.
