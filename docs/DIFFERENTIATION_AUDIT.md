# Differentiation audit

This table records the assignment baseline at `70a1d2f`. For subsequent work on the lab branch see the [workflow guide and limitations](ADVANCED.md).

## Assignment baseline

The public deployment is still the Eneba assignment demonstration. It is not a real multi-vendor business system. No new feature should present missing evidence as verified or report demo orders as successful customer transactions.

| Requested feature | Repository evidence | Status and safe next step |
| --- | --- | --- |
| All-inclusive pricing | Integer EUR cents including listed fees remain consistent through discovery, cart and checkout. | Partial. A Lithuanian entity and tax review must establish the correct VAT treatment before final tax-inclusive advertising. |
| Key Passport | Seller and supplier review states, eligible public batch metadata, platform, region and delivery time are captured with each receipt. | Manual evidence intake and review exist for recorded batches. No commercial supplier records or seller certifications have been supplied. |
| Compatibility engine | Advisory country, account and platform checks require unanimous reviewed inventory coverage for a positive result. Broad activation regions still govern checkout. | Obtain authoritative SKU rules and bind them to each paid reservation. Unknown evidence remains explicit. |
| Intelligent ranking | Offers are currently ranked by total including the listed fee. The old seeded seller rating/sales are no longer returned or used. There is no dispute or fulfillment dataset. | Price-first ranking is implemented. Trust ranking is deferred until audited completed-transaction data exists. Expose sample size and date range with any future signal. |
| Price history and wishlist | No price event history, saved product table, or notification settings exist. | Absent. Capture price observations with explicit source/time and add per-user saved items after verified accounts are available. |
| Catalog-connected AI assistant | Local search returns regional price and FAQ data. Optional AI matching can choose an approved record. A link opens the ticket workflow. | Provider tests use an HTTP fixture. Verify with a configured model and reviewed privacy disclosures. |
| Searchable FAQ | Searchable help center with factual English and Lithuanian demo guidance, categorized accordions, and explicit unavailable-policy notices. | Partial. Buyer-facing help pages exist at `/help` and `/faq`. There is no admin editor, publishing workflow, or independently reviewed commercial policy content. |
| Buyer protection | Owner-scoped tickets, order links, staff replies and notes, priority, assignment and status. Signed sandbox events track cumulative refunds and disputes. | Secure evidence storage, seller participation and a formal escalation timeline remain open. |
| Merchant analytics and repricing | There is no seller dashboard, seller-owned order ledger, unit cost, payout data, or repricing policy. | Absent. Profit and stock forecasts require real costs and transaction history. Automatic repricing should require explicit seller controls and bounds. |
| Purchase requests | No demand request, matching, or notification workflow exists. | Absent. Add consent, expiration, and anti-spam rules with real merchant inventory. |
| Creator storefronts and affiliates | No creator or developer profile, referral attribution, or commission ledger exists. | Absent. Requires attribution rules, disclosure, fraud controls, and payment accounting. |
| Production analytics | No analytics event pipeline or contribution-profit ledger exists. | Absent. Define event semantics and privacy/retention rules before collecting buyer behavior. |
| Premium visual identity | Original Checkpoint branding and art exist. Desktop/mobile browser journeys are tested. | Present for the demonstration. Run accessibility and performance reviews as production scope grows. |

## Recommended order

1. Rehearse the two merchant options in the [sandbox](SANDBOX.md), validate recovery and meet the [launch checks](PRODUCTION_READINESS.md).
2. Bind licensing, territory and tax evidence to each listing and reservation. Establish refund, dispute and seller policies.
3. Add price history and wishlist alerts with consent. Start recording verifiable operational outcomes separately from synthetic fixtures.
4. Evaluate seller ranking, repricing, requests, creator attribution and analytics once the relevant datasets and business rules exist.
