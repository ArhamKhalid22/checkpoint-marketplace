# Differentiation audit

This audit is based on the code currently in the repository. The public deployment is still the Eneba assignment demonstration. It is not a real multi-vendor business system. No new feature should present missing evidence as verified or report demo orders as successful customer transactions.

| Requested feature | Repository evidence | Status and safe next step |
| --- | --- | --- |
| All-inclusive pricing | Prices are integer cents and the API calculates base price plus listed seller fee. Discovery, product, cart, and checkout now identify listed-fee totals. No tax rules are configured. | Partial. The current UI discloses listed fees and says tax is not configured. Do not claim tax-inclusive pricing until the owner supplies business location, seller model, and reviewed tax rules. Initial buyer-market scope is EU/EEA and UK. See [trust evidence and launch-source policy](TRUST_EVIDENCE_POLICY.md). |
| Key Passport | Orders now carry a per-key snapshot of seller/provenance status, platform, activation region, batch reference, and delivery time. Supplier and batch values are exposed only for verified provenance. | Partial. Storage and buyer display exist, but seller verification/provenance intake, evidence review tools, and batch data are not yet available. Missing fields are shown as “Not recorded.” |
| Compatibility engine | Catalog filter and checkout validate platform and EU/NA/UK/GLOBAL activation regions. Buyer country, account region, and preferred platform are not represented. | Partial. Current compatibility is activation-region only. Country and account constraints need authoritative product/SKU rules reviewed against platform guidance. The EU/EEA and UK buyer scope does not imply country-level compatibility. |
| Intelligent ranking | Offers are currently ranked by total including the listed fee. The old seeded seller rating/sales are no longer returned or used. There is no dispute or fulfillment dataset. | Price-first ranking is implemented. Trust ranking is deferred until audited completed-transaction data exists. Expose sample size and date range with any future signal. |
| Price history and wishlist | No price event history, saved product table, or notification settings exist. | Absent. Capture price observations with explicit source/time and add per-user saved items after verified accounts are available. |
| Catalog-connected AI assistant | A server-side OpenAI Responses API endpoint can pass the current public catalog and approved demo FAQ. API key and model are optional environment settings. No order/account/key data is provided. | Partial. The assistant UI and bounded backend route are implemented. It remains unavailable until provider credentials are added and tested. No human escalation, feedback, or conversation persistence is implemented. |
| Searchable FAQ | Searchable help center with factual English and Lithuanian demo guidance, categorized accordions, and explicit unavailable-policy notices. | Partial. Buyer-facing help pages exist at `/help` and `/faq`. There is no admin editor, publishing workflow, or independently reviewed commercial policy content. |
| Buyer protection | Orders and private order history exist. There are no dispute cases, evidence storage, seller messages, or escalation records. | Partial order foundation only. Add a state machine and access controls before evidence upload or dispute promises. |
| Merchant analytics and repricing | There is no seller dashboard, seller-owned order ledger, unit cost, payout data, or repricing policy. | Absent. Profit and stock forecasts require real costs and transaction history. Automatic repricing should require explicit seller controls and bounds. |
| Purchase requests | No demand request, matching, or notification workflow exists. | Absent. Add consent, expiration, and anti-spam rules with real merchant inventory. |
| Creator storefronts and affiliates | No creator or developer profile, referral attribution, or commission ledger exists. | Absent. Requires attribution rules, disclosure, fraud controls, and payment accounting. |
| Production analytics | No analytics event pipeline or contribution-profit ledger exists. | Absent. Define event semantics and privacy/retention rules before collecting buyer behavior. |
| Premium visual identity | Original Checkpoint branding and art exist. Desktop/mobile browser journeys are tested. | Present for the demonstration. Run accessibility and performance reviews as production scope grows. |

## Existing systems that work in the demonstration

- PostgreSQL-backed email/password accounts, session cookies, catalog, offers, stock, simulated checkout, idempotent fulfillment, and private order history.
- Server-side price calculation and atomic inventory claims protect the simulated checkout flow.
- Checkout success means the simulator approved a purchase. It is not a successful external payment.
- Seller rows and inventory are shared fixture data. There is no seller self-service, payment provider, payout, or business verification system.

## Implementation order

1. **Done in the first increment.** Make listed-fee totals and missing tax/evidence labels consistent across discovery and checkout. Remove invented seller ratings/sales from the offer API and ranking.
2. Add the factual, nullable fields and access model for a per-key Passport, then collect seller-supplied records with review history.
3. Extend compatibility only after country/account constraints have a verified rules source.
4. Build real payment and seller accounting before seller analytics, disputes, affiliate payouts, or contribution-profit dashboards.
5. Add AI assistance only after its tools can query authoritative, permission-scoped catalog and order data.

## First increment delivered locally

- Catalog cards, search suggestions, product offers, cart, and checkout now identify that totals include listed fees. The UI clearly states that tax calculation is not configured.
- The API no longer returns the fictional seller rating/sales columns. Offer ranking uses available inventory, activation compatibility, listed-fee total, and a stable tie break.
- The product page states that seller verification, supplier provenance, performance history, and tax treatment are not recorded. It also labels the catalog and stock as fictional demo fixtures.
- Order receipts show a per-key Passport. Verification, provenance, supplier, and batch values stay unrecorded unless reviewed data is supplied. The Passport snapshots seller/provenance state and delivery timestamp in the order transaction.
- PostgreSQL-backed shared authentication throttling from the production-readiness pass remains covered by the same verification run.
- The source and test changes are local and have not yet been pushed or deployed.

## Owner inputs before commercial launch

- Buyer-market scope selected as EU/EEA and UK. Business establishment country, seller model, and business/tax jurisdictions remain needed. Tax treatment needs qualified review.
- Authorized inventory sources and evidence needed for provenance. A proposed review and disclosure process is documented in [trust evidence and launch-source policy](TRUST_EVIDENCE_POLICY.md).
- Country-level account and platform restrictions from each product/SKU source. The policy records the recommended evidence model.
- Payment-provider eligibility, refund/dispute policy, seller payout terms, and business verification.
- Google OAuth credentials, verified email and password reset provider setup, OpenAI API key/model, and support contact address. The AI API key must be stored only as a server-side hosting secret.
- Whether creators, independent developers, and affiliates are in the initial launch scope.
