import { useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { date, describe, money, post, useResource } from './data'
import { Loading, PageHead, Problem } from './components'
import { useStore } from './state'

type Stat = [string, number | string]
function Metrics({ values }: { values: Stat[] }) {
  return (
    <div className="lab-metrics">
      {values.map(([label, value]) => (
        <div key={label} className="lab-metric">
          <small>{label}</small>
          <strong>{value}</strong>
        </div>
      ))}
    </div>
  )
}
type Line = {
  id: string
  title: string
  region: string
  stock: number
  requests: number
  base: number
  fee: number
  units: number
  gross: number
  cost: number | null
  estimate: number | null
  days: number | null
  enabled: boolean
  low: number | null
  high: number | null
  proposal: number | null
  lastEdit: number | null
}
function Rule({ o, refresh }: { o: Line; refresh: () => void }) {
  const { notify } = useStore()
  const [busy, setBusy] = useState(false),
    [error, setError] = useState('')
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const data = new FormData(e.currentTarget)
    const amount = (name: string) => Math.round(Number(data.get(name)) * 100)
    setBusy(true)
    setError('')
    try {
      await post('/api/merchant/desk', {
        offer: o.id,
        base: o.base,
        cost: amount('cost'),
        low: amount('low'),
        high: amount('high'),
        enabled: data.has('enabled'),
      })
      notify('Pricing rule saved.')
      refresh()
    } catch (err) {
      setError(describe(err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <details>
      <summary className="lab-link">Unit economics &amp; repricing · {o.enabled ? 'Enabled' : 'Off'}</summary>
      <p>
        Match a different seller’s in-stock total for the same region label. The base moves at most 5% every
        24 hours within your limits. Reserved stock pauses changes. The worker checks once a minute while
        online.
      </p>
      <p>
        {o.proposal === null
          ? 'A saved rule and comparable stock are needed for a preview.'
          : 'Next candidate base ' + money(o.proposal) + ' plus ' + money(o.fee) + ' fee.'}{' '}
        {o.lastEdit && 'Last automatic edit ' + date(o.lastEdit)}
      </p>
      <form onSubmit={submit} className="auth-form">
        {(
          [
            ['cost', 'Cost per key', o.cost],
            ['low', 'Minimum base', o.low ?? o.base],
            ['high', 'Maximum base', o.high ?? o.base],
          ] as const
        ).map(([name, label, value]) => (
          <label key={name}>
            {label} in EUR
            <input
              type="number"
              step="0.01"
              min={name === 'cost' ? 0 : 0.01}
              max="1000"
              name={name}
              defaultValue={value == null ? '' : (value / 100).toFixed(2)}
              required
            />
          </label>
        ))}
        <label className="lab-check">
          <input type="checkbox" name="enabled" defaultChecked={o.enabled} />
          Allow bounded automatic price changes
        </label>
        {error && <Problem>{error}</Problem>}
        <button disabled={busy} className="button secondary">
          Save pricing rule
        </button>
      </form>
    </details>
  )
}
export function MerchantDesk() {
  const { user } = useStore()
  const desk = useResource<Line[]>(user ? '/api/merchant/desk' : null)
  return (
    <div className="wrap page workspace">
      <PageHead
        title="Seller workspace"
        subtitle="Approved test accounts with two-step sign-in. All totals reflect synthetic activity."
      >
        <Link to="/sell" className="button secondary">
          Seller application
        </Link>
      </PageHead>
      {!user && (
        <Link className="lab-link" to="/signin?next=/merchant">
          Sign in
        </Link>
      )}
      {desk.loading && <Loading />}
      {desk.error && <Problem retry={desk.retry}>{desk.error}</Problem>}
      {desk.data && (
        <>
          <section className="panel work-card">
            <h2>Inventory outlook</h2>
            <p>
              Estimated margin uses the current unit cost against 30 days of base sales, before returns and
              taxes. Days of cover assumes the last 30 days repeat and needs five sales. Requests are
              aggregate buyer interest.
            </p>
            <div className="work-actions">
              <Link className="lab-link" to="/seller-cases">
                Buyer messages
              </Link>
              <button className="button secondary" onClick={desk.retry}>
                Refresh
              </button>
            </div>
          </section>
          {desk.data.length === 0 && <p>No offers assigned.</p>}
        </>
      )}
      {desk.data?.map((o) => (
        <section key={o.id} className="panel work-card">
          <h2>
            {o.title} · {o.region}
          </h2>
          <p>
            {money(o.base)} base + {money(o.fee)} listed fee
          </p>
          <Metrics
            values={[
              ['Stock', o.stock],
              ['Units in 30 days', o.units],
              ['Days of cover', o.days ?? 'Insufficient data'],
              ['Active requests', o.requests],
              ['Base sales', money(o.gross)],
              ['Est. margin', o.estimate === null ? 'Cost missing' : money(o.estimate)],
            ]}
          />
          <Rule o={o} refresh={desk.retry} />
        </section>
      ))}
    </div>
  )
}
type Report = {
  retained: number
  cohort: number
  orders: number
  total: number
  fees: number
  refunds: number
  disputes: number
  contribution: number | null
  buyers: number
  repeat: number
  quotes: number
  converted: number
  delivered: number
  items: number
  open: number
  pending: number
  requests: number
  sellers: { seller: string; units: number; gross: number; shipped: number }[]
}
function ratio(n: number, d: number) {
  return d ? `${((100 * n) / d).toFixed(1)}% (${n}/${d})` : 'No sample'
}
export function AdminDesk() {
  const { user } = useStore()
  const feed = useResource<Report>(user ? '/api/insights' : null)
  const d = feed.data
  return (
    <div className="wrap page workspace">
      <PageHead
        title="Marketplace operations"
        subtitle="Private · Last 30 days · Demo and sandbox activity only"
      >
        <button className="button secondary" onClick={feed.retry}>
          Refresh
        </button>
      </PageHead>
      {!user && (
        <Link className="lab-link" to="/signin?next=/insights">
          Sign in
        </Link>
      )}
      {feed.error && <Problem retry={feed.retry}>{feed.error}</Problem>}
      {feed.loading && <Loading />}
      {d && (
        <>
          <section className="panel work-card">
            <h2>Checkout and delivery</h2>
            <Metrics
              values={[
                ['Quoted carts converted', ratio(d.converted, d.quotes)],
                ['Delivered order lines', ratio(d.delivered, d.items)],
                ['Repeat buyers', ratio(d.repeat, d.buyers)],
                ['30-day retention', ratio(d.retained, d.cohort)],
                ['Orders', d.orders],
                ['Order totals', money(d.total)],
                ['Listed fees', money(d.fees)],
                ['Refunded', money(d.refunds)],
                ['Dispute records', d.disputes],
                ['Est. contribution', d.contribution === null ? 'Unavailable' : money(d.contribution)],
              ]}
            />
            <p>
              Conversion counts distinct quoted carts, including retries only once. Repeat buyers have at
              least two orders in the period. Retention counts buyers whose first order was 30–60 days ago and
              who returned within 30 days. Estimated contribution subtracts recorded variable costs from
              listed fees. Missing costs, disputes or refunds suppress it.
            </p>
          </section>
          <section className="panel work-card">
            <h2>Current queues</h2>
            <div className="work-actions">
              <Link className="lab-link" to="/support?staff">
                {d.open} active tickets
              </Link>
              <Link className="lab-link" to="/sell?review">
                {d.pending} pending sellers
              </Link>
              <Link className="lab-link" to="/payments?finance">
                Refunds
              </Link>
              <Link className="lab-link" to="/creators?review">
                Creator review
              </Link>
              <span>{d.requests} purchase requests</span>
            </div>
          </section>
          <section className="panel work-card">
            <h2>Seller performance</h2>
            {d.sellers.length === 0 && <p>No order lines recorded.</p>}
            {d.sellers.map((s) => (
              <div key={s.seller}>
                <h3>{s.seller}</h3>
                <p>
                  {money(s.gross)} base sales · {ratio(s.shipped, s.units)} delivered
                </p>
              </div>
            ))}
          </section>
        </>
      )}
    </div>
  )
}
