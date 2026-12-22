import { useMemo, useEffect, useRef, useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { Bot, Search, Send, X } from 'lucide-react'
import { post, useResource, type ApiError } from './data'
import { useStore } from './state'
import { useConfig } from './security'
import { PageHead, Problem, Loading } from './components'

type Language = 'en' | 'lt'
type Article = { category: string; question: string; answer: string }
export function HelpPage() {
  const [language, setLanguage] = useState<Language>('en')
  const [query, setQuery] = useState('')
  const config = useConfig()
  const resource = useResource<Article[]>('/api/help?language=' + language)
  const items = resource.data ?? []
  const filtered = useMemo(() => {
    const term = query.trim().toLocaleLowerCase()
    return items.filter(
      (item) => !term || `${item.category} ${item.question} ${item.answer}`.toLocaleLowerCase().includes(term),
    )
  }, [items, query])
  const groups = [...new Set(filtered.map((item) => item.category))]
  if (resource.error) return <Problem retry={resource.retry}>{resource.error}</Problem>
  return (
    <div lang={language} className="wrap page help-page">
      <PageHead
        title={language === 'en' ? 'Help center' : 'Pagalbos centras'}
        subtitle={
          language === 'en'
            ? 'Clear answers about this demonstration.'
            : 'Aiškūs atsakymai apie šią demonstraciją.'
        }
      >
        <div className="language-switch" aria-label="Language">
          <button
            className={language === 'en' ? 'selected' : ''}
            onClick={() => {
              setLanguage('en')
              setQuery('')
            }}
          >
            EN
          </button>
          <button
            className={language === 'lt' ? 'selected' : ''}
            onClick={() => {
              setLanguage('lt')
              setQuery('')
            }}
          >
            LT
          </button>
        </div>
      </PageHead>
      <div className="help-notice">
        <strong>{language === 'en' ? 'Demonstration only' : 'Tik demonstracija'}</strong>
        <span>
          {language === 'en'
            ? 'Payments and delivered keys are simulated. Real purchases are disabled.'
            : 'Mokėjimai ir pristatomi raktai imituojami. Tikrų pardavėjų ar pinigų grąžinimo paslaugos nėra.'}
        </span>
      </div>
      <label className="help-search">
        <Search size={18} />
        <input
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          placeholder={language === 'en' ? 'Search help articles' : 'Ieškoti pagalbos straipsnių'}
        />
      </label>
      {resource.loading ? (
        <Loading />
      ) : groups.length ? (
        groups.map((group) => (
          <section key={group} className="help-section">
            <h2>{group}</h2>
            <div className="help-list">
              {filtered
                .filter((item) => item.category === group)
                .map((item) => (
                  <details className="help-article" key={item.question}>
                    <summary>{item.question}</summary>
                    <p>{item.answer}</p>
                  </details>
                ))}
            </div>
          </section>
        ))
      ) : (
        <p className="help-empty">
          {language === 'en'
            ? 'No matching articles. Try another search.'
            : 'Straipsnių nerasta. Pabandykite kitą paiešką.'}
        </p>
      )}
      <div className="work-actions">
        <Link to="/support" className="button secondary">
          {language === 'lt' ? 'Pateikti užklausą' : 'Open support requests'}
        </Link>
        {config?.supportEmail && <a href={'mailto:' + config.supportEmail}>{config.supportEmail}</a>}
      </div>
      <p className="help-footnote">
        {[config?.legalName || 'Checkpoint', 'Lithuania', config?.registration, config?.address, config?.vat]
          .filter(Boolean)
          .join(' · ')}
      </p>
      <p className="help-footnote">
        {language === 'en'
          ? 'Information describes the current assignment demo and may not apply to a future commercial service.'
          : 'Informacija apibūdina dabartinę demonstraciją ir gali netikti būsimai komercinei paslaugai.'}
      </p>
    </div>
  )
}

type ChatMessage = { role: 'user' | 'assistant'; text: string; source?: string }
export function SupportChat() {
  const config = useConfig()
  const { region, user } = useStore()
  const [ai, setAI] = useState(false)
  const log = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false)
  const [language, setLanguage] = useState<Language>('en')
  const [message, setMessage] = useState('')
  const [pending, setPending] = useState(false)
  const [messages, setMessages] = useState<ChatMessage[]>([])
  useEffect(() => {
    if (log.current) log.current.scrollTop = log.current.scrollHeight
  }, [messages, pending, open])
  useEffect(() => {
    setMessages([])
    setMessage('')
    setAI(false)
  }, [user?.id])
  function chooseLanguage(next: Language) {
    setLanguage(next)
  }
  async function submit(event: FormEvent) {
    event.preventDefault()
    const question = message.trim()
    if (!question || pending || question.length > 500) return
    setMessages((current) => [...current, { role: 'user', text: question }])
    setMessage('')
    setPending(true)
    try {
      const result = await post<{ answer: string; source: string }>('/api/support/assistant', {
        message: question,
        language,
        region,
        local: !ai,
      })
      setMessages((current) => [...current, { role: 'assistant', text: result.answer, source: result.source }])
    } catch (error) {
      const err = error as ApiError
      const fallback =
        err?.status === 400 || err?.status === 429
          ? err.message
          : err?.code === 'assistant_unconfigured'
            ? language === 'en'
              ? 'AI replies are not configured yet. Please check the help center for current demo information.'
              : 'DI atsakymai dar nesukonfigūruoti. Dabartinę demonstracijos informaciją rasite pagalbos centre.'
            : language === 'en'
              ? 'I could not answer right now. Please try again later or check the help center.'
              : 'Dabar atsakyti nepavyko. Bandykite vėliau arba peržiūrėkite pagalbos centrą.'
      setMessages((current) => [...current, { role: 'assistant', text: fallback }])
    } finally {
      setPending(false)
    }
  }
  return (
    <>
      {open && (
        <section className="chat-panel panel" aria-label="AI shopping assistant">
          <header>
            <span>
              <Bot size={19} /> {language === 'en' ? 'Checkpoint assistant' : 'Checkpoint pagalba'}
            </span>
            <div className="chat-header-actions">
              <div className="language-switch chat-language" aria-label="Assistant language">
                <button className={language === 'en' ? 'selected' : ''} onClick={() => chooseLanguage('en')}>
                  EN
                </button>
                <button className={language === 'lt' ? 'selected' : ''} onClick={() => chooseLanguage('lt')}>
                  LT
                </button>
              </div>
              <button aria-label="Close assistant" onClick={() => setOpen(false)}>
                <X size={18} />
              </button>
            </div>
          </header>
          <p className="chat-disclaimer">
            {language === 'en'
              ? 'FAQ & catalog · Test data only · Don’t share secrets'
              : 'DUK · Demonstracinė informacija · Nesidalykite slaptais duomenimis'}
          </p>
          {config?.ai && (
            <label className="chat-disclaimer">
              <input type="checkbox" checked={ai} disabled={pending} onChange={(e) => setAI(e.target.checked)} />
              {language === 'en'
                ? 'Use AI matching. Send this question to OpenAI.'
                : 'Naudoti DI. Siųsti šį klausimą „OpenAI“.'}
            </label>
          )}
          <div className="chat-messages" ref={log} aria-live="polite">
            <p className="chat-message assistant">
              {language === 'en'
                ? config?.ai
                  ? 'Search the FAQ or opt into AI matching.'
                  : 'AI replies are not configured yet. Ask about refunds, passwords or a game title for local answers.'
                : 'Ieškokite informacijos pagal žaidimo pavadinimą arba klausimą iš DUK.'}
            </p>
            {messages.map((item, index) => (
              <p key={`${index}-${item.role}`} className={`chat-message ${item.role}`}>
                {item.text}
                {item.source?.startsWith('game/') && (
                  <Link
                    className="chat-faq-link"
                    to={'/' + item.source + '?region=' + region}
                    onClick={() => setOpen(false)}
                  >
                    {language === 'en' ? 'View offers' : 'Pasiūlymai'}
                  </Link>
                )}
              </p>
            ))}
            {pending && <p className="chat-message assistant">Thinking…</p>}
          </div>
          <form className="chat-form" onSubmit={(event) => void submit(event)}>
            <input
              value={message}
              maxLength={500}
              onChange={(event) => setMessage(event.target.value)}
              placeholder={
                language === 'en' ? 'Ask about games or demo help…' : 'Klauskite apie žaidimus ar pagalbą…'
              }
              aria-label="Message assistant"
              disabled={pending}
            />
            <button
              className="button primary"
              type="submit"
              disabled={pending || message.trim().length < 2}
              aria-label="Send question"
            >
              <Send size={17} />
            </button>
          </form>
          <div className="work-actions">
            <Link className="chat-faq-link" to="/help" onClick={() => setOpen(false)}>
              {language === 'en' ? 'FAQs' : 'DUK'}
            </Link>
            <Link className="chat-faq-link" to="/support" onClick={() => setOpen(false)}>
              {language === 'en' ? 'Open a ticket' : 'Užklausa'}
            </Link>
            <button
              className="chat-faq-link"
              disabled={pending}
              onClick={() => {
                setMessages([])
                setMessage('')
              }}
            >
              {language === 'en' ? 'Clear chat' : 'Išvalyti'}
            </button>
          </div>
        </section>
      )}
      <button
        className="chat-launcher"
        onClick={() => setOpen((value) => !value)}
        aria-expanded={open}
        aria-label={open ? 'Close assistant' : 'Ask us · Open shopping assistant'}
      >
        {open ? <X size={21} /> : <Bot size={22} />}
        <span>{open ? 'Close' : 'Ask us'}</span>
      </button>
    </>
  )
}
