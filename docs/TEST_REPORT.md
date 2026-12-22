# Verification report

## Marketplace lab on December 22

The [submission build](https://github.com/ArhamKhalid22/checkpoint-marketplace/actions/runs/51046526036) passed 30 Go race tests, 4 frontend unit tests, 13 browser journeys and the deployment image check. This branch adds seven PostgreSQL-backed tests, a ranking unit test and six browser journeys. See the [lab guide](ADVANCED.md) for reproduction steps and limits. The [first complete lab run](https://github.com/ArhamKhalid22/checkpoint-marketplace/actions/runs/51050924696) passed 37 Go race tests, 5 frontend tests and 18 browser journeys. Newer axe-core rules identified visible-label mismatches in the chat and offer buttons and the signed-in Orders link. The lab changes their accessible names and browser assertions.

A later mobile run showed the wishlist loading before a slow save committed. The inbox shows a saving message while the write is pending. Both wishlist views refresh on completion, even if the original form has unmounted. A deterministic browser regression holds the POST until the next screen has read the earlier state, releases it and checks the updated screen without a manual refresh.

## Assignment release

Local verification on December 19, 2026 used PostgreSQL 18.7, the production Vite build, and desktop Chromium plus Playwright's Pixel 7 profile. Browser tests ran against the real Go API and a disposable PostgreSQL schema.

## December 22 assignment review

The previously published revision passed 29 Go race tests, 4 frontend unit tests and 12 browser journeys. The final review found a static feature strip alongside the three database-backed home blocks. Migration 011 now stores the strip independently. A Go test edits its title and order, and a browser test simulates an outage and recovers just that section. The revised 13 browser journeys, frontend unit suite, schema upgrade and feature test passed locally.

A separate local scan used axe-core 4.10.3 at 390 and 1366 pixels on Home, Store, Neon Divide, sign-in, Help and the empty cart. No automated WCAG 2.0 or 2.1 A/AA rule violations or horizontal overflow were reported in those views. Manual assistive-technology testing and real network measurements remain separate work.

A restore drill created an isolated PostgreSQL 18 cluster with fresh inventory and MFA keys. A demo buyer completed checkout. After a clean shutdown the cluster was copied, restored into a separate directory and restarted with the same keys. The original session retrieved the same receipt and key. No hosted database or production credentials were used.

## Evidence

| Check | Evidence |
| --- | --- |
| Concurrent final-key purchase | Two authorized buyers each had a valid quote. The race returned one HTTP 201 and one HTTP 409, with one key allocated. |
| Concurrent retry and reversed cart line order | One account submitted the same attempt twice while another account submitted the same offers in reverse order. There were two completed orders, four distinct keys, and one replay of the first receipt. |
| Same cart in two tabs | The two browser requests reached the API together with separate quotes. They returned HTTP 201 and 200 with one receipt and key. API coverage also checked that a new cart can buy again and another account cannot replay the first receipt. |
| Dropped response and reauthentication | The test committed the final available key, dropped the response, revoked the browser session, and signed back in. The original attempt returned the same receipt and key despite zero stock, and order history showed one order. |
| Region continuity and offer guidance | The UK catalog and the all-regions catalog both carried the €16.99 price to UK offers. The explicit switch preserved that total through checkout. Offer ranking uses the listed-fee total. Seller verification and performance are displayed as unavailable because the stored values are demo fixtures. |
| Lock isolation | A checkout completed for one offer while a separate database transaction held the lock for another offer. |
| Transaction rollback | A test trigger rejected the second receipt line. The database had zero claimed keys and zero orders after rollback. The same attempt succeeded once the trigger was removed. |
| Checkout validation | The API rejected stale base/fee splits, expired quotes, region mismatches, unavailable stock and the reuse of a completed quote for a new attempt. A committed replay still returned its receipt after the quote expired. |
| Account boundaries | The browser registered, signed out and signed back in. API tests verified cookie flags, rejection of guest or other-account receipt reads, and rollback of registration when session persistence failed. |
| Shared login throttling | PostgreSQL integration tests raced 24 requests against one account bucket and allowed exactly 12. Identifiers are stored as SHA-256 digests. Render IP selection ignores spoofable `X-Forwarded-For` and uses a valid `CF-Connecting-IP` value. |
| Honest offer evidence | Product API tests assert fictional rating and sales fields are not returned. Browser tests verify unavailable seller verification/provenance/performance and tax details are disclosed. |
| Key Passport | Migration and checkout tests verify seller/provenance/batch details remain unrecorded without evidence, platform/region are accurate, delivery is timestamped, and idempotent replay returns the same Passport. The browser test opens the Passport on a synthetic receipt. |
| Request validation | Invalid catalog filters, a non-object JSON body, duplicated offer IDs, unexpected price fields and a mismatched write origin were rejected. A closed database connection returned failed readiness. |
| Desktop browser | Global typo autocomplete, seller comparison, cart, decline, approve, return to order history, registration and sign-in passed. |
| Mobile browser | Catalog controls, sort, a compatible offer, region changes, removal of an incompatible item, and horizontal overflow checks passed. |
| Client data behavior | Four Vitest tests covered offer selection, URL encoding, currency, activation matching, structured API failures and empty success. |
| Dependency checks | npm audit and govulncheck reported zero vulnerabilities after the Vitest and Go crypto upgrades. |
| Packaging | Go cross-compiled for Linux amd64. The production web build and OpenAPI 3.1 contract validated. Docker runtime was unavailable locally. |
| Upgrade | A schema at migration 003 retained its active session, delivered key and original total through upgrade, repeated starts and optional inventory encryption. Incorrect keys fail closed. |
| Account | Real browser authenticator setup, a recovery-code login, logout across tabs and devices. Go tests include factor replay, device ownership, verification binding, reset and signed Google callback validation. |
| Payments | Both seller and platform models, mixed carts, rejected-key exclusion, pending holds, expiration, failure, mismatched totals, duplicate signed events, private delivery, partial refund retries and disputes. |
| Help and supply | Region-specific chat pricing, English and Lithuanian support, private ticket visibility, staff notes, seller approval, independent batch review and country checks. |

## Local release checks

The PostgreSQL suite passed 29 top-level Go tests under the race detector with no skipped cases. Four frontend unit tests and twelve desktop and mobile Playwright cases passed. Go vet, npm audit, govulncheck, the TypeScript and Vite production build, Linux cross-compilation and Redocly OpenAPI validation passed. Reproduce the checks using the [README](../README.md#verify).

Stripe, Google, Resend and OpenAI integrations used isolated HTTP fixtures and locally signed events or tokens. The browser suite ran with external credentials disabled. These runs do not establish provider approval, email deliverability, live payment success, customer activity, legal compliance or real seller identity. The [operator guide](SANDBOX.md) lists the separate staging checks.

## Browser test isolation

The first GitHub run exposed a fixture conflict. Recovery consumed the only low-list-price offer before the comparison test read it. The two paths now use separate PostgreSQL schemas and servers. All 12 browser journeys passed in sequential and two-worker runs without retries.

## Interview priorities

1. Compare Neon Divide’s lowest list price and lowest eligible total. Explain why the regional offer survives navigation.
2. Reproduce the last-key race and the dropped-response recovery case. Point out the different responsibilities of the buyer and offer locks.
3. Trace an unpaid redirect, a signed paid event and a repeated event through the same reservation.
4. Show how an unsupported country claim stays unknown and why demo statistics cannot drive seller trust.
