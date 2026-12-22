# Google sign-up and Stripe Checkout demonstration

[Connect real Google sign-up and Stripe test checkout](CONNECT_PROVIDERS.md) · [See the current mode](https://checkpoint-marketplace-lab.onrender.com/setup)

With all four provider settings empty, the separate lab runs two simulations with a fictional buyer and a disposable inventory. It exercises the real app's sign-in, reservation, payment validation, order and delivery routines. No Google account, Stripe session, payment card or real key is involved. The original internship deployment stays on `main`.

[Watch the 34-second walkthrough](https://raw.githubusercontent.com/ArhamKhalid22/checkpoint-marketplace/codex/marketplace-lab/docs/Google-Stripe-Demo.mp4) · 1.3 MB · no audio

The recording follows one synthetic buyer from the Neon Divide offer list to registration. At checkout the buyer leaves the reservation pending, returns to it from payment history, simulates approval and opens the receipt and Key Passport. The displayed key belongs to a disposable database.

## Separate Render web service

[Start at Google sign-up](https://checkpoint-marketplace-lab.onrender.com/register) or [compare Neon Divide offers](https://checkpoint-marketplace-lab.onrender.com/game/neon-divide). Continue to checkout, use the test buyer, and pick a simulated outcome. [Payment history](https://checkpoint-marketplace-lab.onrender.com/payments) reopens a pending checkout. To try the support workflow, select the issue link on your receipt. The request form waits for the account and order list so a slow response cannot silently drop the order reference. Refund, activation and dispute topics require a related order.

Use `codex/marketplace-lab`, Dockerfile path `./Dockerfile.demo`, repository root, health path `/healthz` and a single free instance. For this simulation leave credentials and database settings empty. With credentials the container starts a separate executable. The steps and synthetic identities below apply only to simulation mode. The standalone `showcase` build reads its own `RENDER_EXTERNAL_URL`, `PORT` and `RENDER_GIT_COMMIT`. Leave the internship Blueprint and its database unchanged.

The container creates a private PostgreSQL cluster on a Unix socket without a TCP listener. The application connects as a non-superuser. A new process starts with new keys and demo data. Accounts, tickets, reservations and orders disappear on sleep, restart or redeploy. In simulation mode an expiry job releases abandoned reservations after 15 minutes on its next one-minute pass. Free services share the workspace's [free hours](https://render.com/docs/free).

Use test data only. Anyone sharing a browser session can reopen the same synthetic identity after sign-out. Use a private window for a different buyer and close it when finished. Public registration by password, account recovery, seller applications, direct checkout completion and external payment events are disabled in this service.

After the service is healthy, set `CHECKPOINT_SHOWCASE_URL` to its HTTPS origin without a trailing slash and run `npm --prefix web run test:e2e -- --config=playwright.showcase.config.ts`. This explicitly targets the lab, verifies the provider demo flags, creates synthetic buyers and consumes one fictional key. The regular browser suite uses isolated local test databases.

## Run locally with no provider credentials

Start a dedicated test database, build the storefront and launch the fixture from the repository root. The following example assumes the local Compose database and an available port 5432. Use a disposable database only.

```sh
docker compose -p checkpoint-lab up --wait db
npm --prefix web ci
npm --prefix web run build
export CHECKPOINT_TEST_DATABASE_URL='postgresql://checkpoint:checkpoint@127.0.0.1:5432/checkpoint?sslmode=disable'
CHECKPOINT_PREVIEW_WEB="$PWD/web/dist" CHECKPOINT_PREVIEW_PORT=18192 \
  go test -tags showcase -count=1 -timeout=0 -v -run '^TestProviderPreview$' ./internal/market
```

1. Open [Neon Divide](http://localhost:18192/game/neon-divide), add an eligible offer and continue to checkout. Alternatively, start at [Google sign-up](http://localhost:18192/register).
2. Choose **Create an account** and **Sign up with Google · Demo**. Continue as the synthetic test buyer. A first visit creates a customer. Signing out and returning from the same browser reopens that identity. Cancel to leave the account unopened.
3. Choose **Continue to Stripe demo**. Compare the total, then simulate a failure or expire the reservation. Verify there is no order and retry. Leave the next checkout pending. [Payments](http://localhost:18192/payments) lets you resume it.
4. Simulate approval to exercise the signed webhook and open the receipt. The cart clears only when the matching paid order is confirmed. Reloading the payment returns to the same receipt. Open the Key Passport to see the recorded delivery.
5. Stop the local test with Ctrl+C. Each new run uses a fresh schema and fresh keys. The browser may retain its local cart. Use another browser profile for an independent buyer.

## Isolation and verification

* Only the configured host and same-origin POST requests are accepted. The health path also accepts platform probes. Both provider screens label themselves as simulations. Neither page takes passwords, emails or payment details.
* Google authorization reuses the app's single-use browser state, code exchange, PKCE, nonce, token validation and account creation. A test transport signs an identity token for a synthetic address with an ephemeral key. The checkout return screen comes from a server allowlist. The user cannot supply a redirect host.
* The Stripe simulation reads the checkout request's line items, creates an isolated reservation and submits a signed test event through the application's webhook handler. The amount and owner are checked against the database. A pending browser return never issues a key. Test-only platform mode exercises one model without selecting a legal merchant.
* The browser suite tests cancellation, repeat login, sign-up from checkout, failure, expiry, an unauthorized payment read, a pending return, resuming, single receipt delivery and no off-site browser requests. Run `npm --prefix web run test:e2e -- --project=providers` after building, with the test database URL set. Port 18195 is reserved for automation. No external URL override may be set.
* The ordinary Go application excludes `showcase.go` and `provider_preview_test.go`. The preview has no real identity, merchant verification, payment, chargeback, tax or settlement authority. Never publish the test binary or expose it through a tunnel.

## Hosted provider testing

The [operator guide](SANDBOX.md) covers separate staging settings for [Google OpenID Connect](https://developers.google.com/identity/openid-connect/openid-connect) and [Stripe testing](https://docs.stripe.com/testing). The regular application requires the matching Google client, registered callback, Stripe test key, webhook secret and protected inventory storage. Use a separate database. Exercise [webhook verification](https://docs.stripe.com/webhooks/signature) and [Checkout fulfillment](https://docs.stripe.com/checkout/fulfillment) with real provider test events before making any external integration claim. An offline exercise cannot establish provider connectivity.
