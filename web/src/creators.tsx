import { useState, type FormEvent } from 'react'
import { Link, useParams, useSearchParams } from 'react-router-dom'
import { PageHead, Problem, Loading, ProductCard } from './components'
import { post, describe, date, useResource, type Product } from './data'
import { useStore } from './state'
import { useAccount } from './security'

type Page = {
  handle: string
  name: string
  bio: string
  developer: boolean
  picks: string[]
  reviewed: number
}
type Draft = Page & { evidence: string; version: number; status: string; orders: number; referrals: number }

function Studio({ review, products }: { review: boolean; products: Product[] }) {
  const path = '/api/studio' + (review ? '?scope=review' : '')
  const queue = useResource<Draft[]>(path)
  const [error, setError] = useState(''),
    [busy, setBusy] = useState(false)
  const { notify } = useStore()
  const mine = queue.data?.[0]
  async function save(body: object) {
    setBusy(true)
    setError('')
    try {
      await post(path, body)
      queue.retry()
      notify(review ? 'Review saved.' : 'Submitted for independent review.')
    } catch (e) {
      setError(describe(e))
    } finally {
      setBusy(false)
    }
  }
  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const data = new FormData(e.currentTarget)
    void save({
      ...Object.fromEntries(data),
      picks: data.getAll('picks'),
      developer: data.has('developer'),
      version: mine?.version ?? 0,
    })
  }
  return (
    <div>
      {queue.loading && <Loading />}
      {(queue.error || error) && <Problem retry={queue.retry}>{queue.error || error}</Problem>}
      {review && queue.data?.length === 0 && <p>No submissions yet.</p>}
      {queue.data?.map((p) => (
        <article key={p.handle} className="panel work-card">
          <h2>
            {p.name} · {p.status}
          </h2>
          <p>
            @{p.handle} · {p.developer ? 'Independent developer' : 'Creator'} · {p.bio}
          </p>
          <p>{p.picks.map((slug) => products.find((x) => x.slug === slug)?.title ?? slug).join(' · ')}</p>
          {review ? (
            <>
              <p>Private evidence reference · {p.evidence}</p>
              <p>
                Check identity, rights to the listed games and the supplied evidence independently before
                approving.
              </p>
              <div className="work-actions">
                {(p.status === 'pending'
                  ? ['approved', 'rejected']
                  : p.status === 'approved'
                    ? ['suspended']
                    : []
                ).map((decision) => (
                  <button
                    key={decision}
                    className="button secondary"
                    disabled={busy}
                    onClick={() => void save({ handle: p.handle, version: p.version, decision })}
                  >
                    {decision === 'approved' ? 'Approve' : decision === 'rejected' ? 'Reject' : 'Suspend'}
                  </button>
                ))}
              </div>
            </>
          ) : (
            <p>
              {p.referrals} opt-ins · {p.orders} attributed demo orders · no commission
            </p>
          )}
          {p.status === 'approved' && (
            <Link className="lab-link" to={'/creator/' + p.handle}>
              Open public storefront
            </Link>
          )}
        </article>
      ))}
      {!review && queue.data && (!mine || mine.status === 'rejected') && (
        <form className="panel work-card auth-form" onSubmit={submit}>
          <h2>Submit a collection</h2>
          <p>Use test details only. Public listings require an independent review.</p>
          <label>
            Handle
            <input
              required
              pattern={'[a-z][a-z0-9\\-]{2,31}'}
              minLength={3}
              maxLength={32}
              name="handle"
              defaultValue={mine?.handle}
              readOnly={!!mine}
            />
          </label>
          <label>
            Display name
            <input name="name" required maxLength={60} defaultValue={mine?.name} />
          </label>
          <label>
            Introduction
            <textarea name="bio" minLength={5} maxLength={350} required defaultValue={mine?.bio} />
          </label>
          <label>
            Private evidence reference
            <input name="evidence" required maxLength={100} defaultValue={mine?.evidence} />
          </label>
          <label className="lab-check">
            <input name="developer" type="checkbox" defaultChecked={mine?.developer} />
            Request independent developer review
          </label>
          <fieldset className="work-grid">
            <legend>Pick up to 12 catalog games</legend>
            {products.map((p) => (
              <label key={p.slug} className="lab-check">
                <input
                  type="checkbox"
                  name="picks"
                  value={p.slug}
                  defaultChecked={mine?.picks.includes(p.slug)}
                />
                {p.title}
              </label>
            ))}
          </fieldset>
          <button className="button primary" disabled={busy}>
            Submit for review
          </button>
        </form>
      )}
    </div>
  )
}
function Attribution({ handle }: { handle?: string }) {
  const { user } = useStore()
  const ref = useResource<{ handle?: string; ends?: number }>(user ? '/api/attribution' : null)
  const [busy, setBusy] = useState(false),
    [error, setError] = useState('')
  async function set(action: string) {
    setBusy(true)
    setError('')
    try {
      await post('/api/attribution', { action, handle })
      ref.retry()
    } catch (e) {
      setError(describe(e))
    } finally {
      setBusy(false)
    }
  }
  if (!user)
    return handle ? (
      <Link className="lab-link" to="/signin?next=/creators">
        Sign in to opt into referral credit
      </Link>
    ) : null
  if (!handle && !ref.data?.handle) return null
  return (
    <section className="panel work-card">
      <h2>Optional referral credit</h2>
      <p>
        If you opt in, your first qualifying demo order in seven days counts toward this creator’s totals.
        Only selected titles qualify. Your price stays the same and nobody is paid.
      </p>
      {ref.error && <Problem retry={ref.retry}>{ref.error}</Problem>}
      {error && <Problem>{error}</Problem>}
      {ref.data &&
        (ref.data.handle ? (
          <>
            <p>
              Crediting @{ref.data.handle} until {date(ref.data.ends!)}
            </p>
            <button disabled={busy} className="button secondary" onClick={() => void set('stop')}>
              Stop referral credit
            </button>
          </>
        ) : (
          <button className="button secondary" disabled={busy} onClick={() => void set('credit')}>
            Credit this creator for 7 days
          </button>
        ))}
    </section>
  )
}

export function Creators() {
  const { handle } = useParams(),
    [params] = useSearchParams(),
    { region, user } = useStore()
  const account = useAccount().data
  const admin = account?.verified && account.secondFactor && ['admin', 'super_admin'].includes(account.role)
  const directory = useResource<Page[]>(
    '/api/creators' + (handle ? '?handle=' + encodeURIComponent(handle) : ''),
  )
  const games = useResource<{ items: Product[] }>('/api/products?region=' + region)
  const review = !!admin && params.has('review'),
    page = directory.data?.[0]
  return (
    <div className="wrap page">
      <PageHead
        title={review ? 'Creator review' : handle && page ? page.name : 'Creator storefronts'}
        subtitle="Reviewed collections · Demo catalog"
      >
        <div className="work-actions">
          {handle && (
            <Link className="lab-link" to="/creators">
              All creators
            </Link>
          )}
          {admin && (
            <Link className="lab-link" to={review ? '/creators' : '/creators?review'}>
              {review ? 'Directory' : 'Review submissions'}
            </Link>
          )}
        </div>
      </PageHead>
      {games.error && <Problem retry={games.retry}>{games.error}</Problem>}
      {directory.error && <Problem retry={directory.retry}>{directory.error}</Problem>}
      {directory.loading && <Loading />}
      {!review && directory.data?.length === 0 && (
        <section className="panel work-card">
          <h2>{handle ? 'Storefront unavailable' : 'No reviewed collections yet'}</h2>
          <p>Only profiles approved after an independent evidence review appear here.</p>
          <Link className="lab-link" to="/store">
            Explore all games
          </Link>
        </section>
      )}
      {!review &&
        directory.data?.map((p) => (
          <article key={p.handle} className="panel work-card">
            <h2>
              <Link to={'/creator/' + p.handle}>
                @{p.handle} · {p.name}
              </Link>
            </h2>
            <p>
              {p.developer ? 'Independent developer' : 'Creator'} · Demo review {date(p.reviewed)} · {p.bio}
            </p>
            {handle ? (
              <div className="product-grid home-grid">
                {p.picks.map((slug) => {
                  const game = games.data?.items.find((g) => g.slug === slug)
                  return game ? <ProductCard item={game} key={slug} region={region} /> : null
                })}
              </div>
            ) : (
              <Link className="lab-link" to={'/creator/' + p.handle}>
                See {p.picks.length} picks
              </Link>
            )}
          </article>
        ))}
      {!review && <Attribution handle={handle && page ? page.handle : undefined} />}
      {!handle &&
        (user && account?.verified && account.secondFactor && games.data ? (
          <Studio key={String(review)} review={review} products={games.data.items} />
        ) : (
          <p>
            Creator applications require verified email and two-step sign-in.{' '}
            <Link className="lab-link" to={user ? '/account' : '/signin?next=/creators'}>
              Account access
            </Link>
          </p>
        ))}
    </div>
  )
}
