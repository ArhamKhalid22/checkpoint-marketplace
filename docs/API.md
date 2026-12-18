# REST API guide

[OpenAPI 3.1 contract](openapi.yaml)

The browser and API share an origin. Send JSON objects on POST requests. Authenticated requests carry the `checkpoint_session` cookie. All amounts are integer EUR cents. Region values are `EU`, `NA` and `UK`. A `GLOBAL` offer works with all three.

| Route | Request or result |
| --- | --- |
| `GET /healthz` | Ready when PostgreSQL responds. |
| `GET /api/home/hero` | Active campaign, including text, artwork path, action and product slug. |
| `GET /api/home/trending`, `GET /api/home/deals` | Independent collections. Optional `region`. |
| `GET /api/products` | Supports `q`, `platform`, `region`, `max`, `sort` and `deals=1`. Priced cards include the activation region of that offer. |
| `GET /api/products/{slug}` | Product and all offers, including stock and fee breakdowns. |
| `POST /api/support/assistant` | `{ "message": "...", "language": "en" }` (2–500 characters, language `en` or `lt`). Sends only the question and current public demo catalog, offer totals, activation-region labels, stock snapshot, and approved FAQ context to the configured OpenAI Responses API. Returns `{ "answer": "..." }`. Requires server-side `OPENAI_API_KEY` and `OPENAI_MODEL`; otherwise returns `503 assistant_unconfigured`. Rate-limited per client IP. No conversation or account/order data is persisted or provided to the model. |
| `POST /api/cart` | `{ "offerIds": ["neon-divide-cache"], "region": "EU" }`. Recomputes totals with live availability. |
| `GET /api/auth/me` | Current user or null. |
| `POST /api/auth/register`, `POST /api/auth/login` | Accept an email and password and issue a session. |
| `POST /api/auth/demo`, `POST /api/auth/logout` | Accept an empty object. Create an independent demo session or revoke the current session. |
| `POST /api/checkout/quote` | Accepts a cart request from a signed-in buyer and an optional `cartId` UUID shared by tabs for the same cart revision. Returns a signed quote token, expiry and verified cart. |
| `POST /api/checkout/commit` | Accepts `{ "token": "...", "payment": "approve" }` or `"decline"` and requires an `Idempotency-Key` header. |
| `GET /api/orders`, `GET /api/orders/{id}` | Private receipts with a Key Passport snapshot for each delivered key. Returns 404 for an order that the current account does not own. |

Each passport reports seller verification and provenance review states, product platform and activation region, a verified batch reference when one exists, and the delivery timestamp. Missing seller/provenance/batch details remain unrecorded. Supplier names and batch references are returned only after provenance is verified. Current demo rows have no seller verification or provenance records.

A successful first commit returns `201`. The same account can replay that receipt with the original key and body, or by approving an independently signed quote for the same cart revision. Both return `200` and `Idempotent-Replay: true`. Keep the original key after a connection interruption or sign-in. A confirmed decline permits another attempt. Adding or removing an offer starts a new cart revision.

| Error code | Buyer-facing behavior |
| --- | --- |
| `sign_in_required` (401) | Authenticate before opening protected pages. |
| `payment_declined` (402) | Payment simulation declined. The cart is available for another attempt. |
| `quote_owner_mismatch` (403) | Sign back in with the account that started the checkout. |
| `cart_changed` (409) | An offer became unavailable or its price changed. Review the cart and request a fresh quote. |
| `quote_expired` (409) | Request a fresh quote. |
| `quote_used` (409) | Open order history for the completed payment. |
| `idempotency_conflict` (409) | This identifier belongs to a different attempt. Use the original payload to recover it. |
| `auth_limit` (429) | Try signing in again after the rate window. |
| `internal` (500) | Recover a payment using the same body and key if its outcome was uncertain. |

Other validation errors use the same `{ "code": "...", "message": "..." }` shape. The readiness route returns a plain unavailable message with HTTP 503 when the database cannot respond.
