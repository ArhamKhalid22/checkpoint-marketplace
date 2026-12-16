# Development decision log

These entries describe the actual development sequence. The first entry records the prototype in retrospect. Later entries capture choices for the review iteration as they are made.

| Stage | Decision and reasoning | Cost or trade-off |
| --- | --- | --- |
| Prototype, December 16, 2026 | Focused the design on the buyer's most consequential decision: comparing compatible offers by total cost. Used fictional games and original illustrations. | A nine-game catalog keeps review fast. It provides limited evidence about real catalog search and production seller ratings. |
| Prototype | Used a React/TypeScript frontend and Go standard-library REST API, served from the same origin. | A CDN and a separate API deployment could scale UI delivery independently. A single deployable is easy to run and avoids cross-origin cookie configuration. |
| Prototype | Prototyped with SQLite. A single database writer made atomic fulfillment easy to demonstrate and the initial demo portable. | The free container filesystem can reset. Global writer serialization also blocks unrelated purchases. |
| Review iteration | Adopted PostgreSQL and pgx, with row-level locking and versioned migrations. Kept the standard Go router and established CSS. | Local and CI runs now need a database. Gin and Tailwind would mainly add a framework migration to established routing and styling for this assignment. |
| Review iteration | Locked a buyer account before idempotency lookup, and locked overlapping offers in a stable order before checking prices and stock. | Requests for the same account or overlapping offer wait. Unrelated buyers and offers can proceed. A different design could use payment-attempt rows and more granular reservations once concurrency warrants it. |
| Review iteration | Used PostgreSQL trigrams for search candidates and kept deterministic Go scoring for relevance. | Two search stages need fixtures. A small fallback preserves a good typo experience for this small catalog. A larger inventory needs a hard candidate budget and search evaluation data. |
| Review iteration | Planned two browser journeys plus integration tests that reproduce failure and concurrency. The API contract is OpenAPI. | The main coverage is behavior across real boundaries. It does not establish production scale or replace browser and accessibility audits. |
| Review iteration | Chose Docker Compose for local setup and Render for free web compute, with an explicit external PostgreSQL URL. | Free web compute can cold-start. Database availability, backup and retention depend on the selected database plan. |
| Verification | Brought the prototype's local demo accounts and one receipt into the new PostgreSQL preview, keeping its issued key. Fresh installs still get only catalog seed data. | The prototype SQLite file remains available locally. There were no registered accounts in that database. |
| Verification | The dependency review found advisories in the Vitest tree and unused Go dependency components. Updated Vitest and the Go crypto dependency, then reran verification. | The updated Go dependency requires the newer Go toolchain pin used by local builds and CI. |
