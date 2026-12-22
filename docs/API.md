# REST API guide

[OpenAPI 3.1 contract](openapi.yaml)

## Lab extensions

These routes exist on `codex/marketplace-lab`. See the [workflow guide](ADVANCED.md) for roles, formulas, limits and examples. Dates below are Unix seconds. Successful mutations return 204.

| Route | Request or result |
| --- | --- |
| `GET /api/prices/{slug}?region=EU` | Current minimum, reviewed minimum and up to 90 change points. Null means no eligible supply. |
| `GET /api/performance/{slug}` | Public outcomes by offer ID for sellers reaching the 90-day threshold. |
| `GET /api/watch` and `GET /api/watch/unread` | Own saved games and alerts, or unread count. |
| `POST /api/watch` | Save or remove a slug and region, or acknowledge one alert. A request requires a target. |
| `GET /api/merchant/desk` and `POST /api/merchant/desk` | Seller inventory and sales. Submit offer ID, expected base, cost, bounds and opt-in. |
| `GET /api/insights` | Restricted 30-day marketplace metrics. |
| `GET /api/cases/{ticket}` and `GET /api/case-images/{id}` | Own timeline and private JPEG download. Authorized support can specify `scope=staff`. |
| `POST /api/cases/{ticket}` | Upload base64 image, request escalation, contact a seller or send an authorized reply. |
| `GET /api/merchant/cases` | Seller-specific conversations. Excludes buyer evidence and private support notes. |
| `GET /api/creators` | Public approved profiles. Optional `handle` filter. |
| `GET /api/studio` and `POST /api/studio` | Private profile and aggregate attribution counts. Submit picks with evidence. Administrators can use `scope=review` with a handle, decision and version. |
| `GET /api/attribution` and `POST /api/attribution` | Current opted-in attribution, enable with `credit` and handle or revoke with `stop`. |

## Base contract

The browser and API share an origin. Send JSON objects on POST requests. Authenticated requests carry the `checkpoint_session` cookie. All amounts are integer EUR cents. Region values are `EU`, `NA` and `UK`. A `GLOBAL` offer works with all three.

| Route | Request or result |
| --- | --- |
| `GET /healthz` | Ready when PostgreSQL responds. The optional `X-Checkpoint-Revision` response header identifies the deployed Git commit on Render. |
| `GET /api/home/features` | Ordered icon IDs, titles and descriptions from PostgreSQL. |
| `GET /api/home/hero` | Active campaign, including text, artwork path, action and product slug. |
| `GET /api/home/trending`, `GET /api/home/deals` | Independent collections. Optional `region`. |
| `GET /api/products` | Supports `q`, `platform`, `region`, `max`, `sort` and `deals=1`. Priced cards include the activation region of that offer. |
| `GET /api/products/{slug}` | Product and all offers, including stock and fee breakdowns. |
| `GET /api/config` and `GET /api/help?language=lt` | Public settings include `googleMode` (oauth, simulation or off), `stripeMode` (test, simulation or off), `hostedLab` and contact fields. The help route serves approved articles in `en` or `lt`. |
| `POST /api/support/assistant` | `{ "message": "Neon Divide", "language": "en", "region": "EU", "local": true }` returns `answer` and `source`. Send 2–500 characters. Omitting `local` requests the optional AI matcher and returns 503 when disabled. |
| `POST /api/compatibility` | Supply `offer`, `country`, `account` and `platform`. The two countries are independent ISO codes. Result includes `status` and `message`. |
| `POST /api/cart` | `{ "offerIds": ["neon-divide-cache"], "region": "EU" }`. Recomputes totals with live availability. |
| `GET /api/auth/me` | Current user or null. |
| `POST /api/auth/register`, `POST /api/auth/login` | Accept email and password. Login takes `code` for accounts with a second factor. |
| `POST /api/auth/demo`, `POST /api/auth/logout` | Accept an empty object. Create an independent demo session or revoke the current session. |
| `POST /api/checkout/quote` | Accepts a cart request from a signed-in buyer and an optional `cartId` UUID shared by tabs for the same cart revision. Returns a signed quote token, expiry and verified cart. |
| `POST /api/checkout/commit` | Accepts `{ "token": "...", "payment": "approve" }` or `"decline"` and requires an `Idempotency-Key` header. |
| `GET /api/orders`, `GET /api/orders/{id}` | History returns empty key strings. The owner-only detail returns the synthetic codes. Each receipt includes a Key Passport snapshot for each delivered key. Returns 404 for an order that the current account does not own. |

Each passport reports seller verification and provenance review states, product platform and activation region, a verified batch reference when one exists, and the delivery timestamp. Missing seller/provenance/batch details remain unrecorded. Supplier names and batch references are returned only after provenance is verified. Current demo rows have no seller verification or provenance records.

With Stripe disabled, a successful first commit returns `201`. The same account can replay that receipt with the original key and body, or by approving an independently signed quote for the same cart revision. Both return `200` and `Idempotent-Replay: true`. Keep the original key after a connection interruption or sign-in. A confirmed decline permits another attempt. Adding or removing an offer starts a new cart revision.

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

## Account and operations endpoints

All protected routes check the session on the server. Staff actions also require a verified account, an enrolled authenticator, a second-factor session and permission for that operation. See the [operator guide](SANDBOX.md) for role assignments, merchant modes and environment variables.

| Route | Request or result |
| --- | --- |
| `GET /api/account` | Sessions, role, enrollment and verification flags, recent security events |
| `POST /api/account/{action}` | `verify` and `logout-all` accept an empty object, `revoke` needs a device ID, `enroll` needs the password, `enable` and `disable` require password and code |
| `POST /api/auth/forgot` and `POST /api/auth/redeem` | Request with email, redeem with kind and token. Reset also requires a replacement password. Verification requires a matching session. |
| `POST /api/auth/google` | Start Google login or registration with an optional allowlisted `next`. Explicit linking requires `link` and a password. |
| `GET /api/auth/google/callback` | Consume the browser-bound flow. A verified identity returns to the saved screen or the second-factor challenge. |
| `POST /api/auth/second-factor` | Finish Google sign-in using the challenge cookie and `code` |
| `GET` or `POST /api/tickets` | Own tickets by default. Start with category, message and optional order. Activation, refund and dispute requests need an owned order. Reply with ID and message. `scope=staff` enables the staff queue and private notes. |
| `GET /api/sellers` and `POST /api/sellers/{action}` | Applicant or `scope=review` list. Actions are apply, onboard, refresh and review. Connect status and administrative approval are separate. |
| `GET /api/batches` and `POST /api/batches/review` | Restricted batch counts and manual evidence review. Approval needs buyer and account lists plus expiry in Unix seconds. |
| `POST /api/stripe/checkout` | A signed quote token with a cart revision yields a private hosted URL. Requires a verified account. Replays return the original checkout or payment history. |
| `POST /api/stripe/webhook` | Stripe-signed raw JSON. Duplicate events are acknowledged. A paid, matching sandbox session triggers fulfillment. |
| `GET /api/payments` and `POST /api/stripe/refund` | Buyer status or `scope=finance` queue. A privileged refund request takes payment ID, EUR cents and an `Idempotency-Key` UUID. HTTP 202 indicates acceptance only. |
