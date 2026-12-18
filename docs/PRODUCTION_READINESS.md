# Production readiness audit

## Current state

Checkpoint is a deployed, end-to-end tested marketplace demonstration. It is not ready to accept real customers, real seller inventory, or real money. The catalog, sellers, prices, sales counts, stock, and delivered game keys are fictional fixtures. The checkout records a simulated approve or decline result.

| Area | Present implementation | Production gap |
| --- | --- | --- |
| Application | React and TypeScript frontend, Go HTTP API, PostgreSQL, same-origin deployment | No staging environment, custom domain, monitoring, or verified restore procedure |
| Accounts | Email and password registration, bcrypt hashes, hashed random session tokens, HTTP-only cookies, protected order endpoints, origin checks, and shared PostgreSQL-backed login throttling | No Google OAuth, email verification, password reset, MFA, profiles, roles, export, login history, or account deletion |
| Catalog | Searchable fictional games, offers, regions, stock, and seller summaries | No seller-owned listings or verified supply; no upload or moderation workflow |
| Orders | Server calculates totals, signs short-lived quotes, atomically claims inventory, and protects retries | Inventory consists of synthetic codes; no payment ledger, refunds, disputes, or reconciliation |
| Payments | Test-only simulated approve/decline flow | No payment processor or seller payout integration. No card data is collected |
| Seller operations | Read-only seller information in the buyer experience | No seller application, identity verification, dashboard, listings, order handling, or payouts |
| Administration | No administrator role or dashboard | No moderation, access management, dispute handling, configurable fees, or audit trail |
| Messaging and email | Public searchable English/Lithuanian FAQ and a privacy-limited, server-side AI assistant integration. Assistant requires optional provider credentials. | No human ticketing, private conversations, transactional email, email verification, or recovery. AI feedback, admin FAQ editing, and human handoff are not implemented. |
| Security operations | Bound SQL parameters, input validation, origin checks, security headers, secure cookies on Render, request timeouts, shared PostgreSQL-backed hashed authentication throttling | No broader abuse controls, security monitoring, or incident workflow |
| Data and privacy | PostgreSQL persistence | No export/delete workflow, retention policy, backup/restore runbook, or reviewed privacy/legal pages |
| Hosting | Public Render free web service and PostgreSQL database | Free database has a limited lifetime; no production retention or recovery commitment |

The live site should be described as a demo until the production gates below are complete. Existing test accounts and simulated orders are present in its database from live end-to-end verification.

## Architecture choice

Keep the current React, Go, and PostgreSQL stack for the first production iteration. It already implements the buyer catalog and a transactionally safe simulated fulfillment path. Replacing it with Next.js, Supabase, and Vercel would add a migration without closing the payment, seller, legal, or supply gaps. Use external providers through narrow server-side interfaces so their credentials never reach the browser.

Use Stripe Connect for the marketplace payment and seller-payout model if the business, country, seller types, and product policies are eligible. Do not treat ordinary Checkout as a substitute for Connect. Provider availability, prohibited/restricted business rules, fee flow, refund liability, and seller verification need confirmation in the Stripe account before implementation is enabled for real transactions.

## Delivery phases and release gates

### Phase 1: Account foundations

- Add user profiles and explicit buyer, seller, and administrator roles with server-side authorization.
- Add verified email, password recovery, Google OAuth, MFA, session/device management, account export, and account deletion.
- Add security audit events and broader shared abuse controls. Authentication throttling is now stored in PostgreSQL as short-lived one-way key digests, with concurrent database coverage.
- Test role escalation, cross-account reads, CSRF/session handling, OAuth callback validation, email token expiry, and deletion/export behavior.

### Phase 2: Seller supply and catalog ownership

- Add seller applications, profile review, listing lifecycle, inventory ownership, and an administrator moderation queue.
- Store digital inventory encrypted at rest with access restricted to fulfillment code. Keep secrets and key material outside the repository and logs.
- Add image upload validation, storage limits, malware/content checks, and listing ownership tests.
- Do not onboard live listings until the source, licensing, regional activation, refund, and fulfillment policies are defined.

### Phase 3: Test-mode payments and accounting

- Implement Stripe Connect onboarding, server-calculated payment intents or checkout sessions, application fees, idempotent webhook processing, and a durable transaction ledger.
- Reconcile payment, order, inventory, refund, and payout states from verified provider events. Never fulfill from a browser redirect alone.
- Exercise test-mode buyer and seller onboarding, success, decline, duplicate/out-of-order webhook delivery, refund, dispute, and payout cases.
- Keep production payment keys and live charges disabled through this phase.

### Phase 4: Complete buyer and operations workflows

- Add buyer profile, favorites, seller contact, order tracking, verified reviews, notification preferences, and support/refund requests.
- Add private messaging with participant-scoped access, blocking, reporting, retention, and abuse handling.
- Add administrator tools with enforced roles, least privilege, audit history, safe suspension, moderation, and dispute workflows.
- Add transactional email templates and verify delivery, bounce, retry, and unsubscribe behavior as applicable.
- The first FAQ and catalog-grounded AI assistant are now in the codebase. Configure and test the optional AI provider in staging. Add editorial/admin publishing controls, feedback, and human escalation before treating it as customer support.

### Phase 5: Production operations and launch review

- Provision a durable PostgreSQL plan, automated backups, tested restoration, database migrations, staging, custom domain, HTTPS, and separate production secrets.
- Add error reporting, uptime checks, structured privacy-safe logs, alerts, rate limits, and incident procedures.
- Publish reviewed Terms, Privacy, Refund, Seller, and Community policies. Obtain qualified review for the countries and products served.
- Complete accessibility, privacy, threat-model, load, and end-to-end launch reviews. Turn on live payments only after provider/business verification and explicit launch approval.

## External setup needed

No external payment or OAuth credentials are currently configured. Before the corresponding phases can be verified, the owner will need to create and verify provider accounts, set allowed redirect/webhook URLs, and add secrets through the hosting secret manager:

- Google Cloud OAuth client and consent-screen configuration.
- Stripe platform account and Connect eligibility/business verification. Start with test-mode API and webhook secrets.
- OpenAI API project and server-side API key, plus a model enabled for that project. The assistant does not work as a generative service until configured.
- A transactional email provider and verified sending domain.
- A durable PostgreSQL plan with backups, plus a retention decision for the existing free database.
- A domain and monitoring/error-reporting account if those services are selected.

Credentials should be entered directly into the provider or Render secret manager. Do not paste secrets into chat, commit them, or place them in browser code. Legal eligibility, business verification, real seller sourcing, marketplace policies, and production launch approval remain owner decisions.

## Lithuania and initial buyer-market scope

The operating business is stated to be in Lithuania. The intended first buyer-market scope is the EU/EEA and UK. This does not resolve VAT treatment. The legal entity and VAT registration status, seller-of-record / deemed-supplier role, and classification of digital keys, licenses, and other products require review by a qualified Lithuanian accountant or tax adviser. VMI describes OSS as an optional simplification for certain cross-border supplies, depending on the scheme and transaction. See [VMI e-commerce VAT guidance](https://www.vmi.lt/evmi/e-prekyba-ir-pvm-nuo-2021-m.-liepos-1-d.). Stripe advertises Connect for marketplace platforms in Lithuania, but product eligibility and the precise funds flow still require Stripe approval. See [Stripe Lithuania Connect](https://stripe.com/en-lt/connect).

The application still shows broad `EU`, `UK`, and `NA` activation-region fixtures. It does not implement country-level EU/EEA compatibility, VAT calculations, a Lithuanian legal-entity configuration, or real payment processing.

## Immediate next implementation step

Start Phase 1 with shared authentication controls, user roles, profile schema, and authorization tests. Then add verified email and password recovery after the email provider and sending domain are configured. Keep the current payment simulator clearly labeled and unavailable as a claim of real payment processing until Stripe test-mode workflows and reconciliation are complete.
