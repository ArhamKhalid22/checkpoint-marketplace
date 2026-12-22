# Checkpoint architecture

Checkpoint presents a fictional digital game-key marketplace for the Eneba Intern Assignment 2027. The main review journey goes from a misspelled game name to a correct seller, confirmed total, fulfilled key, and private order history.

## Requirements and delivery order

| Priority | Requirement | Acceptance evidence |
| --- | --- | --- |
| 1 | Browse all games, filter by platform, activation region and price, and sort results. | Catalog API and browser tests cover filters and sort. The URL carries the current view. |
| 1 | Render independently sourced homepage blocks. | Hero, marketplace features, trending and deals each have a separate API request and loading/error state. Titles and products are database-backed. |
| 1 | Search from every page, including partial names and typos. | Global search and keyboard suggestions use the catalog API. Search fixtures include accents, token order and adjacent transpositions. |
| 1 | Compare competing sellers for a game. | Offers show total including the listed fee, activation eligibility, stock, and an explicit note when seller evidence is unavailable. The least expensive eligible total is first. |
| 1 | Register and sign in, buy a key with simulated payment, and revisit orders. | The browser journey uses the real API. Go tests cover ownership checks, a final-key race, retries, stale pricing and rollback. |
| 1 | Open the source, public demo and real agent transcript. | Repository and deployment URLs must be verified before sending the submission. The transcript is a separate attachment. |
| 2 | Explain and recover from failures. | Documented API errors, focused regression tests, local startup instructions and an interview guide. |
| 2 | Keep review setup short. | One app image, Compose for local PostgreSQL, a one-click individual demo account and a health route. |

The initial prototype delivered the store, buyer journey and SQLite checkout. This iteration changes the persistence and verification layers while preserving the buyer-facing behavior. Delivery order is architecture review, database and API work, integration, verification, then publishing and interview preparation.

## Runtime and source layout

```mermaid
flowchart LR
    Buyer["Browser: React and TypeScript"] -->|"same-origin JSON"| API["Go net/http"]
    API -->|"pgx via database/sql"| DB[("PostgreSQL and pg_trgm")]
    API -->|"serves built assets"| Buyer
```

- `web/` contains the React UI, its styles and frontend verification.
- `cmd/checkpoint/` owns process startup and configuration.
- `internal/market/` owns HTTP, catalogs, accounts and commerce. The embedded migrations live beside the database code.
- `docs/` contains the API contract, decisions, test report and interview guide.

No real payments, seller portal, or distributed services are required for the review flow. The UI uses original game art, a dark purple base, lime for the primary action, and visible breakdowns on desktop and mobile. Prices, stock and game content come from the API.

## Data ownership

| Entity | Relationships and invariants |
| --- | --- |
| Products | One row per game, edition and platform in the demo. Search mapping is stored as a normalized title. |
| Sellers and offers | Each offer belongs to a game and seller. It has a region, base price and fixed per-key fee. |
| Inventory keys | An offer owns several independent keys. Key codes are unique. A claimed key references its order. |
| Users and sessions | An account owns sessions. Session tokens are random, hashed at rest and expire. |
| Orders and items | Orders belong to one user. Each line references a unique key and snapshots the offer title, seller, price, fee, Key Passport review state, product platform/region, and delivery time. An ordered position makes a replay consistent with the first receipt. Supplier name and batch reference are exposed only for verified provenance. |
| Campaign and collections | Campaign copy and section metadata live in the database. Queries select live available prices for trending and deals. |

## Checkout contract and locks

Cart preview reads the server's current price, stock and compatibility. Checkout requires a session and a signed five-minute quote. The quote binds the buyer, region, nonce, offer IDs, base prices, fees and optional cart revision. It does not reserve inventory.

A commit locks the buyer row first to serialize idempotency checks for the same account. It then locks offer rows in a stable ID order to serialize overlapping carts without blocking purchases from unrelated offers. Under PostgreSQL's Read Committed isolation, the reads after a lock wait see inventory committed by the prior buyer. The checkout writes the order, claims each key, and writes each line in one transaction. A conditional key update and uniqueness constraints give the database a second line of defense. A decline, unavailable key or failed receipt write leaves no partial order.

The browser shares a cart revision across tabs and creates a fresh revision when the offer IDs change. The buyer lock and unique buyer/cart index limit each revision to one order. A second approval from a different tab returns the original receipt, including the original Passport snapshot. The idempotency key separately identifies one payment request and replays its exact response even after quote expiry. An interrupted attempt stays in the initiating tab through sign-in and only resumes for its original account.

An offer card from a region-specific search carries that region into the offer page. From the all-regions catalog, the card carries the selected cheapest offer's region. Buyers explicitly switch their basket before adding an offer for a different region. Recommendations use compatible in-stock offers and sort by listed-fee total. Seller ratings and sales in the old seed data were fictional fixtures, so they are not returned by the offer API or used as trust evidence. Tax calculation and buyer account-country rules are not configured.

## Search and account boundaries

Title normalization lowercases, strips accents and normalizes separators. PostgreSQL uses substring and trigram candidates. Go handles deterministic exact, prefix, substring and bounded token edit-distance scoring, then adds a limited fallback for searches where the candidate stage missed a close spelling. Tests pin visible results so future search changes are deliberate.

The server checks incoming JSON, validates origin when supplied, hashes passwords with bcrypt and uses HTTP-only, SameSite cookies with the Secure flag on HTTPS. Protected handlers derive the user from the session; the order SQL includes that user ID. All database inputs are bound parameters. Simulation and demo accounts are separate from real payment processing.

## Security, operations and optional providers

- Migrations 004–005 introduce shared throttling and Key Passport snapshots. Migration 006 adds account security, single-use token digests, audit events and independent vault checks. Version 007 records Stripe test sessions, holds, allocations and webhook IDs. Version 008 adds ticket threads and supplier reviews. Version 009 shares eligible inventory across discovery and fulfillment. Version 010 records the merchant label and refund attempts.
- The simulator remains the default. Hosted sandbox checkout reserves an eligible key per line, then a verified paid webhook uses the same atomic fulfillment routine. Order history omits codes and an owner-scoped detail request retrieves each key. The optional inventory vault authenticates the offer and key ID. The MFA vault uses separate key material.
- Staff access combines server-side role checks, verified email and a second-factor session. A ticket's internal notes are filtered in SQL. Batch evidence references stay private. Country matching reports coverage, exclusion, unavailable stock or uncertainty.
- The assistant chooses among public bilingual articles and regional catalog records. It can match locally or use an optional structured model response. Only approved local data is rendered.
- The [sandbox guide](SANDBOX.md) describes the two seller models, secrets, provider limitations and authorization boundaries.

## Verification and release

- A Go test suite hits the HTTP endpoints against disposable schemas in a PostgreSQL test database.
- Vitest covers client behavior that does not require the database. Playwright drives production-built pages against Go and PostgreSQL on desktop and mobile.
- A single public web service serves the app. A separate PostgreSQL database retains accounts and orders when free web compute sleeps. The deployment workflow verifies health and a complete simulated purchase on the public URL once hosting access is available.

The scope, trade-offs and operational limits appear in the [decision log](DECISION_LOG.md), [API guide](API.md), and [test report](TEST_REPORT.md).
