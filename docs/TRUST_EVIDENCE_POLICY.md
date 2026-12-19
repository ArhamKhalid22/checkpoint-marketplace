# Trust evidence and launch-source policy

## Initial market scope

The operating business is stated to be established in Lithuania. The intended first buyer-market scope is the EU/EEA and the UK. This is a market-selection decision, not confirmation that the application currently supports every country, currency, tax treatment, or activation rule in that scope. The current catalog and regional fields are still demo-level. Country-level rules must be recorded per offer before compatibility can be represented as confirmed.

The seller model, Lithuanian VAT status, product classification, and tax responsibility have not been supplied. Tax configuration and any claim that a displayed price includes VAT remain launch-blocked until those inputs receive qualified review. Lithuania's State Tax Inspectorate describes OSS as an optional way to simplify certain cross-border VAT obligations, but eligibility depends on the transactions and scheme involved. See [VMI's e-commerce and VAT guidance](https://www.vmi.lt/evmi/e-prekyba-ir-pvm-nuo-2021-m.-liepos-1-d.).

The [sandbox workflow](SANDBOX.md) records reference IDs and manual decisions. The demo has no real identity documents, product rights or country rules. A test account passing Stripe checks cannot certify supply.

## Recommended source and review process

### Seller identity and payout eligibility

Use the payment provider's marketplace onboarding and account-state signals as the source for identity checks that the provider performs. If Stripe Connect is retained, prefer Stripe-hosted or embedded Connect onboarding over collecting identity documents in this application. Persist the connected-account identifier, the provider's current capability and requirement state, and the time of the latest verified webhook or API refresh. Reconcile status changes from webhooks, since requirements may change after onboarding. Do not equate an account being created or onboarding completed with every payment or payout capability being enabled. The provider verifies identity for payment compliance. It does not certify inventory provenance or seller product quality. See [Stripe's Connect onboarding guidance](https://support.stripe.com/questions/payouts-or-charges-not-enabled-for-custom-connected-accounts) and [risk-based verification guidance](https://support.stripe.com/questions/risk-based-onboarding-requirements-for-connect).

Expose a narrowly defined buyer-facing badge only when the intended provider checks are satisfied. Label the scope of the check. Keep documents and sensitive personal data with the provider where possible.

### Supplier provenance and inventory batches

There is no universal platform source that certifies every third-party digital key. Treat provenance as an internal evidence review with a documented chain of custody:

1. Require seller identity onboarding before listing inventory.
2. Collect the product/SKU, platform, supplier legal name, source type, invoice or authorization evidence, purchase date, quantity, and inventory batch reference. Do not collect or store redeemable keys in review notes or logs.
3. Store evidence in access-controlled private storage. Save an immutable evidence identifier or content hash, reviewer, decision, review timestamp, product scope, and batch scope in the audit record.
4. Have a second reviewer approve exceptions, disputed suppliers, or unusually large batches. Quarantine inventory while evidence is missing, expired, inconsistent, or under review.
5. On the buyer Passport, publish only the reviewed status, review date, product/batch scope, and a safe supplier label when disclosure is permitted. Never expose invoices, private documents, keys, or internal risk notes.
6. Re-review on supplier changes, complaints, platform notices, unusual invalid-key rates, or evidence expiry. A passing review applies only to its documented scope and time.

Until this process and storage exist, represent provenance as `unrecorded`, not verified.

### Product compatibility

Build a versioned compatibility record for each product/SKU and inventory batch. Start with rights-holder or authorized distributor documents identifying the exact package/SKU and territory restrictions. Cross-check activation instructions against the platform's official consumer support material. Platform documentation describes general activation behavior, while the actual restriction can be package-specific. Steamworks, for example, describes keys as belonging to packages and requires territory-restricted keys to disclose the allowed territories. See [Steamworks package documentation](https://partner.steamgames.com/doc/store/application/packages) and [territory restriction guidance](https://partner.steamgames.com/doc?l=english&q=new+steam+policy).

Each rule should record source URL or private evidence reference, source owner, product/SKU, platform, country allow-list or deny-list, account-region constraints, edition or subscription requirements, reviewer, checked time, effective date, and rule version. Preserve prior versions so an order can be evaluated against the rule shown at purchase time.

For unsupported or conflicting evidence, mark the result unknown and avoid a compatibility guarantee. Country, account region, and preferred platform must be separate buyer inputs. Do not infer one from another or from a broad label such as EU, Global, or UK.

### Trust ranking and operational metrics

Calculate seller performance only from reconciled internal records. Define what counts as a paid, fulfilled, refunded, disputed, or chargeback order. Show the measurement window, denominator, sample size, and last-updated time. Exclude demo fixtures and test/simulated orders. Use neutral treatment for missing or low-volume evidence and disclose ranking factors. A Stripe identity status is not a seller-reliability score.

## Tax and all-inclusive pricing launch gate

Before enabling VAT-inclusive totals, obtain a written assessment from a qualified tax adviser for the business establishment country, the seller-of-record / deemed-supplier model, product classification, B2C/B2B scope, and each target country. Configure a tax engine only after that mapping and the payment-flow responsibility are agreed. Stripe exposes Connect tax-liability configuration, but the platform must select the correct liability arrangement; the tool does not determine the marketplace's legal status. See [Stripe's tax-liability API fields](https://docs.stripe.com/api/invoices/object) and the [European Commission's OSS guidance](https://vat-one-stop-shop.ec.europa.eu/one-stop-shop_en). UK guidance for digital services sold through a marketplace also describes circumstances where the platform accounts for VAT, so review the [current HMRC digital-services guidance](https://www.gov.uk/guidance/the-vat-rules-if-you-supply-digital-services-to-private-consumers).

Until reviewed and implemented, continue to disclose listed fees separately from tax and do not call the price tax-inclusive or all-inclusive.

## Required owner decisions before production integrations

- The owner identified Lithuania as the operating country. Confirm the legal entity and actual tax registrations.
- Whether the marketplace, seller, or another party is seller of record for each relevant product type.
- Whether Stripe Connect remains the payment and seller-onboarding provider, including the intended account type and loss-liability model.
- Initial seller types and accepted evidence for authorized sourcing, including evidence retention and review ownership.
- Country-level catalog, currency, and product/platform coverage for the first release.
- Tax-adviser-approved VAT treatment, calculation responsibilities, and receipt/invoice requirements.
