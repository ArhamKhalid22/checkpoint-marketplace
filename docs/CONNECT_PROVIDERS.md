# Enable Google sign-up and Stripe sandbox on the advanced lab

[Check provider status](https://checkpoint-marketplace-lab.onrender.com/setup) · [Open registration](https://checkpoint-marketplace-lab.onrender.com/register) · [Try a purchase](https://checkpoint-marketplace-lab.onrender.com/game/neon-divide)

Use the separate `checkpoint-marketplace-lab` service only. The internship service on `main` keeps its existing authentication and payment simulator. The lab accepts test buyers and fictional inventory. It cannot charge live cards or make seller payouts. No company registration, paid database, custom domain, AI key, email account or live merchant decision is needed for this exercise.

## 1. Create a Google web client

1. Open [Google Auth Platform](https://console.cloud.google.com/auth/overview) and select or create the project you intend to use for this test. Set the app name and owner contact in [Branding](https://console.cloud.google.com/auth/branding). In [Audience](https://console.cloud.google.com/auth/audience), choose the intended audience. For an external test, use Testing and add your test Google account if required. The server requests only `openid` and `email`.
2. Open [Clients](https://console.cloud.google.com/auth/clients). Create an OAuth client of type **Web application**. Register this exact **Authorized redirect URI**, including the path, with no trailing slash.

   `https://checkpoint-marketplace-lab.onrender.com/api/auth/google/callback`

   The server uses a redirect-based flow. It does not require the Google JavaScript SDK. The site origin, if requested, is `https://checkpoint-marketplace-lab.onrender.com`.
3. Save the client ID and client secret securely. Use `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET` in Render. The [Google OpenID Connect guide](https://developers.google.com/identity/openid-connect/openid-connect) describes the client and redirect registration.

## 2. Configure one Stripe sandbox

1. Open [Stripe sandbox keys](https://dashboard.stripe.com/test/apikeys). Select a dedicated sandbox. Prefer a dedicated test key with **Checkout Sessions** write access for your account only. The lab accepts `rk_test_` and `sk_test_` values for `STRIPE_TEST_KEY`. Keep connected account and payout permissions off. The browser redirects to hosted Checkout and does not need a publishable key.
2. In [Stripe Webhooks](https://dashboard.stripe.com/test/webhooks) in the same sandbox, add an event destination for **Your account**. Use snapshot events and a webhook endpoint at this exact URL.

   `https://checkpoint-marketplace-lab.onrender.com/api/stripe/webhook`

3. Select `checkout.session.completed`, `checkout.session.expired`, `checkout.session.async_payment_succeeded`, `checkout.session.async_payment_failed`, `charge.refunded`, `charge.dispute.created`, `charge.dispute.updated` and `charge.dispute.closed`.
4. Save the endpoint’s signing secret beginning `whsec_` as `STRIPE_WEBHOOK_SECRET`. A Stripe CLI forwarding secret belongs to a different endpoint. See the [webhook guide](https://docs.stripe.com/webhooks).

## 3. Save the settings and verify

In Render, open **Environment** for the advanced service. Add the four values as server environment variables. Save each pair together and select **Save and deploy**. Keep the values private. Never paste them into a conversation, screenshot, commit, test log, or Vite setting. No additional origin, database, vault, provider selector or merchant settings are required. The test binary uses the service HTTPS origin and a single platform test charge. This does not select a commercial seller of record.

| Server settings | Live behavior |
| --- | --- |
| Neither pair | Clearly labeled local simulations in a dedicated binary |
| Google only | Real Google sign-up and the standard simulated payment flow |
| Stripe only | Stripe test endpoint active. Buyer sign-up waits for Google. |
| Both pairs | Real Google OAuth and Stripe-hosted test checkout |
| Incomplete pair or live Stripe key | Startup rejected. Inspect the Render deployment and correct the settings. |

Check [provider status](https://checkpoint-marketplace-lab.onrender.com/setup) after the deploy. A configured label proves only which server settings loaded. `node scripts/check-providers.mjs` checks the live deployment’s mode, callback destination and rejection of unsigned webhook requests without a login or payment.

Use a dedicated Google test account. Add an offer, continue to checkout and sign up with Google. The browser should visit `accounts.google.com`, then return to checkout. Select Stripe and follow the redirect to `checkout.stripe.com`. Use only a [Stripe test card](https://docs.stripe.com/testing) there. Check the matching event delivery in the Stripe dashboard, then check [payment history](https://checkpoint-marketplace-lab.onrender.com/payments) for one paid order with one matching receipt. A return URL alone never confirms payment. A canceled or incomplete Checkout session can be resumed until Stripe reports expiry.

## Boundaries and troubleshooting

- The container builds the real provider executable without the `showcase` build tag. It has no provider simulation routes, event generator or synthetic identity middleware. A separate executable runs only when all four settings are empty. Provider mode validates Google state, PKCE, nonce, issuer, audience and verified email. The payment handler checks the raw webhook signature, sandbox flag, session ID, reference, currency, amount and matching reservation before delivery.
- A Google redirect mismatch usually means an incorrect client type, hostname, protocol, callback path or trailing slash. If a Stripe test stays pending, inspect the endpoint’s delivery log, sandbox selection and signing secret. A dashboard-generated sample event cannot fulfill an unrelated order. Retry the original event only against the matching reservation.
- The [free Render lab](https://render.com/docs/free) has temporary PostgreSQL storage. Email, Google account ID, sessions, inventory, support cases and orders reset on sleep, restart or redeploy. A late webhook cannot restore a lost reservation. Complete the flow in one session and use only test data. Google and Stripe keep their own records independently.
- Persistent buyer accounts require a separate durable database and stable secrets. Use the normal service deployment described in [the operator guide](SANDBOX.md) for that environment. Keep the original internship database isolated.
