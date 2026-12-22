import { useState } from 'react'
import { Link } from 'react-router-dom'
import { ArrowUpRight, Check, Copy, CreditCard, ShieldCheck } from 'lucide-react'
import { Loading, Problem } from './components'
import { useResource } from './data'
import type { Config } from './security'
import './providerSetup.css'

function SetupValue({ label, value }: { label: string; value: string }) {
  const [status, setStatus] = useState('')
  return (
    <div className="setup-value">
      <strong>{label}</strong>
      <div>
        <code>{value}</code>
        <button
          type="button"
          aria-label={'Copy ' + label}
          onClick={async () => {
            try {
              await navigator.clipboard.writeText(value)
              setStatus('Copied')
            } catch {
              setStatus('Select the text to copy it.')
            }
          }}
        >
          {status === 'Copied' ? <Check size={16} /> : <Copy size={16} />} Copy
        </button>
      </div>
      {status && <span role="status">{status}</span>}
    </div>
  )
}

const events = [
  'checkout.session.completed',
  'checkout.session.expired',
  'checkout.session.async_payment_succeeded',
  'checkout.session.async_payment_failed',
  'charge.refunded',
  'charge.dispute.created',
  'charge.dispute.updated',
  'charge.dispute.closed',
]
export function ProviderSetup() {
  const { data: config, error, retry } = useResource<Config>('/api/config')
  if (error)
    return (
      <div className="wrap page">
        <Problem retry={retry}>{error}</Problem>
      </div>
    )
  if (!config)
    return (
      <div className="wrap page">
        <Loading label="Checking provider settings…" />
      </div>
    )
  const google = config.googleMode === 'oauth'
  const stripe = config.stripeMode === 'test'
  const origin = window.location.origin
  return (
    <div className="wrap page provider-setup">
      <div className="setup-intro">
        <span>CHECKPOINT / TEST STORE</span>
        <h1>Sign-in and payments</h1>
        <p>
          These indicators show how the server is configured. A completed Google sign-in and a signed Stripe
          event confirm that the accounts work.
        </p>
        {config.hostedLab && (
          <p>
            The lab resets on sleep, restart or redeploy. Use a test Google account and Stripe test data only.
          </p>
        )}
      </div>
      <div className="setup-grid">
        <section>
          <div className="setup-title">
            <ShieldCheck aria-hidden />
            <h2>Google sign-in</h2>
          </div>
          <strong className={google ? 'setup-configured' : 'setup-pending'}>
            {google
              ? 'OAuth configured'
              : config.providerDemo
                ? 'Simulation · Google setup pending'
                : 'Google setup pending'}
          </strong>
          <p>
            Use a Web application client in Google Auth Platform. Add the test account under Audience if the
            app is in testing.
          </p>
          <SetupValue label="Authorized redirect URI" value={origin + '/api/auth/google/callback'} />
          <SetupValue label="Site origin" value={origin} />
          <p>
            Save <code>GOOGLE_CLIENT_ID</code> and <code>GOOGLE_CLIENT_SECRET</code> in the server
            environment.
          </p>
          <div className="setup-links">
            <a href="https://console.cloud.google.com/auth/clients" target="_blank" rel="noreferrer">
              Google clients <ArrowUpRight size={15} />
            </a>
            <a href="https://console.cloud.google.com/auth/audience" target="_blank" rel="noreferrer">
              Audience <ArrowUpRight size={15} />
            </a>
          </div>
        </section>
        <section>
          <div className="setup-title">
            <CreditCard aria-hidden />
            <h2>Stripe Checkout</h2>
          </div>
          <strong className={stripe ? 'setup-configured' : 'setup-pending'}>
            {stripe
              ? 'Test mode configured'
              : config.providerDemo
                ? 'Simulation · Stripe setup pending'
                : 'Stripe setup pending'}
          </strong>
          <p>
            Choose the same sandbox for the secret key and webhook. Create an event destination for your
            account using snapshot events.
          </p>
          <SetupValue label="Webhook endpoint" value={origin + '/api/stripe/webhook'} />
          <details>
            <summary>8 Stripe events to select</summary>
            <ul>
              {events.map((e) => (
                <li key={e}>
                  <code>{e}</code>
                </li>
              ))}
            </ul>
          </details>
          <p>
            Save <code>STRIPE_TEST_KEY</code> (rk_test_… or sk_test_…) and the endpoint’s{' '}
            <code>STRIPE_WEBHOOK_SECRET</code> (whsec_…) in the server environment.
          </p>
          <div className="setup-links">
            <a href="https://dashboard.stripe.com/test/apikeys" target="_blank" rel="noreferrer">
              Test keys <ArrowUpRight size={15} />
            </a>
            <a href="https://dashboard.stripe.com/test/webhooks" target="_blank" rel="noreferrer">
              Webhooks <ArrowUpRight size={15} />
            </a>
          </div>
        </section>
      </div>
      <section className="setup-next">
        <div>
          <h2>{google && stripe ? 'Test the full checkout' : 'After adding the settings'}</h2>
          <p>
            Only the owner should enter credentials in the hosting dashboard. Save each pair together and
            deploy. Keep secrets out of chat and source control.
          </p>
          {stripe && !google && <p>Configure Google to sign in as a verified buyer before using Stripe.</p>}
        </div>
        {config.google && (
          <Link className="button primary" to={google ? '/game/neon-divide' : '/register'}>
            {google ? 'Start with Neon Divide' : 'Try the simulation'}
          </Link>
        )}
      </section>
    </div>
  )
}
