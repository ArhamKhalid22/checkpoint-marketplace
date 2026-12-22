# Marketplace lab

[Internship release](https://github.com/ArhamKhalid22/checkpoint-marketplace/tree/70a1d2f) · [Assignment demo](https://checkpoint-marketplace.onrender.com/) · [Advanced demo](https://checkpoint-marketplace-lab.onrender.com/) · [Operator guide](SANDBOX.md) · [API](API.md)

This branch adds experimental workflows to the assignment. It keeps the original simulator, identity controls, stock allocation and receipt recovery. No provider, privileged user, verified profile, seller outcome, order or observation history is provisioned for these workflows.

## Google OAuth and Stripe test mode

[Enable the providers](CONNECT_PROVIDERS.md) and [check the current configuration](https://checkpoint-marketplace-lab.onrender.com/setup). The lab selects a separate executable for configured providers. Only a verified Google buyer can complete a Stripe test checkout in that environment.

## Try the Google and Stripe simulations

The [walkthrough](PROVIDER_DEMO.md) covers an isolated Render service and a local test binary. Both use synthetic buyers, signed test events and disposable data. The regular application keeps its existing simulator unless provider settings are supplied. A successful Google callback now returns to an allowed application screen including checkout.

## Try it locally

1. Check out `codex/marketplace-lab`. Use an isolated Compose project with `docker compose -p checkpoint-lab up --build`. Stop any other process using port 8080 first. Use a disposable database for evaluation. This branch adds migrations 012–016. Reverting the application does not undo migrations.
2. Open [Iron Reverie](http://127.0.0.1:8080/game/iron-reverie). Open **Price history & alerts**. A fresh database begins with one observation. Search other regions to compare eligible prices. Expand the first-place explanation to inspect the ranking policy.
3. Sign in with an individual demo account. Set a target above the displayed total, save, and visit [Wishlist](http://127.0.0.1:8080/wishlist). Mark the resulting alert read. A second save with the same criteria should give no duplicate. Select the purchase request option to require reviewed stock. Fixture offers do not qualify.
4. Use a simulated receipt to open a dispute under [Support](http://127.0.0.1:8080/support). Try administrator escalation. Image storage requires a configured vault. Use synthetic, redacted images only.
5. The [creator directory](http://127.0.0.1:8080/creators) starts empty. Permission checks run on the server. Use the integration tests to exercise reviewed profiles and seller workflows in disposable schemas. The browser has no role override.

Follow the operator guide for verified accounts, recent second-factor authentication and individual staff roles. Use distinct random base64-encoded 32-byte values for `MFA_KEY` and `VAULT_KEY`. Preserve them with the relevant database backup. Never commit secrets.

## Buyer decisions

* Each product and activation market has a minimum available total in EUR cents, including the listed fee. Global offers compete in each compatible market. A one-minute worker records changes and stock gaps while the server is running. The response includes up to 90 **changes**, with no extrapolation across downtime. Country and gaming-account checks remain advisory. VAT and commercial tax collection remain unresolved.
* Private watches have optional targets between €0.01 and €1,000. Saving evaluates immediately. The worker emits one inbox alert on each transition into range, including restocks. An alert records a past observation and reserves no stock. The inbox shows up to 50 entries, unread first. Deleting a watch removes its alerts. Email delivery is disabled.
* A buyer can opt into a 30-day purchase request with a ceiling. Matching requires eligible unreserved inventory, a verified seller, a current approved merchant account checked within a day and an unexpired matching batch review. A new save renews a request. Sellers see counts only. Matching never commits a purchase. Inspect the selected offer and passport again before checkout.
* Ranking defaults to buyer total. The optional history sort requires at least two eligible offers and 20 independent outcomes per competing seller in the last 90 days. The comparison value is the total multiplied by `1 + (0.04 × failed + 0.04 × disputed + 0.02 × late_or_missing) / (sample + 20)`, rounded to cents. Ties use price then offer ID. Counts can overlap. The weights and sample threshold are experimental policy choices. The checkout total never changes. Only reconciled independent events belong in `seller_outcomes`. There is no public writer or automatic import from demo orders.

## Protection and storefronts

* The support timeline records status changes and the first escalation. Older requests start at their last known state. A buyer can flag an open order case for urgent review. No automatic financial decision follows. Staff still handle the queue. An eligible seller may reply to a buyer-initiated channel for their order on `/seller-cases`. Only that channel is shared with the seller.
* Up to three JPEG or PNG images per case are accepted with a configured vault. Each input must fit 1 MiB, 2,400 pixels per side and four megapixels. The server decodes, re-encodes to JPEG, bounds the result and stores encrypted bytes. Access is limited to the buyer and authorized staff. Image conversion loses metadata and may change pixels. These copies cannot serve as forensic originals. Sensitive details in visible pixels still require user redaction.
* At `/creators` a protected account submits a profile, a private evidence reference and 1–12 distinct catalog picks. A separate administrator reviews identity and rights at `/creators?review`. The private evidence stays out of the directory. Review uses a version check and forbids self-approval. Only approved profiles with verified email appear at `/creator/{handle}`. Review quality depends on the operator's real evidence.
* A signed-in buyer can explicitly opt in to attribution for one creator and revoke it. The first subsequent order containing an opted-in pick within seven days counts once. Timestamps have second precision, so orders in the opt-in second are excluded. Prior qualifying orders remain in aggregate counts. Suspension closes active windows. There are no tracking pixels, commissions or payouts.

## Seller and operations metrics

* `/merchant` requires a current approved seller account. It displays the seller's 30-day sales, open request counts and available inventory. Stock coverage equals the ceiling of 30 times available units divided by units sold. It is withheld below five sales. Estimated margin uses historical base sales less current declared unit cost times units. It excludes tax, returns and other expenses.
* Price automation starts disabled. The seller saves a cost, a floor covering it and a ceiling enclosing the current price. The proposal targets the lowest available competing total for the same product and activation label less the seller's fee. Changes are limited to 5% of base per 24 hours within bounds. A hold, stale merchant check, missing verification, disabled rule or missing stock blocks automatic edits. The worker serializes runs and records old and new prices. Recheck legal and competition implications before commercial use.
* `/insights` is for administrators and finance. Conversion links distinct signed-in quoted carts to receipts. Quote logging is best effort, retained for about 31 days and separate from allocation. The denominator excludes anonymous visitors. Delivery uses lines with delivery timestamps. Repeat buyers have at least two orders in the last 30 days. Retention measures buyers first seen 30–60 days ago who reordered within 30 days of first purchase.
* The dashboard reports sandbox refunds and disputes, per-seller fulfillment and totals. Estimated contribution uses listed fees less externally reconciled variable costs in `sale_costs`. Missing costs, refunds, disputes or an empty sample suppress the estimate. All dashboard activity is demonstration data.

## Verification and release limits

Run the README verification commands with an isolated PostgreSQL URL. Inspect the new tests in `internal/market/{signals,metrics,protection,creators}_test.go`, the ranking test in `web/tests/data.unit.test.ts` and the browser flows in `web/tests/watch.desktop.e2e.ts` and `web/tests/lab.mobile.e2e.ts`. Privileged fixtures live only inside test schemas.

The lab also aligns accessible names with visible cart, Orders and chat labels and shows the unread count in the wishlist link. The existing public release stays on main.

Before any commercial pilot, define evidence intake, review staffing, data deletion and retention, vendor integrations, rights and tax validation, and incident handling. Test recovery, concurrent workers and queue volume with representative data. Replace the polling and aggregate views if measured load requires it. This branch supplies no approval for live sales.
