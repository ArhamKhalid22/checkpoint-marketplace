# Verification report

Local verification on December 19, 2026 used PostgreSQL 18.7, the production Vite build, and desktop Chromium plus Playwright's Pixel 7 profile. Browser tests ran against the real Go API and a disposable PostgreSQL schema.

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
| Packaging | The Go Linux executable cross-compiled. The production web build and the OpenAPI contract validated locally. A public deployment and a Docker-image runtime smoke test still need their respective environments. |

The earlier fully provisioned Go suite covered 17 tests, including 15 against PostgreSQL. The current source suite contains 19 tests. Playwright previously covered seven desktop and mobile journeys. The four Vitest tests cover client data behavior. The three original checkout concurrency tests also passed five consecutive runs in the previous verification. Commands and prerequisites are in the [README](../README.md).

## Current working-tree verification

The December 19, 2026 help-center and assistant change compiled with Go 1.26.12. `go vet ./...` passed. `go test ./...` passed, although PostgreSQL-dependent integration cases skipped because `CHECKPOINT_TEST_DATABASE_URL` and a local PostgreSQL/Docker runtime were unavailable. TypeScript compilation, the Vite production build, and all four Vitest tests passed. `git diff --check` passed. Playwright was not run for this change. The assistant provider was not configured, so no external model call was made.

## Findings and follow-up

| Priority | Finding | Status |
| --- | --- | --- |
| Submission blocker | The brief requires reviewer-accessible GitHub and public app URLs. | Awaiting authenticated GitHub and hosting access. Keep the final submission pending until both URLs are verified. |
| High, fixed | Browser test tooling had advisories in the older Vitest dependency tree. | Upgraded Vitest and reran dependency audit and verification. |
| High, fixed | A registration could persist its account before session creation completed. | Both writes now share a transaction. The database fault test reproduced a session write failure and verified that it leaves zero accounts. |
| Medium, fixed | A JSON null body could pass the empty-object endpoint decoder. | Mutation endpoints now require a JSON object; invalid-shape tests cover the change. |
| Medium, release limit | Render Free PostgreSQL expires. | The deployment guide explains the 30-day window and a separate PostgreSQL option for longer review. |
| Medium, in progress | Email verification, recovery, and broader abuse controls are absent. Authentication throttling now uses PostgreSQL buckets keyed by one-way digests, with concurrency tests. | The change is in local commits and has not yet been pushed or deployed. |
| Medium, pending configuration | FAQ and AI assistant UI plus a server-side OpenAI Responses API route are present. | Configure and test the provider key and model in staging, review AI data-processing/privacy disclosures, and build admin publishing plus human support escalation before commercial support use. |
| Medium, deferred | Synthetic keys are stored in the database, and the payment path is an inline simulation. | A real marketplace would require protected key storage, asynchronous provider integration and reconciliation. |
| Low, deferred | Nine games do not establish search quality or latency at scale. Accessibility review covered key controls on desktop and a mobile viewport. | Add representative search judgments, production telemetry and an accessibility audit before expanding the scope. |

The defensive SQL review checked that request values are bound separately from query text. Tests used local fixtures and verified accepted and rejected behavior. The build measured about 99 kB of gzip-compressed entry JavaScript and 7 kB of gzip-compressed CSS. These are bundle sizes. Network latency and production load were outside this verification.

## Assignment scorecard

Scores reflect this local review, not Eneba's grading.

| Requirement | Score | Evidence or gap |
| --- | ---: | --- |
| Store | 9/10 | Complete small catalog, platform/region/price filtering, five sort orders and shareable URLs. Pagination is outside the demo scope. |
| Homepage | 9/10 | Three independently loaded backend blocks. Campaign metadata, collections, and products are database-backed. |
| Global search | 9/10 | Keyboard autocomplete, global results, normalized partial and typo matching, PostgreSQL trigrams and fixtures. |
| Product page | 8/10 | Stock, listed-fee total, price breakdown, region compatibility, and explicit unavailable seller evidence. Seller performance metrics are intentionally not presented as real. |
| Checkout | 10/10 | Simulated approve and decline, signed quotes, atomic fulfillment, recovery, ownership checks and repeatable concurrency tests. |
| Authentication | 8/10 | Account creation, login, logout, session cookies, protected checkout and orders. Account recovery is outside the demo scope. |
| Eneba-inspired styling | 8/10 | Original art and branding, responsive marketplace patterns, visible focus and real mobile interaction tests. A full accessibility audit was not performed. |
| Frontend and backend stack | 9/10 | React/TypeScript, Go REST and OpenAPI. |
| Database and engineering depth | 9/10 | PostgreSQL, versioned migrations, indexed search candidates, persistence and constrained key ownership. |
| GitHub link | 0/10 until published | Verified source exists locally. |
| Public deployment URL | 0/10 until deployed | Config and local runtime verified. Authentication is pending. |
| Agent conversation | 9/10 | Verbatim exported user prompts and assistant responses through the export cutoff. A short-lived authentication code is redacted. |

## Interview priorities

1. **High impact, under five minutes.** Rehearse the €15.99 versus €17.33 decision, and explain one fee and region check in the code.
2. **High impact, ten minutes.** Run the last-key race and explain why the same-account lock and offer lock protect different invariants.
3. **High impact, ten minutes.** Walk through the rollback fixture and trace a payment retry from React's stored attempt to the original receipt.
4. **Required before submission.** Publish, verify the live buyer journey, and attach the actual conversation. The local score does not replace these deliverables.
