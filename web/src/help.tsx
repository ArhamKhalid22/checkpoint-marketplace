import { useMemo, useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { Bot, Search, Send, X } from 'lucide-react'
import { post, type ApiError } from './data'
import { PageHead } from './components'

type Language = 'en' | 'lt'
type Article = { category: string; question: string; answer: string }
const articles: Record<Language, Article[]> = {
  en: [
    { category: 'Accounts', question: 'How do I create an account?', answer: 'Use the email and password registration form. Google sign-in, email verification, and password reset are not configured in this demonstration.' },
    { category: 'Accounts', question: 'Is my account protected?', answer: 'Passwords are hashed and sessions use HTTP-only cookies. This demo does not yet provide two-factor authentication, passkeys, login history, or device/session management.' },
    { category: 'Payments', question: 'Are payments real?', answer: 'No. Checkout is simulated for demonstration only. Do not enter payment details. No real card payment is accepted.' },
    { category: 'Orders and delivery', question: 'Where can I find a purchased key?', answer: 'After a successful simulated checkout, the synthetic demo key appears on the order page. It does not grant a real game entitlement.' },
    { category: 'Orders and delivery', question: 'Why is my payment pending or failed?', answer: 'This demo has no payment processor. Checkout only runs a simulated approval or decline scenario.' },
    { category: 'Compatibility', question: 'How do region restrictions work?', answer: 'The demo uses broad activation-region labels. It does not validate your country or gaming account region against authoritative product-specific rules. Check each product before relying on compatibility.' },
    { category: 'Pricing and refunds', question: 'Does the displayed price include tax?', answer: 'The displayed total includes listed marketplace fees. Tax calculation is not configured, so the displayed price is not represented as tax-inclusive.' },
    { category: 'Pricing and refunds', question: 'Can I request a refund?', answer: 'A refund policy and real payment/refund process have not been configured for this demonstration. No refund promise is made here.' },
    { category: 'Selling', question: 'How can I become a seller?', answer: 'Seller registration, seller verification, and payouts are not available in this demonstration.' },
    { category: 'Support', question: 'How do I contact support?', answer: 'A support email address and human support ticket system have not been configured yet. Please do not share passwords, card information, or product keys in the assistant.' },
  ],
  lt: [
    { category: 'Paskyra', question: 'Kaip susikurti paskyrą?', answer: 'Naudokite registracijos formą su el. paštu ir slaptažodžiu. Prisijungimas per „Google“, el. pašto patvirtinimas ir slaptažodžio atkūrimas šioje demonstracinėje versijoje nesukonfigūruoti.' },
    { category: 'Paskyra', question: 'Ar mano paskyra apsaugota?', answer: 'Slaptažodžiai saugomi maišos pavidalu, o sesijoms naudojami HTTP-only slapukai. Dviejų veiksnių autentifikavimas, prieigos raktai ir prisijungimų istorija dar neįdiegti.' },
    { category: 'Mokėjimai', question: 'Ar mokėjimai tikri?', answer: 'Ne. Atsiskaitymas tik imituojamas demonstravimo tikslais. Neįveskite mokėjimo duomenų. Tikri mokėjimai kortele nepriimami.' },
    { category: 'Užsakymai ir pristatymas', question: 'Kur rasti įsigytą raktą?', answer: 'Po sėkmingo imituoto atsiskaitymo sintetinis demonstracinis raktas rodomas užsakymo puslapyje. Jis nesuteikia tikros žaidimo prieigos.' },
    { category: 'Suderinamumas', question: 'Kaip veikia regionų apribojimai?', answer: 'Demonstracijoje naudojamos bendros aktyvavimo regionų žymos. Ji netikrina jūsų šalies ar žaidimų paskyros regiono pagal konkretaus produkto taisykles.' },
    { category: 'Kainos ir grąžinimas', question: 'Ar į kainą įtraukti mokesčiai?', answer: 'Rodoma suma apima nurodytus prekyvietės mokesčius. Mokesčių skaičiavimas nesukonfigūruotas, todėl suma nelaikoma galutine su mokesčiais.' },
    { category: 'Kainos ir grąžinimas', question: 'Ar galiu prašyti grąžinti pinigus?', answer: 'Šiai demonstracijai nėra sukonfigūruota grąžinimo politika ar tikras mokėjimų grąžinimo procesas. Grąžinimas nėra pažadamas.' },
    { category: 'Pardavėjai', question: 'Kaip tapti pardavėju?', answer: 'Pardavėjų registracija, patvirtinimas ir išmokėjimai šioje demonstracijoje neprieinami.' },
    { category: 'Pagalba', question: 'Kaip susisiekti su pagalba?', answer: 'Pagalbos el. paštas ir užklausų sistema dar nesukonfigūruoti. Nesidalykite slaptažodžiais, mokėjimo kortelių informacija ar produkto raktais pokalbyje.' },
  ],
}

export function HelpPage() {
  const [language, setLanguage] = useState<Language>('en')
  const [query, setQuery] = useState('')
  const items = articles[language]
  const filtered = useMemo(() => {
    const term = query.trim().toLocaleLowerCase()
    return items.filter(item => !term || `${item.category} ${item.question} ${item.answer}`.toLocaleLowerCase().includes(term))
  }, [items, query])
  const groups = [...new Set(filtered.map(item => item.category))]
  return <div className="wrap page help-page">
    <PageHead title={language === 'en' ? 'Help center' : 'Pagalbos centras'} subtitle={language === 'en' ? 'Clear answers about this demonstration.' : 'Aiškūs atsakymai apie šią demonstraciją.'}>
      <div className="language-switch" aria-label="Language"><button className={language === 'en' ? 'selected' : ''} onClick={() => setLanguage('en')}>EN</button><button className={language === 'lt' ? 'selected' : ''} onClick={() => setLanguage('lt')}>LT</button></div>
    </PageHead>
    <div className="help-notice"><strong>{language === 'en' ? 'Demonstration only' : 'Tik demonstracija'}</strong><span>{language === 'en' ? 'Payments and delivered keys are simulated. No live seller or refund service is available.' : 'Mokėjimai ir pristatomi raktai imituojami. Tikrų pardavėjų ar pinigų grąžinimo paslaugos nėra.'}</span></div>
    <label className="help-search"><Search size={18} /><input value={query} onChange={event => setQuery(event.target.value)} placeholder={language === 'en' ? 'Search help articles' : 'Ieškoti pagalbos straipsnių'} /></label>
    {groups.length ? groups.map(group => <section key={group} className="help-section"><h2>{group}</h2><div className="help-list">{filtered.filter(item => item.category === group).map(item => <details className="help-article" key={item.question}><summary>{item.question}</summary><p>{item.answer}</p></details>)}</div></section>) : <p className="help-empty">{language === 'en' ? 'No matching articles. Try another search.' : 'Straipsnių nerasta. Pabandykite kitą paiešką.'}</p>}
    <p className="help-footnote">{language === 'en' ? 'Information describes the current assignment demo and may not apply to a future commercial service.' : 'Informacija apibūdina dabartinę demonstraciją ir gali netikti būsimai komercinei paslaugai.'}</p>
  </div>
}

type ChatMessage = { role: 'user' | 'assistant'; text: string }
export function SupportChat() {
  const [open, setOpen] = useState(false)
  const [language, setLanguage] = useState<Language>('en')
  const [message, setMessage] = useState('')
  const [pending, setPending] = useState(false)
  const [messages, setMessages] = useState<ChatMessage[]>([{ role: 'assistant', text: 'Hi, I’m Checkpoint’s AI shopping assistant. I can answer from the demo FAQ and current catalog. Please don’t share passwords, payment details, or product keys.' }])
  function chooseLanguage(next: Language) {
    setLanguage(next)
    setMessages(current => current.length === 1 && current[0].role === 'assistant' ? [{ role: 'assistant', text: next === 'en'
      ? 'Hi, I’m Checkpoint’s AI shopping assistant. I can answer from the demo FAQ and current catalog. Please don’t share passwords, payment details, or product keys.'
      : 'Sveiki, esu „Checkpoint“ DI apsipirkimo asistentas. Galiu atsakyti remdamasis demonstracijos DUK ir katalogu. Nesidalykite slaptažodžiais, mokėjimo duomenimis ar produkto raktais.' }] : current)
  }
  async function submit(event: FormEvent) {
    event.preventDefault()
    const question = message.trim()
    if (!question || pending || question.length > 500) return
    setMessages(current => [...current, { role: 'user', text: question }])
    setMessage(''); setPending(true)
    try {
      const result = await post<{ answer: string }>('/api/support/assistant', { message: question, language })
      setMessages(current => [...current, { role: 'assistant', text: result.answer }])
    } catch (error) {
      const err = error as ApiError
      const fallback = err?.code === 'assistant_unconfigured'
        ? language === 'en' ? 'AI replies are not configured yet. Please check the help center for current demo information.' : 'DI atsakymai dar nesukonfigūruoti. Dabartinę demonstracijos informaciją rasite pagalbos centre.'
        : language === 'en' ? 'I could not answer right now. Please try again later or check the help center.' : 'Dabar atsakyti nepavyko. Bandykite vėliau arba peržiūrėkite pagalbos centrą.'
      setMessages(current => [...current, { role: 'assistant', text: fallback }])
    } finally { setPending(false) }
  }
  return <>
    {open && <section className="chat-panel panel" aria-label="AI shopping assistant">
      <header><span><Bot size={19} /> {language === 'en' ? 'Checkpoint assistant' : 'Checkpoint pagalba'}</span><div className="chat-header-actions"><div className="language-switch chat-language" aria-label="Assistant language"><button className={language === 'en' ? 'selected' : ''} onClick={() => chooseLanguage('en')}>EN</button><button className={language === 'lt' ? 'selected' : ''} onClick={() => chooseLanguage('lt')}>LT</button></div><button aria-label="Close assistant" onClick={() => setOpen(false)}><X size={18} /></button></div></header>
      <p className="chat-disclaimer">{language === 'en' ? 'AI assistant · Demo information only · Don’t share secrets' : 'DI asistentas · Demonstracinė informacija · Nesidalykite slaptais duomenimis'}</p>
      <div className="chat-messages" aria-live="polite">{messages.map((item, index) => <p key={`${index}-${item.role}`} className={`chat-message ${item.role}`}>{item.text}</p>)}{pending && <p className="chat-message assistant">Thinking…</p>}</div>
      <form className="chat-form" onSubmit={event => void submit(event)}><input value={message} maxLength={500} onChange={event => setMessage(event.target.value)} placeholder={language === 'en' ? 'Ask about games or demo help…' : 'Klauskite apie žaidimus ar pagalbą…'} aria-label="Message assistant" disabled={pending} /><button className="button primary" type="submit" disabled={pending || !message.trim()} aria-label="Send question"><Send size={17} /></button></form>
      <Link className="chat-faq-link" to="/help" onClick={() => setOpen(false)}>Browse all FAQs</Link>
    </section>}
    <button className="chat-launcher" onClick={() => setOpen(value => !value)} aria-expanded={open} aria-label={open ? 'Close assistant' : 'Open AI shopping assistant'}>{open ? <X size={21} /> : <Bot size={22} />}<span>{open ? 'Close' : 'Ask us'}</span></button>
  </>
}
