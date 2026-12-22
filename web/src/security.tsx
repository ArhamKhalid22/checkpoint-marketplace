import { useState, useEffect, type FormEvent } from 'react'
import { Link, Navigate } from 'react-router-dom'
import { Fingerprint, ShieldCheck, Monitor, KeyRound } from 'lucide-react'
import { Loading, PageHead, Problem } from './components'
import { useStore, sessionChanged } from './state'
import { describe, post, useResource, type User } from './data'
import './workspace.css'

export interface Config {
  email: boolean
  providerDemo?: boolean
  hostedLab?: boolean
  googleMode?: 'simulation' | 'off' | 'oauth'
  stripeMode?: 'simulation' | 'off' | 'test'
  google: boolean
  mfa: boolean
  stripe: boolean
  ai: boolean
  merchant: string
  supportEmail: string
  legalName: string
  registration: string
  address: string
  vat: string
}
interface Account {
  user: User
  verified: boolean
  demo: boolean
  mfa: boolean
  google: boolean
  role: string
  secondFactor: boolean
  sessions: { id: string; device: string; time: number; current: boolean }[]
  events: { action: string; device: string; time: number }[]
}
export const useConfig = () => useResource<Config>('/api/config').data
export function useAccount() {
  const { user } = useStore()
  return useResource<Account>(user ? '/api/account' : null)
}
export async function google(password?: string, next = '/orders') {
  const result = await post<{ url: string }>(
    '/api/auth/google',
    password === undefined ? { next } : { link: true, password },
  )
  window.location.assign(result.url)
}
export function AccountPage() {
  const { user } = useStore()
  const profile = useAccount()
  const settings = useResource<Config>('/api/config')
  const config = settings.data
  const [secret, setSecret] = useState('')
  const [codes, setCodes] = useState<string[]>([])
  const [password, setPassword] = useState('')
  const [code, setCode] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const a = profile.data
  async function change(action: string, device?: string) {
    if (busy) return
    setBusy(true)
    setError('')
    setNotice('')
    try {
      if (action === 'google') return await google(password)
      const res = await post<{ secret?: string; codes?: string[] }>(
        '/api/account/' + action,
        device ? { device } : ['enroll', 'enable', 'disable'].includes(action) ? { password, code } : {},
      )
      if (action === 'logout-all') {
        sessionChanged()
        return window.location.replace('/signin')
      }
      if (action === 'verify') {
        setNotice('Check your inbox for the confirmation link.')
        return
      }
      if (res.secret) {
        setSecret(res.secret)
        return
      }
      setCodes(res.codes ?? [])
      setSecret('')
      setPassword('')
      setCode('')
      profile.retry()
    } catch (e) {
      setError(describe(e))
    } finally {
      setBusy(false)
    }
  }
  if (user === null) return <Navigate to="/signin?next=/account" replace />
  if (profile.error) return <Problem retry={profile.retry}>{profile.error}</Problem>
  if (settings.error) return <Problem retry={settings.retry}>{settings.error}</Problem>
  if (!a || !config) return <Loading />
  return (
    <div className="wrap page workspace">
      <PageHead title="Account security" subtitle={a.user.email}>
        <Link to="/orders" className="button secondary">
          Order history
        </Link>
      </PageHead>
      {error && <Problem>{error}</Problem>}
      {notice && (
        <p role="status" className="good">
          {notice}
        </p>
      )}
      {location.search.includes('link=failed') && (
        <Problem>Linking failed. Use a Google account with the same email address.</Problem>
      )}
      {codes.length > 0 && (
        <section className="panel work-card" role="status">
          <h2>Save your recovery codes now</h2>
          <p>Each code works once. Keep them somewhere private. They won’t appear again.</p>
          <div className="backup">
            {codes.map((c) => (
              <code key={c}>{c}</code>
            ))}
          </div>
          <button className="button secondary" onClick={() => setCodes([])}>
            I saved my codes
          </button>
        </section>
      )}
      <div className="work-grid">
        <section className="panel work-card">
          <h2>
            <ShieldCheck /> Sign-in protection
          </h2>
          <p>{config.providerDemo ? 'Synthetic test account' : a.demo ? 'Temporary demo account' : a.verified ? 'Email verified' : 'Email unverified'}</p>
          {a.secondFactor && a.verified && ['admin','super_admin','finance'].includes(a.role) && <Link className="lab-link" to="/insights">Marketplace operations</Link>}
          {!a.demo && !a.verified && config.email && (
            <button className="button secondary" disabled={busy} onClick={() => void change('verify')}>
              Send verification link
            </button>
          )}
          <p>Two-step verification · {a.mfa ? 'Enabled' : config.mfa && !a.demo ? 'Off' : 'Unavailable'}</p>
          {a.google && <p>{config.providerDemo ? 'Google sign-up simulation · synthetic identity.' : config.hostedLab ? 'Signed in with Google. Manage two-step verification in your Google account.' : 'Google linked. To set a password, use the email reset flow when available.'}</p>}
          {!config.providerDemo && !config.hostedLab && !a.demo && (config.mfa || (config.google && !a.google)) && (
            <form
              className="auth-form"
              onSubmit={(e) => {
                e.preventDefault()
                void change(a.mfa ? 'disable' : secret ? 'enable' : 'enroll')
              }}
            >
              <label>
                Current password
                <input
                  type="password"
                  autoComplete="current-password"
                  value={password}
                  required
                  onChange={(e) => setPassword(e.target.value)}
                />
              </label>
              {config.google && !a.google && !secret && (
                <button
                  className="button secondary"
                  type="button"
                  disabled={busy || !password}
                  onClick={() => void change('google')}
                >
                  Link Google account
                </button>
              )}
              {secret && (
                <>
                  <p>
                    Add Checkpoint to your authenticator app with this time-based setup key. It expires in 10
                    minutes.
                  </p>
                  <code>{secret}</code>
                </>
              )}
              {(secret || a.mfa) && (
                <label>
                  Authenticator code
                  <input
                    value={code}
                    required
                    autoComplete="one-time-code"
                    onChange={(e) => setCode(e.target.value)}
                  />
                </label>
              )}
              {config.email && !a.verified && !a.mfa && (
                <p>Verify your email first to enable two-step verification.</p>
              )}
              {config.mfa && (a.mfa || !config.email || a.verified) && (!a.mfa || a.role === 'customer') && (
                <button className="button primary" disabled={busy}>
                  <Fingerprint size={17} />
                  {a.mfa ? 'Disable two-step verification' : secret ? 'Confirm code' : 'Set up authenticator'}
                </button>
              )}
            </form>
          )}
        </section>
        <section className="panel work-card">
          <h2>
            <Monitor /> Signed-in devices
          </h2>
          {a.sessions.map((item) => (
            <div key={item.id} className="work-line">
              <div>
                {item.device}
                <small>{new Date(item.time * 1000).toLocaleString()}</small>
              </div>
              {item.current ? (
                <strong className="good">This device</strong>
              ) : (
                <button
                  className="button secondary small"
                  disabled={busy}
                  onClick={() => void change('revoke', item.id)}
                >
                  Revoke
                </button>
              )}
            </div>
          ))}
          <button className="button secondary" disabled={busy} onClick={() => void change('logout-all')}>
            Sign out of all devices
          </button>
        </section>
      </div>
      <section className="panel work-card">
        <h2>
          <KeyRound /> Recent activity
        </h2>
        {a.events.map((item, i) => (
          <div className="work-line" key={i}>
            <span>
              {item.action}
              <small>{item.device}</small>
            </span>
            <time>{new Date(item.time * 1000).toLocaleString()}</time>
          </div>
        ))}
      </section>
    </div>
  )
}

export function RecoveryPage() {
  const [params] = useState(() => new URLSearchParams(location.hash.slice(1)))
  const kind = params.has('verify') ? 'verify' : params.has('reset') ? 'reset' : 'forgot'
  const [done, setDone] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    window.history.replaceState(window.history.state, '', '/recover')
  }, [])
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setBusy(true)
    setError('')
    const data = new FormData(e.currentTarget)
    try {
      if (kind === 'forgot') await post('/api/auth/forgot', { email: data.get('email') })
      else await post('/api/auth/redeem', { kind, token: params.get(kind), password: data.get('password') ?? '' })
      if (kind === 'reset') {
        sessionChanged()
      }
      setDone(true)
    } catch (e) {
      setError(describe(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="wrap page auth-page">
      <section className="panel auth-panel">
        <h1>{kind === 'verify' ? 'Verify email' : 'Reset password'}</h1>
        {done ? (
          <p role="status">
            {kind === 'forgot'
              ? 'If this account is eligible, look for a reset link in your inbox.'
              : kind === 'verify'
                ? 'Email verified.'
                : 'Password updated. All sessions have ended.'}
          </p>
        ) : (
          <form className="auth-form" onSubmit={(e) => void submit(e)}>
            {kind === 'verify' && (
              <p>
                Use the browser where you signed in to this account. Only confirm email for an account you created.
              </p>
            )}
            {kind === 'forgot' && (
              <label>
                Email
                <input required type="email" name="email" autoComplete="email" />
              </label>
            )}
            {kind === 'reset' && (
              <label>
                New password
                <input required minLength={10} type="password" name="password" autoComplete="new-password" />
              </label>
            )}
            {error && <Problem>{error}</Problem>}
            <button disabled={busy} className="button primary">
              {kind === 'forgot' ? 'Send reset link' : kind === 'verify' ? 'Confirm email' : 'Save password'}
            </button>
          </form>
        )}
        <p className="auth-switch">
          <a href="/signin">Back to sign in</a>
        </p>
      </section>
    </div>
  )
}
