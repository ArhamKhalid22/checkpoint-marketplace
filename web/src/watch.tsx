import { riskTotal, type Outcomes } from './scoring'
import { useEffect, useState, useSyncExternalStore, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { Bookmark, BellRing, TrendingDown } from 'lucide-react'
import { PageHead, Problem, Loading } from './components'
import { useStore } from './state'
import {
  describe,
  money,
  offerOptions,
  productLink,
  post,
  regionNames,
  useResource,
  date,
  type Offer,
  type Region,
} from './data'
import './lab.css'

type Watch = {
  slug: string
  title: string
  image: string
  region: Region
  target: number | null
  until: number | null
  current: number | null
  reviewed: number | null
  matchOffer: string | null
}
type Alert = {
  id: number
  title: string
  slug: string
  region: Region
  target: number
  total: number
  at: number
  seen: boolean
  requested: boolean
}
type Feed = { items: Watch[]; alerts: Alert[] }
type Point = { at: number; total: number | null }
type ProductRegion = { slug: string; region: Region }
// This tab may navigate while a write is pending. Keep only a count per buyer.
const pending = new Map<string, number>()
function writing(owner: string, delta: number) {
  const count = (pending.get(owner) ?? 0) + delta
  if (count > 0) pending.set(owner, count)
  else pending.delete(owner)
  window.dispatchEvent(new Event('watch-pending'))
}
function subscribePending(listener: () => void) {
  window.addEventListener('watch-pending', listener)
  return () => window.removeEventListener('watch-pending', listener)
}
// A save can finish after the buyer has left the product screen. Invalidate
// whichever feed is mounted, including an earlier read still in flight.
function useWatchFeed() {
  const { user } = useStore()
  const [revision, bump] = useState(0)
  useEffect(() => {
    const changed = () => bump((value) => value + 1)
    window.addEventListener('watch-updated', changed)
    return () => window.removeEventListener('watch-updated', changed)
  }, [])
  return useResource<Feed>(user ? '/api/watch?v=' + revision : null)
}
export function PriceWatch({ slug, region }: ProductRegion) {
  const { user } = useStore()
  const history = useResource<{ current: number | null; points: Point[] }>(
    `/api/prices/${encodeURIComponent(slug)}?region=${region}`,
  )
  const feed = useWatchFeed()
  const item = feed.data?.items.find((i) => i.slug === slug && i.region === region)
  const points = history.data?.points ?? []
  const priced = points.flatMap((p) => (p.total == null ? [] : [p.total]))
  const min = Math.min(...priced),
    max = Math.max(...priced)
  return (
    <details className="panel work-card lab-watch">
      <summary>
        <TrendingDown size={18} />
        Price history &amp; alerts{' '}
        <span>
          {item ? 'Saved · ' : ''}
          {regionNames[region]}
        </span>
      </summary>
      <div className="work-grid">
        <div>
          {history.error ? (
            <Problem retry={history.retry}>{history.error}</Problem>
          ) : history.loading ? (
            <Loading />
          ) : (
            <>
              <h3>{priced.length ? 'Lowest observed ' + money(min) : 'No priced samples yet'}</h3>
              <p>
                Best available total including listed fees. Changes are sampled each minute while the server
                runs.
              </p>
              {points.length < 2 ? (
                <p>Tracking has just started. A chart will appear after the first change.</p>
              ) : (
                <>
                  <svg
                    className="lab-chart"
                    viewBox="0 0 320 88"
                    role="img"
                    aria-label="Recent price changes from oldest to newest. Gaps indicate no stock. Exact values follow."
                  >
                    {points.map((p, i) => {
                      if (p.total === null) return null
                      const step = 300 / (points.length - 1)
                      const y = (n: number) => (max === min ? 42 : 77 - (65 * (n - min)) / (max - min))
                      const prev = points[i - 1]?.total
                      return (
                        <g key={i}>
                          {prev != null && (
                            <path
                              d={`M${10 + (i - 1) * step} ${y(prev)} h${step} V${y(p.total)}`}
                              fill="none"
                              stroke="currentColor"
                              strokeWidth="2"
                            />
                          )}
                          <circle cx={10 + i * step} cy={y(p.total)} r="3" fill="currentColor" />
                        </g>
                      )
                    })}
                  </svg>
                </>
              )}
              <ol className="lab-samples">
                {points
                  .slice()
                  .reverse()
                  .map((p, i) => (
                    <li key={i}>
                      <time>{new Date(p.at * 1000).toLocaleString()}</time>
                      <strong>{p.total === null ? 'Out of stock' : money(p.total)}</strong>
                    </li>
                  ))}
              </ol>
            </>
          )}
        </div>
        {!user ? (
          <Link className="button secondary" to="/signin?next=/wishlist">
            Sign in for a wishlist
          </Link>
        ) : feed.error ? (
          <Problem retry={feed.retry}>{feed.error}</Problem>
        ) : feed.loading ? (
          <Loading />
        ) : (
          <WatchForm key={user.id} slug={slug} region={region} item={item} />
        )}
      </div>
    </details>
  )
}
function WatchForm({ slug, region, item }: ProductRegion & { item?: Watch }) {
  const { notify, user } = useStore()
  const [busy, setBusy] = useState(false),
    [error, setError] = useState('')
  async function change(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (!user || busy) return
    const form = new FormData(e.currentTarget)
    const remove = (e.nativeEvent as SubmitEvent).submitter?.getAttribute('value') === 'remove'
    const value = String(form.get('target') || '')
      .trim()
      .replace(',', '.')
    const target = value ? Math.round(Number(value) * 100) : null
    if (!remove && ((value && !/^\d{1,4}(\.\d{1,2})?$/.test(value)) || (form.has('request') && !target)))
      return setError('Enter an amount with up to two decimal places. Requests need a target.')
    writing(user.id, 1)
    setBusy(true)
    setError('')
    try {
      await post(
        '/api/watch',
        remove
          ? { action: 'remove', slug, region }
          : { action: 'save', slug, region, target, request: form.has('request') },
      )
      notify(remove ? 'Removed from wishlist.' : 'Wishlist updated.')
      window.dispatchEvent(new Event('watch-updated'))
    } catch (err) {
      setError(describe(err))
    } finally {
      writing(user.id, -1)
      setBusy(false)
    }
  }
  return (
    <form className="auth-form" onSubmit={change} aria-busy={busy}>
      <label>
        Target total in EUR (optional)
        <input
          name="target"
          inputMode="decimal"
          placeholder="e.g. 15.00"
          defaultValue={item?.target ? (item.target / 100).toFixed(2) : ''}
        />
      </label>
      <label className="lab-check">
        <input name="request" type="checkbox" defaultChecked={!!item?.until} />
        Send a 30-day purchase request
      </label>
      <p>
        Requests match reviewed stock from verified sellers only. Sellers see aggregate demand. No purchase is
        made. Alerts appear in your wishlist.
      </p>
      {error && <Problem>{error}</Problem>}
      <div className="work-actions">
        <button disabled={busy} className="button primary">
          <Bookmark size={16} />
          {busy ? 'Saving…' : item ? 'Update watch' : 'Save to wishlist'}
        </button>
        {item && (
          <button value="remove" disabled={busy} className="button secondary">
            Remove
          </button>
        )}
      </div>
      <Link className="lab-link" to="/wishlist">
        View wishlist and alerts
      </Link>
    </form>
  )
}
export function WatchPage() {
  const { user } = useStore()
  const feed = useWatchFeed()
  const [error, setError] = useState('')
  const saving = useSyncExternalStore(subscribePending, () => !!user && pending.has(user.id))
  async function mark(alert: number) {
    try {
      await post('/api/watch', { action: 'read', alert })
      window.dispatchEvent(new Event('watch-updated'))
    } catch (err) {
      setError(describe(err))
    }
  }
  if (user === undefined) return <Loading />
  return (
    <div className="wrap page workspace">
      <PageHead title="Wishlist" subtitle="Watch the total you would pay in each activation region.">
        <button onClick={feed.retry} className="button secondary">
          Refresh
        </button>
      </PageHead>
      {!user && (
        <Link className="button primary" to="/signin?next=/wishlist">
          Sign in to see saved games
        </Link>
      )}
      {feed.loading && <Loading />}
      {(feed.error || error) && <Problem retry={feed.retry}>{feed.error || error}</Problem>}
      {feed.data?.alerts.map((a) => (
        <div key={a.id} className="panel work-card">
          <h3>
            <BellRing size={16} />
            {a.requested ? 'Request matched' : 'Target reached'} · {a.title}
          </h3>
          <p>
            {date(a.at)} · {regionNames[a.region]} · {money(a.total)} against {money(a.target)}. Check the
            current offer before buying.
          </p>
          <div className="work-actions">
            <Link className="lab-link" to={productLink(a.slug, a.region)}>
              Compare now
            </Link>
            {a.seen ? (
              <small>Read</small>
            ) : (
              <button className="button secondary small" onClick={() => void mark(a.id)}>
                Mark read
              </button>
            )}
          </div>
        </div>
      ))}
      {saving && <p role="status">Saving your wishlist…</p>}
      {!saving && feed.data && !feed.data.items.length && (
        <div className="panel work-card">
          <h2>No games saved yet</h2>
          <p>Open Price history &amp; alerts on a game to save it.</p>
          <Link className="lab-link" to="/store">
            Browse games
          </Link>
        </div>
      )}
      {feed.data?.items.map((w) => (
        <article className="panel work-card" key={w.slug + w.region}>
          <h2>
            <Link to={productLink(w.slug, w.region)}>
              {w.title} · {regionNames[w.region]}
            </Link>
          </h2>
          <p>
            {w.current == null ? 'Sold out' : money(w.current) + ' currently'}
            {w.until
              ? ' · Request ' +
                (w.until * 1000 < Date.now() ? 'expired ' : 'expires ') +
                date(w.until) +
                ' · ' +
                (w.reviewed ? money(w.reviewed) + ' reviewed' : 'No reviewed stock')
              : ''}
          </p>
          {w.matchOffer && (
            <Link
              className="lab-link"
              to={productLink(w.slug, w.region) + '#offer-' + encodeURIComponent(w.matchOffer)}
            >
              View matching reviewed offer
            </Link>
          )}
          <WatchForm slug={w.slug} region={w.region} item={w} />
        </article>
      ))}
    </div>
  )
}

export function useRanking(slug: string, region: Region, offers: Offer[]) {
  const metrics = useResource<Record<string, Outcomes>>('/api/performance/' + encodeURIComponent(slug))
  const [useTrust, toggle] = useState(false)
  const { eligible } = offerOptions(offers, region)
  const signals = metrics.data ?? {}
  const ready = eligible.length > 1 && eligible.every((o) => signals[o.id])
  const active = ready && useTrust
  const score = (o: Offer) => riskTotal(o.totalCents, signals[o.id])
  const ordered = active
    ? eligible
        .slice()
        .sort((a, b) => score(a) - score(b) || a.totalCents - b.totalCents || a.id.localeCompare(b.id))
    : eligible
  const notes: Record<string, string> = {}
  for (const [id, h] of Object.entries(signals))
    notes[id] = `${h.fulfilled}/${h.sample} delivered · ${h.onTime} on time · ${h.disputed} disputes`
  return { ordered, notes, active, ready, toggle, failed: !!metrics.error }
}
export function Ranking({ ordered, active, ready, toggle, failed }: ReturnType<typeof useRanking>) {
  if (!ordered.length) return null
  return (
    <details className="lab-why">
      <summary>Why {ordered[0].seller} is first</summary>
      <p>
        {active
          ? 'This offer has the lowest risk-adjusted score.'
          : 'We compare available offers that match this activation region, including listed fees.'}{' '}
        The first offer costs {money(ordered[0].totalCents)}.
      </p>
      {ready ? (
        <label className="lab-check">
          <input type="checkbox" checked={active} onChange={(e) => toggle(e.target.checked)} />
          Rank with seller history
        </label>
      ) : (
        <p>
          {failed
            ? 'Seller history unavailable.'
            : 'Ranking uses price until every competing seller has at least 20 reviewed outcomes in 90 days.'}{' '}
          Demo purchases do not count.
        </p>
      )}
      {ready && (
        <p>
          The score adds up to 4% for missed deliveries, 4% for disputes and 2% for late or missed deliveries.
          Each count is divided by orders plus 20 to reduce small-sample effects. Your checkout price stays
          the same.
        </p>
      )}
    </details>
  )
}
