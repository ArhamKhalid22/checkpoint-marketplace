import { Protection } from './cases'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Link, Navigate, useSearchParams } from 'react-router-dom'
import { CircleHelp, Globe2, ShieldCheck, Store, CreditCard } from 'lucide-react'
import { PageHead, Problem, Loading } from './components'
import { useAccount, useConfig } from './security'
import { useStore } from './state'
import { checkoutID, date, describe, money, post, useResource, type Offer, type Order } from './data'

const countries =
  'AT BE BG HR CY CZ DK EE FI FR DE GR HU IE IT LV LT LU MT NL PL PT RO SK SI ES SE IS LI NO GB'.split(' ')
const names = new Intl.DisplayNames('en', { type: 'region' })
function Country({ label, name }: { label: string; name: string }) {
  return (
    <label>
      {label}
      <select name={name} defaultValue="" required>
        <option value="" disabled>
          Choose country
        </option>
        {countries.map((c) => (
          <option key={c} value={c}>
            {names.of(c)}
          </option>
        ))}
      </select>
    </label>
  )
}
export function Compatibility({ offers }: { offers: Offer[] }) {
  const [result, setResult] = useState('')
  const [busy, setBusy] = useState(false)
  async function check(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setBusy(true)
    try {
      setResult(
        (await post<{ message: string }>('/api/compatibility', Object.fromEntries(new FormData(e.currentTarget))))
          .message,
      )
    } catch (e) {
      setResult(describe(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <details className="panel work-card compatibility">
      <summary>
        <Globe2 size={17} /> Check country, gaming account and platform
      </summary>
      <form className="auth-form" onChange={() => setResult('')} onSubmit={(e) => void check(e)}>
        <fieldset disabled={busy} className="work-grid">
          <label>
            Offer
            <select name="offer">
              {offers.map((o) => (
                <option key={o.id} value={o.id}>
                  {o.seller} · {o.region} · {money(o.totalCents)}
                </option>
              ))}
            </select>
          </label>
          <label>
            Gaming platform
            <select name="platform" defaultValue="" required>
              <option disabled value="">
                Choose platform
              </option>
              <option>Steam</option>
              <option>Xbox</option>
              <option>PlayStation</option>
            </select>
          </label>
          <Country label="Your country" name="country" />
          <Country label="Gaming account country" name="account" />
        </fieldset>
        <button className="button secondary" disabled={busy}>
          Check compatibility
        </button>
        <p role="status">
          {result ||
            'This checks the available batches now. A region label alone cannot confirm country eligibility.'}
        </p>
      </form>
    </details>
  )
}

type Ticket = {
  id: string
  category: string
  order: string | null
  status: string
  priority: string
  escalated: boolean
  mine: boolean
  messages: { body: string; staff: boolean; internal: boolean; time: number }[]
}
function useQueue() {
  const [params] = useSearchParams()
  const profile = useAccount()
  const role = profile.data?.secondFactor && profile.data.verified ? profile.data.role : 'customer'
  return { params, role, admin: ['admin', 'super_admin'].includes(role) }
}
function useAction(refresh: () => void) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  async function run(url: string, body: object, confirm = '', headers?: Record<string, string>) {
    if (busy) return false
    setBusy(true)
    setError('')
    setNotice('')
    try {
      const data = await post<{ url?: string }>(url, body, headers)
      if (data?.url) window.location.assign(data.url)
      else {
        setNotice(confirm)
        refresh()
      }
      return true
    } catch (e) {
      setError(describe(e))
      return false
    } finally {
      setBusy(false)
    }
  }
  return {
    busy,
    run,
    feedback: (
      <>
        {error && <Problem>{error}</Problem>}
        {notice && (
          <p className="good" role="status">
            {notice}
          </p>
        )}
      </>
    ),
  }
}

export function SupportPage() {
  const { params, role, admin } = useQueue()
  const { user } = useStore()
  const staff = params.has('staff')
  const url = '/api/tickets' + (staff ? '?scope=staff' : '')
  const queue = useResource<{ items: Ticket[] }>(user ? url : null)
  const orders = useResource<{ items: Order[] }>(user && !staff ? '/api/orders' : null)
  const action = useAction(queue.retry)
  const [topic, setTopic] = useState(params.get('topic') || 'other')
  const needsOrder = ['activation', 'refund', 'dispute'].includes(topic)
  const waitingForOrders = orders.loading || (needsOrder && !orders.data)
  async function submit(e: FormEvent<HTMLFormElement>, id?: string) {
    e.preventDefault()
    if (!staff && !id && waitingForOrders) return
    const form = e.currentTarget
    const values = Object.fromEntries(new FormData(form))
    const b = staff ? { id, ...values, internal: !!values.internal, assign: !!values.assign } : { id, ...values }
    if (await action.run(url, b, id ? 'Reply saved.' : 'Request saved. Check this page for replies.')) form.reset()
  }
  if (user === undefined) return <div className="wrap page"><Loading label="Checking your session…" /></div>
  if (user === null) return <Navigate to="/signin?next=/support" replace />
  return (
    <div className="wrap page workspace">
      <PageHead
        title={staff ? 'Support queue' : 'Support requests'}
        subtitle="Keep passwords, payment details and product keys out of messages."
      >
        <div className="work-actions">
          <Link className="button secondary" to="/help">
            Help center
          </Link>
          {(admin || role === 'support') && (
            <Link className="button secondary" to={staff ? '/support' : '/support?staff'}>
              {staff ? 'My requests' : 'Staff queue'}
            </Link>
          )}
        </div>
      </PageHead>
      {action.feedback}
      {!staff && (
        <section className="panel work-card">
          <h2>
            <CircleHelp /> Start a request
          </h2>
          <p>These requests stay in the test system. No response time or refund is guaranteed.</p>
          {orders.error && <Problem retry={orders.retry}>Could not load orders. Retry to link an order or choose a general topic.</Problem>}
          <form className="auth-form" onSubmit={(e) => void submit(e)}>
            <div className="work-grid">
              <label>
                Topic
                <select name="category" value={topic} onChange={(event) => setTopic(event.target.value)}>
                  {[
                    'account',
                    'activation',
                    'delivery',
                    'payment',
                    'refund',
                    'dispute',
                    'seller',
                    'privacy',
                    'other',
                  ].map((v) => (
                    <option key={v} value={v}>
                      {v[0].toUpperCase() + v.slice(1)}
                    </option>
                  ))}
                </select>
              </label>
              <label>
                Related order
                <select
                  key={orders.data?.items.length}
                  name="order"
                  disabled={!orders.data}
                  required={needsOrder}
                  defaultValue={params.get('order') ?? ''}
                >
                  <option value="">{orders.loading ? 'Loading orders…' : needsOrder ? 'Choose an order' : 'No order'}</option>
                  {orders.data?.items.map((o) => (
                    <option key={o.id} value={o.id}>
                      {o.id.slice(0, 8)} · {o.items[0]?.title}
                    </option>
                  ))}
                </select>
              </label>
            </div>
            <label>
              How can we help?
              <textarea name="message" rows={4} minLength={3} maxLength={1500} required />
            </label>
            <button className="button primary" disabled={action.busy || waitingForOrders}>
              Submit request
            </button>
          </form>
        </section>
      )}
      <div className="page-head">
        <h2>{staff ? 'Cases' : 'Your requests'}</h2>
        <button className="button secondary small" onClick={queue.retry}>
          Refresh
        </button>
      </div>
      {queue.error && <Problem retry={queue.retry}>{queue.error}</Problem>}
      {queue.loading && <Loading />}
      {queue.data?.items.length === 0 && <p>No requests yet.</p>}
      {queue.data?.items.map((t) => (
        <section className="panel work-card" key={t.id}>
          <h3>
            #{t.id.slice(0, 10)} · {t.category} · {t.status}
          </h3>
          {t.order && <p>Order {t.order}</p>}
          {t.escalated && <p className="caution">Administrator review requested</p>}
          <Protection id={t.id} staff={staff} closed={t.status==='closed'} hasOrder={!!t.order} refresh={queue.retry}/>
          {t.messages.map((m, i) => (
            <div className="thread-message" key={i}>
              <small>
                {m.internal ? 'Staff note' : m.staff ? 'Support' : 'Customer'} · {date(m.time)}
              </small>
              {m.body}
            </div>
          ))}
          {(staff ? (!t.escalated || admin) : t.status !== 'closed') && (
            <form className="auth-form" onSubmit={(e) => void submit(e, t.id)}>
              {staff && (
                <div className="work-grid">
                  <label>
                    Status
                    <select name="status" defaultValue={t.status}>
                      {['open', 'pending', 'resolved', 'closed'].map((v) => (
                        <option key={v}>{v}</option>
                      ))}
                    </select>
                  </label>
                  <label>
                    Priority
                    <select name="priority" defaultValue={t.priority}>
                      {['normal', 'high', 'urgent'].map((v) => (
                        <option key={v}>{v}</option>
                      ))}
                    </select>
                  </label>
                  <label>
                    <input type="checkbox" name="internal" /> Private note
                  </label>
                  <label>
                    <input type="checkbox" name="assign" defaultChecked={t.mine} /> Assign to me
                  </label>
                </div>
              )}
              <label>
                Reply
                <textarea required name="message" minLength={3} maxLength={1500} />
              </label>
              <button className="button secondary" disabled={action.busy}>
                Save reply
              </button>
            </form>
          )}
        </section>
      ))}
    </div>
  )
}

type Seller = {
  id: string
  name: string
  country: string
  status: string
  connected: boolean
  enabled: boolean
  evidence: string
  seller?: string
}
export function SellerPage() {
  const { admin, params, role } = useQueue()
  const { user } = useStore()
  const config = useConfig()
  const review = params.has('review')
  const app = useResource<{ items: Seller[] }>(
    user && !params.has('batches') ? '/api/sellers' + (review ? '?scope=review' : '') : null,
  )
  const action = useAction(app.retry)
  if (user === null) return <Navigate to="/signin?next=/sell" replace />
  if (config?.providerDemo || config?.hostedLab) return (
    <div className="wrap page workspace">
      <PageHead title="Seller onboarding" subtitle="This demo is for test buyers. Seller applications and payouts are disabled." />
      <Link to="/store" className="button secondary">Browse the store</Link>
    </div>
  )
  if (!config) return <div className="wrap page"><Loading label="Checking seller options…" /></div>
  if (params.has('batches')) return <BatchQueue />
  return (
    <div className="wrap page workspace">
      <PageHead
        title={review ? 'Seller review' : 'Seller onboarding'}
        subtitle="Sandbox only. Use test data. Seller payouts and commercial listings are disabled."
      >
        {admin && (
          <Link className="button secondary" to={review ? '/sell' : '/sell?review'}>
            {review ? 'My application' : 'Review sellers'}
          </Link>
        )}
      </PageHead>
      {(admin || role === 'moderator') && (
        <p>
          <Link className="button secondary" to="/sell?batches">
            Review inventory batches
          </Link>
        </p>
      )}
      {action.feedback}
      {app.error && <Problem>{app.error}</Problem>}
      {!review && app.data?.items.length === 0 && (
        <section className="panel work-card">
          <h2>
            <Store /> Apply as a seller
          </h2>
          <p>
            Verify your email and set up an authenticator in <Link to="/account">Account security</Link>. Enter a
            reference to sourcing evidence held privately by your reviewer. Never upload keys here.
          </p>
          <form
            className="auth-form"
            onSubmit={(e) => {
              e.preventDefault()
              void action.run('/api/sellers/apply', Object.fromEntries(new FormData(e.currentTarget)))
            }}
          >
            <label>
              Legal name
              <input name="name" required maxLength={120} />
            </label>
            <div className="work-grid">
              <Country label="Registration country" name="country" />
              <label>
                Entity
                <select name="type">
                  <option value="company">Business</option>
                  <option value="individual">Individual</option>
                </select>
              </label>
            </div>
            <label>
              Supplier evidence reference
              <input required name="evidence" maxLength={100} />
            </label>
            <button className="button primary" disabled={action.busy}>
              Submit application
            </button>
          </form>
        </section>
      )}
      {app.data?.items.map((a) => (
        <section key={a.id} className="panel work-card">
          <h2>
            <ShieldCheck />
            {a.name} · {a.country}
          </h2>
          <p>
            {a.status} · {a.evidence} ·{' '}
            {a.enabled
              ? 'Sandbox capabilities enabled'
              : a.connected
                ? 'Check requirements in Stripe'
                : 'No connected account'}
          </p>
          {review ? (
            <form
              className="auth-form"
              onSubmit={(e) => {
                e.preventDefault()
                void action.run('/api/sellers/review', {
                  id: a.id,
                  ...Object.fromEntries(new FormData(e.currentTarget)),
                })
              }}
            >
              <label>
                Catalog seller ID for approval
                <input name="seller" defaultValue={a.seller ?? ''} />
              </label>
              <label>
                Decision
                <select name="decision" defaultValue="" required>
                  <option value="" disabled>
                    Select decision
                  </option>
                  <option>approved</option>
                  <option>rejected</option>
                  <option>suspended</option>
                </select>
              </label>
              <button className="button primary" disabled={action.busy}>
                Save decision
              </button>
            </form>
          ) : (
            config?.stripe &&
            ['pending', 'approved'].includes(a.status) && (
              <div className="work-actions">
                <button
                  className="button primary"
                  disabled={action.busy}
                  onClick={() => void action.run('/api/sellers/onboard', {})}
                >
                  Continue to Stripe sandbox
                </button>
                {a.connected && (
                  <button
                    className="button secondary"
                    disabled={action.busy}
                    onClick={() => void action.run('/api/sellers/refresh', {})}
                  >
                    Refresh verification status
                  </button>
                )}
              </div>
            )
          )}
        </section>
      ))}
    </div>
  )
}

type Payment = {
  refundPending: boolean
  id: string
  amount: number
  status: string
  orderId?: string
  dispute?: string
  refunded: number
  url?: string
  cart: string
  offers: string[]
  direct: boolean
  created: number
}
export function PaymentsPage() {
  const { params, role, admin } = useQueue()
  const { user, cartId, removePurchased } = useStore()
  const config = useConfig()
  const finance = params.has('finance')
  const result = useResource<{ items: Payment[] }>(
    user ? '/api/payments' + (finance ? '?scope=finance' : '') : null,
  )
  const action = useAction(result.retry)
  // The return URL is only a hint. Fulfillment still requires a verified webhook.
  const review = params.get('review')
  const waiting = !finance && config?.stripeMode === 'test' && !!review &&
    result.data?.items.some((item) => item.id === review && item.status === 'pending')
  const attempts = useRef(0)
  useEffect(() => { attempts.current = 0 }, [review])
  useEffect(() => {
    if (!waiting || attempts.current >= 8) return
    const handle = window.setTimeout(() => {
      attempts.current++
      result.retry()
    }, 2500)
    return () => window.clearTimeout(handle)
  }, [waiting, result.retry])
  const confirmed = result.data?.items.find((i) => i.status === 'paid' && i.cart === cartId?.replaceAll('-', ''))
  const currentCart = result.data?.items.filter(i => i.cart === cartId?.replaceAll('-', '')) ?? []
  const latest = currentCart.find(i => i.status === 'pending') ?? currentCart[0]
  const [request, setRequest] = useState(checkoutID)
  useEffect(() => {
    if (confirmed && cartId && !finance) removePurchased(confirmed.offers, cartId)
  }, [confirmed, cartId, finance, removePurchased])
  if (user === null) return <Navigate to="/signin?next=/payments" replace />
  return (
    <div className="wrap page workspace">
      <PageHead
        title="Test payments"
        subtitle={config?.providerDemo ? 'Stripe simulation · Only a signed test event releases the synthetic key.' : 'Delivery starts after Stripe confirms payment. Refresh to see the latest status.'}
      >
        <div className="work-actions">
          {(admin || role === 'finance') && (
            <Link to={finance ? '/payments' : '/payments?finance'} className="button secondary">
              {finance ? 'My payments' : 'Finance queue'}
            </Link>
          )}
          <button className="button secondary" onClick={result.retry}>
            Refresh status
          </button>
        </div>
      </PageHead>
      {action.feedback}
      {result.error && <Problem>{result.error}</Problem>}
      {waiting && <p role="status">{attempts.current < 8 ? 'Waiting for Stripe confirmation. The status will refresh automatically.' : 'Confirmation is still pending. Refresh later before starting another checkout.'}</p>}
      {result.data?.items.length === 0 && <p>No Stripe test payments yet.</p>}
      {result.data?.items.map((i) => (
        <section className="panel work-card" key={i.id}>
          <h2>
            <CreditCard />
            {money(i.amount)} · {i.status}
          </h2>
          <p className="lab-reference">
            {date(i.created)} · {i.direct ? 'Seller charge' : 'Platform charge'} · {i.id}
          </p>
          {i.refunded > 0 && <p>Refunded {money(i.refunded)}</p>}
          {i.dispute && <p>Dispute · {i.dispute}</p>}
          {i.orderId && !finance && <Link className="lab-link" to={'/orders/' + i.orderId}>Open receipt</Link>}
          {i.url && !finance && <a className="lab-link" href={i.url}>Resume Stripe test checkout</a>}
          {!finance && (i.status==='failed' || i.status==='expired') && latest?.id === i.id &&
            <Link to="/checkout" className="lab-link">Return to checkout</Link>}
          {i.refundPending && <p>Refund requested. Waiting for confirmation from Stripe.</p>}
          {finance && !i.refundPending && i.status === 'paid' && !i.dispute && i.refunded < i.amount && (
            <form
              className="auth-form"
              onSubmit={(e) => {
                e.preventDefault()
                const amount = Number(new FormData(e.currentTarget).get('amount'))
                void action
                  .run('/api/stripe/refund', { id: i.id, amount }, 'Request sent. Wait for Stripe confirmation.', {
                    'Idempotency-Key': request,
                  })
                  .then((ok) => {
                    if (ok) setRequest(checkoutID())
                  })
              }}
            >
              <label>
                Sandbox refund in EUR cents
                <input name="amount" required type="number" min={1} max={i.amount - i.refunded} />
              </label>
              <button className="button secondary" disabled={action.busy}>
                Request test refund
              </button>
            </form>
          )}
        </section>
      ))}
    </div>
  )
}

type Batch = {
  offer: string
  batch: string
  seller: string
  stock: number
  held: number
  status: string
  expiry: number | null
}

function BatchQueue() {
  const queue = useResource<{ items: Batch[] }>('/api/batches')
  const action = useAction(queue.retry)
  async function save(e: FormEvent<HTMLFormElement>, item: Batch) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    const codes = (key: string) =>
      String(form.get(key) || '')
        .toUpperCase()
        .split(/[,\s]+/)
        .filter(Boolean)
    const decision = String(form.get('decision'))
    const validUntil = Math.floor(Date.parse(String(form.get('expiry'))) / 1000)
    await action.run(
      '/api/batches/review',
      {
        offer: item.offer,
        batch: item.batch,
        decision,
        evidence: form.get('evidence'),
        label: form.get('label'),
        countries: codes('countries'),
        accounts: codes('accounts'),
        validUntil,
      },
      'Decision saved for unallocated inventory.',
    )
  }
  return (
    <div className="wrap page workspace">
      <PageHead
        title="Inventory reviews"
        subtitle="Review the original supplier evidence and exact regional restrictions before approval."
      >
        <Link to="/sell" className="button secondary">
          Seller onboarding
        </Link>
      </PageHead>
      {action.feedback}
      {queue.error && <Problem retry={queue.retry}>{queue.error}</Problem>}
      {queue.loading && <Loading />}
      {queue.data?.items.length === 0 && (
        <p>No batches have been recorded. Unbatched demonstration keys cannot be certified here.</p>
      )}
      {queue.data?.items.map((item) => (
        <section className="panel work-card" key={JSON.stringify([item.offer, item.batch])}>
          <h2>
            {item.offer} · {item.batch}
          </h2>
          <p>
            {item.seller} · {item.status} · {item.stock} unsold · {item.held} reserved{' '}
            {item.expiry && '· Review expires ' + date(item.expiry)}
          </p>
          {item.held > 0 ? (
            <p>Resolve open payments before changing this batch.</p>
          ) : (
            <form className="auth-form" onSubmit={(e) => void save(e, item)}>
              <div className="work-grid">
                <label>
                  Private evidence reference
                  <input name="evidence" required minLength={3} maxLength={100} />
                </label>
                <label>
                  Public supplier label (optional)
                  <input name="label" maxLength={80} />
                </label>
              </div>
              <p>
                For approval, list both sets of country codes separated by commas. Use GB for the UK. Reject a
                batch when the rights or restrictions cannot be confirmed.
              </p>
              <div className="work-grid">
                <label>
                  Allowed buyer countries
                  <input name="countries" placeholder="LT, LV" />
                </label>
                <label>
                  Allowed gaming account countries
                  <input name="accounts" placeholder="LT, LV" />
                </label>
                <label>
                  Review expires (local time)
                  <input name="expiry" required type="datetime-local" />
                </label>
                <label>
                  Decision
                  <select name="decision" required defaultValue="">
                    <option value="" disabled>
                      Select decision
                    </option>
                    <option value="verified">Approve evidence</option>
                    <option value="rejected">Reject batch</option>
                  </select>
                </label>
              </div>
              <button className="button primary" disabled={action.busy}>
                Record review
              </button>
            </form>
          )}
        </section>
      ))}
    </div>
  )
}
