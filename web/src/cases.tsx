import { useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { describe, post, useResource } from './data'
import { useStore } from './state'
import { PageHead, Problem, Loading } from './components'

type Msg = { at: number; outbound: boolean; body: string; seller?: string }
type Case = {
  escalated: number | null
  canUpload: boolean
  events: { state: string; at: number }[]
  images: { id: string; at: number }[]
  sellers: { name: string; id: string }[]
  messages: Msg[]
}
const stamp = (at: number) => new Date(at * 1000).toLocaleString()
function Messages({ messages }: { messages: Msg[] }) {
  return (
    <>
      {messages.map((m, i) => (
        <div className="thread-message" key={i}>
          <small>
            {m.outbound ? 'You' : 'Reply'} {m.seller && ' · ' + m.seller} · {stamp(m.at)}
          </small>
          {m.body}
        </div>
      ))}
    </>
  )
}
function MessageForm({
  id,
  sellers,
  refresh,
}: {
  id: string
  sellers?: Case['sellers']
  refresh: () => void
}) {
  const [busy, setBusy] = useState(false),
    [error, setError] = useState('')
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = e.currentTarget
    setBusy(true)
    setError('')
    try {
      await post('/api/cases/' + id, {
        action: sellers ? 'message' : 'reply',
        ...Object.fromEntries(new FormData(form)),
      })
      form.reset()
      refresh()
    } catch (err) {
      setError(describe(err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <form className="auth-form" onSubmit={submit}>
      {sellers && (
        <label>
          Send to seller
          <select name="seller">
            {sellers.map((s) => (
              <option value={s.id} key={s.id}>
                {s.name}
              </option>
            ))}
          </select>
        </label>
      )}
      <label>
        {sellers ? 'New message for seller' : 'Reply to buyer'}
        <textarea name="message" minLength={3} maxLength={1500} required />
      </label>
      <p>
        Only text sent here is shared with the other party and support. Never include a key, password or
        contact details.
      </p>
      {error && <Problem>{error}</Problem>}
      <button disabled={busy} className="button secondary">
        Send message
      </button>
    </form>
  )
}

export function Protection({
  id,
  staff,
  closed,
  refresh,
  hasOrder,
}: {
  id: string
  staff: boolean
  closed: boolean
  refresh: () => void
  hasOrder: boolean
}) {
  const [open, setOpen] = useState(false)
  const path = '/api/cases/' + id,
    scope = staff ? '?scope=staff' : ''
  const detail = useResource<Case>(open ? path + scope : null)
  const d = detail.data
  const [error, setError] = useState(''),
    [busy, setBusy] = useState(false)
  async function save(file?: File) {
    setBusy(true)
    setError('')
    try {
      if (file) {
        if (!file.size || file.size > 1048576 || !['image/png', 'image/jpeg'].includes(file.type))
          throw new Error('Choose a JPEG or PNG up to 1 MiB.')
        const image = await new Promise<string>((resolve, reject) => {
          const reader = new FileReader()
          reader.onload = () => resolve(String(reader.result).split(',')[1])
          reader.onerror = () => reject(new Error('Cannot read this file.'))
          reader.readAsDataURL(file)
        })
        await post(path, { action: 'upload', image })
        detail.retry()
      } else {
        await post(path, { action: 'escalate' })
        refresh()
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : describe(err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <details onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary className="lab-link">Case timeline and evidence</summary>
      {detail.loading && <Loading />}
      {detail.error && <Problem retry={detail.retry}>{detail.error}</Problem>}
      {d && (
        <div className="lab-case">
          <ol className="lab-samples">
            {d.events.map((v, i) => (
              <li key={i}>
                <strong>{v.state}</strong>
                <time>{stamp(v.at)}</time>
              </li>
            ))}
          </ol>
          <h3>Private evidence</h3>
          {d.images.map((img, i) => (
            <a key={img.id} className="lab-link" href={'/api/case-images/' + img.id + scope}>
              Download image {i + 1} · {stamp(img.at)}
            </a>
          ))}
          {!staff &&
            !closed &&
            d.images.length < 3 &&
            (d.canUpload ? (
              <label className="lab-upload">
                Test screenshots only · JPEG or PNG up to 1 MiB. Remove keys and personal information. Only
                you and support can access these.
                <input
                  type="file"
                  accept="image/png,image/jpeg"
                  disabled={busy}
                  onChange={(e) => {
                    const f = e.target.files?.[0]
                    if (f) void save(f)
                    e.target.value = ''
                  }}
                />
              </label>
            ) : (
              <p>Uploads require protected storage.</p>
            ))}
          {error && <Problem>{error}</Problem>}
          {hasOrder && (
            <>
              <h3>Seller conversation</h3>
              {staff ? (
                d.messages.map((m, i) => (
                  <p key={i}>
                    {stamp(m.at)} · {m.outbound ? 'Buyer' : m.seller} · {m.body}
                  </p>
                ))
              ) : (
                <Messages messages={d.messages} />
              )}
              {!staff &&
                !closed &&
                (d.sellers.length ? (
                  <MessageForm id={id} sellers={d.sellers} refresh={detail.retry} />
                ) : (
                  <p>No approved seller channel is available for this order. Support can still review it.</p>
                ))}
              {!staff && !closed && !d.escalated && (
                <button disabled={busy} className="button secondary" onClick={() => void save()}>
                  Request administrator review
                </button>
              )}
            </>
          )}
        </div>
      )}
    </details>
  )
}
export function SellerCases() {
  const { user } = useStore()
  const list = useResource<{ id: string; status: string; messages: Msg[] }[]>(
    user ? '/api/merchant/cases' : null,
  )
  return (
    <div className="wrap page workspace">
      <PageHead
        title="Buyer messages"
        subtitle="Only conversations started by a buyer on your orders appear here."
      >
        <Link className="lab-link" to="/merchant">
          Seller workspace
        </Link>
      </PageHead>
      {!user && (
        <Link className="lab-link" to="/signin?next=/seller-cases">
          Sign in
        </Link>
      )}
      {list.error && <Problem retry={list.retry}>{list.error}</Problem>}
      {list.loading && <Loading />}
      {list.data?.length === 0 && <p>No conversations yet.</p>}
      {list.data?.map((t) => (
        <section className="panel work-card" key={t.id}>
          <h2>
            Case {t.id.slice(0, 8)} · {t.status}
          </h2>
          <Messages messages={t.messages} />
          {t.status !== 'closed' && <MessageForm id={t.id} refresh={list.retry} />}
        </section>
      ))}
    </div>
  )
}
