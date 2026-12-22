import { google, type Config } from './security'
import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { ArrowRight, Check, ChevronRight, CircleAlert, CircleCheck, Copy, CreditCard, FlaskConical, Globe2, KeyRound, LockKeyhole, ShieldCheck, ShoppingBag, Trash2 } from 'lucide-react'
import { Link, Navigate, useLocation, useNavigate, useParams } from 'react-router-dom'
import { BackLink, Breadcrumb, Empty, Loading, PageHead, PlatformIcon, Problem } from './components'
import { ApiError, checkoutID, date, describe, money, post, regionNames, useResource, type Cart, type Order, type Platform, type Quote, type Region, type User } from './data'
import { useStore } from './state'

function signedInPath(path: string) { return `/signin?next=${encodeURIComponent(path)}` }

function PurchaseSteps({ step }: { step: 'Cart' | 'Payment' | 'Keys' }) {
  const steps = ['Cart', 'Payment', 'Keys'] as const
  return <ol className="purchase-steps" aria-label="Purchase progress">
    {steps.map((label, index) => <li key={label} aria-current={label === step ? 'step' : undefined}>
      <span>{index < steps.indexOf(step) ? <Check size={14} /> : index + 1}</span>{label}
      {index < 2 && <ChevronRight className="step-arrow" size={14} />}
    </li>)}
  </ol>
}

function OrderTotal({ cart, children }: { cart: Cart; children?: ReactNode }) {
  return <aside className="panel order-summary">
    <h2>Order summary</h2>
    <dl><div><dt>Items</dt><dd>{money(cart.baseCents)}</dd></div>
      <div><dt>Service fees</dt><dd>{money(cart.feeCents)}</dd></div>
      <div className="summary-total"><dt>Total</dt><dd>{money(cart.totalCents)}</dd></div></dl>
    <p className="price-scope-note">Total includes listed fees. Tax calculation is not configured for this demo.</p>
    {children}
  </aside>
}

function CartLines({ value, editable }: { value: Cart; editable?: boolean }) {
  const { remove } = useStore()
  return <div className="cart-lines">
    {value.lines.map(line => {
      const offer = line.offer
      return <article className="cart-line panel" key={line.id}>
        {offer ? <img src={offer.image} alt="" width="68" height="75" /> : <span className="missing-cover"><ShoppingBag /></span>}
        <div className="cart-line-copy">
          {offer ? <><h2><Link to={`/game/${offer.productSlug}`}>{offer.title}</Link></h2>
            <p><PlatformIcon platform={offer.platform} size={14} /> {offer.platform} <span>·</span> {regionNames[offer.region]}</p>
            <p>Sold by {offer.seller}</p></> : <h2>Unavailable offer</h2>}
          {line.issue && <p className="caution" role="status">{line.issue}</p>}
        </div>
        {offer && <strong>{money(offer.totalCents)}</strong>}
        {editable && <button className="icon-button" aria-label={`Remove ${offer?.title ?? 'offer'} from cart`} onClick={() => remove(line.id)}><Trash2 size={18} /></button>}
      </article>
    })}
  </div>
}

export function CartPage() {
  const { cart, region, user } = useStore()
  const request = JSON.stringify({ offerIds: cart, region })
  const [refetch, retry] = useState(0)
  const [result, setResult] = useState<{ key: string; value?: Cart; error?: string }>()
  const key = request + refetch
  useEffect(() => {
    if (JSON.parse(request).offerIds.length === 0) return
    const controller = new AbortController()
    post<Cart>('/api/cart', JSON.parse(request), undefined, controller.signal).then(
      value => setResult({ key, value }),
      error => { if (!controller.signal.aborted) setResult({ key, error: describe(error) }) },
    )
    return () => controller.abort()
  }, [request, key])
  const active = result?.key === key ? result : undefined
  return <div className="wrap page narrow-page">
    <Breadcrumb><span>Cart</span></Breadcrumb>
    <PageHead title="Your cart" subtitle="Review the seller, activation region and full price of each key."><PurchaseSteps step="Cart" /></PageHead>
    {!cart.length ? <Empty icon="bag" title="Your cart is empty" text="Compare offers in the store to find a key for your region."
      action={<Link className="button primary" to="/store">Browse games <ArrowRight size={17} /></Link>} /> :
      active?.error ? <Problem retry={() => retry(value => value + 1)}>{active.error}</Problem> :
      active?.value ? <div className="purchase-layout">
        <CartLines value={active.value} editable />
        <OrderTotal cart={active.value}>
          {active.value.ready
            ? <Link className="button primary full" to={user === null ? signedInPath('/checkout') : '/checkout'}>Continue to checkout <ArrowRight size={18} /></Link>
            : <p className="caution">Remove unavailable offers or update your region to continue.</p>}
          <span className="summary-note"><Globe2 size={16} /> Activating in {regionNames[region]}</span>
        </OrderTotal>
      </div> : <Loading label="Checking your offers…" />}
  </div>
}

export function SignInPage() {
  const { user, setUser, sessionError } = useStore()
  const location = useLocation()
  const navigate = useNavigate()
  const next = new URLSearchParams(location.search).get('next')
  const target = ['/cart','/insights','/merchant','/seller-cases','/creators','/wishlist','/account','/support','/sell','/checkout','/payments'].includes(next ?? '') || next === '/orders' || /^\/orders\/[0-9a-f]{24}$/.test(next ?? '') ? next! : '/orders'
  const settings = useResource<Config>('/api/config')
  const config = settings.data
  const stateParam=new URLSearchParams(location.search).get('google')
  const googleOnly = config?.providerDemo || config?.hostedLab
  const googleState=googleOnly && stateParam==='mfa' ? null : stateParam
  const [factor,setFactor]=useState(false)
  const register = location.pathname === '/register'
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function signIn(mode: 'demo' | 'register' | 'login' | 'second-factor', payload: Record<string, FormDataEntryValue | null>) {
    if (busy) return
    setBusy(true); setError('')
    try {
      const result = await post<{ user: User }>(`/api/auth/${mode}`, payload)
      setUser(result.user)
      navigate(target, { replace: true })
    } catch (issue) { if(issue instanceof ApiError && issue.code==='factor_required')setFactor(true);setError(describe(issue)) }
    finally { setBusy(false) }
  }
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    if(googleState==='mfa')void signIn('second-factor',{code:form.get('code')})
    else void signIn(register ? 'register' : 'login', { email: form.get('email'), password: form.get('password'),code:form.get('code')??'' })
  }
  if (user) return <Navigate to={target} replace />
  if (settings.loading || user === undefined) return <div className="wrap page"><Loading label="Checking sign-in options…" /></div>
  if (settings.error) return <div className="wrap page"><Problem retry={settings.retry}>{settings.error}</Problem></div>
  return <div className="wrap page auth-page">
    <BackLink to={target === '/checkout' ? '/cart' : '/store'}>{target === '/checkout' ? 'Back to cart' : 'Back to store'}</BackLink>
    <div className="auth-panel panel">
      <span className="empty-icon"><LockKeyhole size={25} /></span>
      <h1>{register ? 'Create account' : 'Sign in'}</h1>
      <p>{target === '/checkout' ? 'Sign in to complete your purchase and keep your keys in one place.' : 'Access your orders and digital game keys.'}</p>
      {config?.google && googleState !== 'mfa' && <>
        <button type="button" className="button secondary full provider-start" disabled={busy} onClick={()=>{
          setError('')
          setBusy(true)
          void google(undefined, target).catch(e=>{setError(describe(e));setBusy(false)})
        }}>
          <ShieldCheck size={18}/>{register ? 'Sign up with Google' : 'Sign in with Google'}{config.providerDemo ? ' · Demo' : ''}
        </button>
        {config.providerDemo && <p className="provider-note">Try a test identity for this browser. No Google account, password or card needed.</p>}
        {config.hostedLab && !config.providerDemo && <p className="provider-note">Google will share your verified email address and account ID. The lab stores them until it sleeps or restarts. Use a test account.</p>}
        {!googleOnly && <div className="demo-divider"><span />Or use email<span /></div>}
      </>}
      {sessionError && <p className="caution">The session could not be verified. You can try signing in again.</p>}
      {config?.hostedLab && !config.google && <p className="caution">Google sign-in is awaiting setup. <Link to="/setup">Check provider status</Link></p>}
      {googleOnly ?
        <>{googleState === 'failed' && <Problem>{config?.providerDemo ? 'Sign-in canceled or expired. No account was opened.' : 'Google sign-in could not be completed. Retry or check the provider settings.'}</Problem>}
          {googleState === 'link' && <Problem>This email is linked to a different identity. Use the original Google account.</Problem>}
          {error && <Problem>{error}</Problem>}</> :
        <form className="auth-form" onSubmit={submit} key={location.pathname}>
        {googleState==='failed' && <Problem>Google sign-in expired or failed. Try again.</Problem>}
        {googleState==='link' && <Problem>Sign in with your password first, then link Google in Account security.</Problem>}
        {googleState!=='mfa' && <><label>Email<input name="email" type="email" autoComplete="email" maxLength={254} required placeholder="you@example.test" /></label>
        <label>Password<input name="password" type="password" minLength={register ? 10 : 1} maxLength={72}
          autoComplete={register ? 'new-password' : 'current-password'} required placeholder={register ? 'At least 10 characters' : 'Your password'} /></label></>}
        {(factor&&!register || googleState==='mfa') && <label>Authenticator or recovery code<input required name="code" autoComplete="one-time-code" maxLength={20}/></label>}
        {error && <Problem>{error}</Problem>}
        <button className="button primary full" disabled={busy} type="submit">{busy ? 'Working…' : register ? 'Create account' : 'Sign in'} <ArrowRight size={17} /></button>
      </form>}
      {config?.email && !register && <p className="auth-switch"><Link to="/recover">Forgot password?</Link></p>}
      <p className="auth-switch">{register ? 'Already have an account?' : 'New to Checkpoint?'}{' '}
        <Link to={`${register ? '/signin' : '/register'}${location.search}`} onClick={() => setError('')}>{register ? 'Sign in' : 'Create an account'}</Link>
      </p>
      {!googleOnly && <><div className="demo-divider"><span />Reviewer access<span /></div>
      <button className="button secondary full" disabled={busy} onClick={() => void signIn('demo', {})}><FlaskConical size={17} /> Continue with a demo account</button></>}
    </div>
  </div>
}

type Payment = 'approve' | 'decline'
interface Attempt { token: string; key: string; payment: Payment; owner: string; cartId?: string; region?: Region }
const recoveryKey = 'checkpoint-payment-attempt'
function getAttempt(owner: string): Attempt | null {
  try {
    const raw = sessionStorage.getItem(`${recoveryKey}:${owner}`) ?? sessionStorage.getItem(recoveryKey)
    const value = raw ? JSON.parse(raw) as Attempt : null
    return value?.owner === owner && typeof value.token === 'string' && typeof value.key === 'string' ? value : null
  } catch { return null }
}
function rememberAttempt(owner: string, attempt: Attempt | null) {
  try {
    const key = `${recoveryKey}:${owner}`
    if (attempt) sessionStorage.setItem(key, JSON.stringify(attempt))
    else sessionStorage.removeItem(key)
    const legacy = sessionStorage.getItem(recoveryKey)
    if (legacy && JSON.parse(legacy)?.owner === owner) sessionStorage.removeItem(recoveryKey)
  } catch { /* the attempt remains in memory */ }
}

export function CheckoutPage() {
  const { user } = useStore()
  if (user === undefined) return <div className="wrap page"><Loading label="Checking your session…" /></div>
  if (!user) return <Navigate to={signedInPath('/checkout')} replace />
  return <Checkout key={user.id} owner={user.id} />
}

function Checkout({ owner }: { owner: string }) {
  const settings=useResource<Config>('/api/config')
  const config=settings.data
  const { cart, cartId, region, removePurchased, setUser, notify } = useStore()
  const navigate = useNavigate()
  const request = cart.length && cartId ? JSON.stringify({ offerIds: cart, region, cartId }) : null
  const [reload, retry] = useState(0)
  const [price, setPrice] = useState<{ key: string; quote?: Quote; error?: string }>()
  const [saved, setRecovery] = useState<Attempt | null>(() => getAttempt(owner))
  const recovery=config?.stripe ? null : saved
  const [payment, setPayment] = useState<Payment>('approve')
  const [failure, setFailure] = useState<{ message: string; code?: string }>()
  const [pending, setPending] = useState(false)
  const inFlight = useRef(false)
  const key = `${request ?? ''}|${reload}`
  useEffect(() => {
    if (recovery || !request) return
    const controller = new AbortController()
    post<Quote>('/api/checkout/quote', JSON.parse(request), undefined, controller.signal).then(
      quote => setPrice({ key, quote }),
      error => {
        if (controller.signal.aborted) return
        if (error instanceof ApiError && error.code === 'sign_in_required') { setUser(null); return }
        setPrice({ key, error: describe(error) })
      },
    )
    return () => controller.abort()
  }, [request, key, recovery, setUser])

  const state = price?.key === key ? price : undefined
  const quote = state?.quote
  const buttonTitle = config?.providerDemo ? 'Continue to Stripe demo' : config?.stripe ? 'Continue to Stripe test checkout' : payment === 'decline' ? 'Run declined payment' : quote ? `Pay ${money(quote.cart.totalCents)} in demo` : 'Pay in demo'
  async function pay() {
    if (inFlight.current || (!quote && !recovery)) return
    if (config?.stripe && quote) {
      inFlight.current=true;setPending(true);setFailure(undefined)
      try {
        const res=await post<{url:string}>('/api/stripe/checkout',{token:quote.token})
        window.location.assign(res.url)
      } catch(e) {setFailure({message:describe(e),code:e instanceof ApiError?e.code:undefined})}
      finally {inFlight.current=false;setPending(false)}
      return
    }
    const attempt = recovery ?? { token: quote!.token, payment, key: checkoutID(), owner, cartId: cartId ?? undefined, region }
    inFlight.current = true
    rememberAttempt(owner, attempt)
    setPending(true)
    setFailure(undefined)
    try {
      const receipt = await post<Order>(
        '/api/checkout/commit', { token: attempt.token, payment: attempt.payment },
        { 'Idempotency-Key': attempt.key }, AbortSignal.timeout(15_000),
      )
      rememberAttempt(owner, null)
      removePurchased(receipt.items.map(item => item.offerId), attempt.cartId)
      if (attempt.region && receipt.region !== attempt.region) {
        notify(`This cart was already paid for ${regionNames[receipt.region]}.`)
      }
      navigate(`/orders/${receipt.id}`, { replace: true, state: { purchased: true } })
    } catch (error) {
      const code = error instanceof ApiError ? error.code : undefined
      if (code === 'sign_in_required' || code === 'quote_owner_mismatch') {
        setUser(null)
        return
      }
      const resolved = ['payment_declined', 'cart_changed', 'quote_expired', 'quote_used', 'idempotency_conflict', 'invalid_request'].includes(code ?? '')
      if (resolved) { rememberAttempt(owner, null); setRecovery(null) }
      else { setRecovery(attempt) }
      setFailure({ message: describe(error), code: recovery && code === 'quote_expired' ? undefined : code })
      if (resolved && recovery) retry(value => value + 1)
    } finally { inFlight.current = false; setPending(false) }
  }
  if (settings.error) return <Problem retry={settings.retry}>{settings.error}</Problem>
  if (!config) return <Loading label="Checking payment options…" />
  const mixed = config.stripe && config.merchant==='seller' && new Set(quote?.cart.lines.map(l=>l.offer?.seller)).size>1
  const stale = failure?.code === 'cart_changed' || failure?.code === 'quote_expired' || failure?.code === 'quote_used'
  return <div className="wrap page narrow-page">
    <Breadcrumb><Link to="/cart">Cart</Link><span>/</span><span>Checkout</span></Breadcrumb>
    <PageHead title="Checkout" subtitle="Confirm your total and run the test payment."><PurchaseSteps step="Payment" /></PageHead>
    {recovery ? <div className="panel payment-panel recover">
      <h2>Finish your previous payment attempt</h2>
      <p>Retry the same request to recover your order if it already completed.</p>
      {failure && <Problem>{failure.message}</Problem>}
      <button className="button primary" onClick={() => void pay()} disabled={pending}>{pending ? 'Checking…' : 'Recover payment'}</button>
    </div> : !cart.length ? <Empty icon="bag" title="Your cart is empty" text="Choose an offer before checking out."
      action={<Link className="button primary" to="/store">Browse games <ArrowRight size={17} /></Link>} /> :
      state?.error ? <><Problem retry={() => retry(value => value + 1)}>{state.error}</Problem><BackLink to="/cart">Review cart</BackLink></> :
      !quote ? <Loading label="Preparing your price quote…" /> : <div className="purchase-layout">
      <div className="checkout-main">
        <CartLines value={quote.cart} />
        <section className="panel payment-panel" aria-labelledby="payment-title">
          <div className="payment-title"><CreditCard size={22} /><h2 id="payment-title">Test payment</h2></div>
          {config.providerDemo ? <>
            <p>Stripe Checkout demo · We reserve stock and test delivery with a signed event. No card or money is involved.</p>
            <div className="work-actions"><Link to="/payments" className="back-link">Pending demo payments</Link></div>
          </> : config.stripe ? <><p>Stripe sandbox · {config.merchant==='seller'?'One seller per payment. Split mixed carts before continuing.':'Platform checkout.'} Use only test payment details. Orders contain synthetic keys.</p>
          <div className="work-actions">{mixed&&<Link to="/cart" className="back-link">Return to cart to keep one seller</Link>}<Link to="/payments" className="back-link">Pending payments</Link>{!config.hostedLab && <Link to="/account" className="back-link">Verify your email</Link>}</div></> : <><p>Run a simulated payment. A successful test delivers a synthetic game key.</p>
          <label>Payment scenario<select value={payment} onChange={event => {
            setPayment(event.target.value as Payment)
            if (!stale) setFailure(undefined)
          }} disabled={pending}>
            <option value="approve">Approve payment</option><option value="decline">Decline payment</option>
          </select></label></>}
          {failure && <Problem>{failure.message}</Problem>}
          {failure?.code === 'quote_used' ? <Link to="/orders" className="back-link">Open order history</Link> : stale && <div className="checkout-recovery">
            <button className="button secondary small" onClick={() => { setFailure(undefined); retry(value => value + 1) }}>Get a new quote</button>
            <Link to="/cart" className="back-link">Review cart</Link>
          </div>}
        </section>
      </div>
      <OrderTotal cart={quote.cart}>
        <button className="button primary full" disabled={mixed || pending || stale} onClick={() => void pay()}>
          {pending ? 'Processing…' : buttonTitle} <LockKeyhole size={16} />
        </button>
        <span className="summary-note"><Globe2 size={16} /> Activating in {regionNames[region]}</span>
      </OrderTotal>
    </div>}
  </div>
}

function SignedIn({ children }: { children: ReactNode }) {
  const { user } = useStore()
  const { pathname } = useLocation()
  if (user === undefined) return <div className="wrap page"><Loading label="Checking your session…" /></div>
  return user ? children : <Navigate to={signedInPath(pathname)} replace />
}

function History() {
  const { user, logout, notify } = useStore()
  const result = useResource<{ items: Order[] }>('/api/orders')
  async function signOut() {
    try {
      await logout()
      window.location.replace('/')
    } catch (error) { notify(describe(error)) }
  }
  return <div className="wrap page narrow-page">
    <Breadcrumb><span>Orders</span></Breadcrumb>
    <PageHead title="Order history" subtitle={user?.email}>
      <div className="work-actions"><Link className="button secondary" to="/account">Account security</Link><Link className="button secondary" to="/payments">Payments</Link><Link className="button secondary" to="/support">Support</Link><button className="button secondary" onClick={() => void signOut()}>Sign out</button></div>
    </PageHead>
    {result.error ? <Problem retry={result.retry}>{result.error}</Problem> : result.loading ? <Loading label="Loading your orders…" /> :
      !result.data?.items.length ? <Empty title="No orders yet" text="Completed purchases and their keys will appear here."
        icon="orders" action={<Link to="/store" className="button primary">Browse games <ArrowRight size={17} /></Link>} /> :
        <div className="history-list">{result.data.items.map(order => <Link className="panel history-row" key={order.id} to={`/orders/${order.id}`}>
          <span className="empty-icon"><KeyRound size={22} /></span>
          <div><strong>{order.items.map(item => item.title).join(', ')}</strong><small>{date(order.createdAt)} · {order.items.length} {order.items.length === 1 ? 'key' : 'keys'}</small></div>
          <strong>{money(order.totalCents)}</strong><ArrowRight size={19} />
        </Link>)}</div>}
  </div>
}

const activationGuides: Record<Platform, string> = {
  Steam: 'https://help.steampowered.com/en/faqs/view/2A12-9D79-C3D7-F870',
  Xbox: 'https://www.xbox.com/en-US/redeem',
  PlayStation: 'https://www.playstation.com/en-us/support/store/redeem-ps-store-voucher-code/',
}

function passportStatus(status: string) {
  if (status === 'verified') return 'Verified'
  if (status === 'pending') return 'Pending review'
  if (status === 'rejected') return 'Review rejected'
  return 'Not recorded'
}

function KeyPassport({ item }: { item: Order['items'][number] }) {
  const passport = item.passport
  return <details className="panel key-passport">
    <summary><ShieldCheck size={17} /> Key Passport <span>Source and fulfillment record</span></summary>
    <dl>
      <div><dt>Seller verification</dt><dd>{passportStatus(passport.sellerVerification)}{passport.sellerVerifiedAt ? ` · ${date(passport.sellerVerifiedAt)}` : ''}</dd></div>
      <div><dt>Supplier provenance</dt><dd>{passportStatus(passport.supplierProvenance)}{passport.provenanceReviewedAt ? ` · ${date(passport.provenanceReviewedAt)}` : ''}</dd></div>
      {passport.supplierName && <div><dt>Supplier</dt><dd>{passport.supplierName}</dd></div>}
      <div><dt>Platform</dt><dd>{passport.platform}</dd></div>
      <div><dt>Activation region</dt><dd>{regionNames[passport.productRegion]}</dd></div>
      <div><dt>Inventory batch</dt><dd>{passport.inventoryBatch ?? 'Not recorded'}</dd></div>
      <div><dt>Delivery</dt><dd>{passport.deliveryStatus === 'delivered' && passport.deliveredAt ? `Delivered · ${date(passport.deliveredAt)}` : 'Not delivered'}</dd></div>
    </dl>
    <p><CircleAlert size={14} /> Missing records mean the information has not been submitted or recorded. This passport does not certify an unrecorded field.</p>
  </details>
}

function Receipt() {
  const { id } = useParams()
  const location = useLocation()
  const { notify } = useStore()
  const result = useResource<Order>(`/api/orders/${encodeURIComponent(id ?? '')}`)
  const order = result.data
  async function copy(value: string) {
    try { await navigator.clipboard.writeText(value); notify('Demo key copied.') } catch { notify('Select the key text to copy it.') }
  }
  return <div className="wrap page narrow-page">
    <Breadcrumb><Link to="/orders">Orders</Link><span>/</span><span>Keys</span></Breadcrumb>
    <PageHead title={location.state?.purchased ? 'Payment complete' : 'Your game keys'}
      subtitle={order ? `Order ${order.id.slice(0, 8).toUpperCase()} · ${date(order.createdAt)} · ${money(order.totalCents)}` : undefined}>
      <PurchaseSteps step="Keys" />
    </PageHead>
    {result.error ? <Problem retry={result.retry}>{result.error}</Problem> :
      !order ? <Loading label="Loading your keys…" /> :
        <div className="receipt-list">
          {order.paymentMode && <section className="panel work-card"><h2>Stripe test receipt</h2>
          <p>Payment to {order.merchant || (order.paymentMode==='seller' ? order.items[0]?.seller : 'Checkpoint')} · {order.paymentMode==='seller'?'Seller charge':'Platform charge'}</p>
          <p>Sandbox only. No money was collected. Tax calculation is disabled.</p></section>}
          {order.items.map(item => <article className="panel key-card" key={item.offerId}>
            <img src={item.image} alt="" width="81" height="90" />
            <div className="key-body">
              <h2>{item.title}</h2><p>{item.platform} · {regionNames[item.region]} · {item.seller}</p>
              <div className="key-value"><code>{item.key}</code><button className="button secondary small" onClick={() => void copy(item.key)}><Copy size={16} /> Copy</button></div>
              <KeyPassport item={item} />
            </div>
            <span className="delivered"><CircleCheck size={16} /> Delivered</span>
          </article>)}
          <details className="panel redemption-guides">
            <summary><KeyRound size={17} /> Activation guides</summary>
            <p>The keys above are synthetic. Use these official guides for retail keys.</p>
            <ul>{[...new Set(order.items.map(item => item.platform))].map(platform =>
              <li key={platform}><a href={activationGuides[platform]} target="_blank" rel="noreferrer">{platform} activation guide</a></li>)}</ul>
          </details>
          <Link className="back-link" to={'/support?order='+order.id+'&topic=activation'}>Report an issue or request a refund</Link>
          <BackLink to="/orders">Back to order history</BackLink>
        </div>}
  </div>
}

export const OrdersPage = () => <SignedIn><History /></SignedIn>
export const OrderPage = () => <SignedIn><Receipt /></SignedIn>
