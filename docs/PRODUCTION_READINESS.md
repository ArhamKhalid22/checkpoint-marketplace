# Production readiness audit

> This audit describes the public assignment release. [Marketplace lab](ADVANCED.md) documents additional sandbox functionality and its remaining launch conditions.

Checkpoint is a public demonstration for the Eneba internship assignment. Games, sellers, prices, stock and delivered codes are synthetic. No real money is accepted. A test receipt or a successful onboarding fixture provides no commercial verification.

## Release boundaries

| Area | Implemented | Outstanding |
| --- | --- | --- |
| Accounts | Password hashing, session digests, device revocation, two-step sign-in, recovery codes, shared throttles, security activity and optional Google and Resend adapters | Test actual OAuth and mail delivery, recovery abuse handling, breach response, account export and deletion |
| Supply | Sandbox applications, Express account onboarding, explicit review, separate batch decisions and a Key Passport | Real identity checks, licensing, supplier evidence, independent exception review, seller-owned listings and inventory ingestion |
| Catalog | Listed-fee totals and a separate country, gaming account and platform tool | No verified country dataset. Product check is advisory. Bind authoritative rules to the reserved unit and the quote before live sales. |
| Inventory | Optional authenticated encryption, owner-scoped key retrieval, consistent stock eligibility and reservation locks | Restore rehearsal with managed keys, rotation, monitoring, quarantine and real supplier integration. Default demo codes remain synthetic. |
| Checkout | Simulator by default. Hosted Stripe test checkout, seller or platform routing, signed event handling, holds, partial refund requests and dispute status | Provider-backed sandbox tests, product approval, reconciliation worker, accounting, fee and payout policy, VAT, commercial invoices and transfers |
| Support | Bilingual FAQ and local chat, opt-in AI record selection, owned tickets, staff notes, assignment, priorities and status | Staff coverage, retention and deletion, reviewed policies, secure evidence uploads, seller messaging, appeal process and actual AI provider testing |
| Administration | Restricted support, moderation, finance and administrative actions with verified email and second factor | Role assignment is operator-managed. Add independent access reviews, immutable event retention and documented incident procedures. |
| Hosting | Same-origin Go service, React and PostgreSQL, health endpoint, migrations, CI and a Render demo Blueprint | Durable data plan, backup and recovery drills, staging isolation, alerts, accessibility and load testing |

## Commercial decisions

The business location supplied is Lithuania. The intended launch markets are EU/EEA and UK. Existing NA, EU, UK and Global activation labels are fictional catalog fixtures. Prices are EUR amounts including listed fees. Tax calculation is absent.

1. Confirm the registered entity, tax registrations, buyer contact details, permitted suppliers, rights to resell each product type and the party responsible for the sale. Never substitute demo seller names for registered businesses.
2. Select the customer contract and settlement model. Check [Stripe Connect merchant guidance](https://docs.stripe.com/connect/merchant-of-record), [restricted businesses](https://stripe.com/legal/restricted-businesses) and provider eligibility for the actual products. The [operator guide](SANDBOX.md) explains how to test both supported charge models. No live-payment switch exists.
3. Have qualified advisers review the applicable EU, EEA and UK treatment, including VAT, digital-content withdrawal rights, refunds, trader traceability and consumer disclosures. See the [trust evidence policy](TRUST_EVIDENCE_POLICY.md) and [Digital Services Act](https://eur-lex.europa.eu/eli/reg/2022/2065). Applicability depends on the eventual service and seller model.
4. Configure real providers only in an isolated test environment first. Review privacy notices, data processing, retention and contractual obligations. Keep provider keys server-side. Confirm ownership and restore procedures for all services.
5. Conduct an independent security and operational review before using real customer data. Test late or missing payment events, failures while issuing refunds, suspension during checkout and key restoration. Reconcile all exception queues before authorizing any expansion.

## Deployment and verification

Follow the [setup guide](SANDBOX.md) and [verification report](TEST_REPORT.md). Keep the public demo on simulated checkout. The Render Blueprint uses free infrastructure. Check the [free plan limitations](https://render.com/docs/free) before sharing links or relying on data retention. Existing demos may contain test orders from verification.
