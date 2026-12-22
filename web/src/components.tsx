import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent, type ReactNode } from 'react'
import { Link, NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import {
  ArrowDown, ArrowLeft, ArrowRight, Check, ChevronDown, CircleAlert, Flame, Gamepad2, Globe2,
  Grid2X2, KeyRound, LayoutGrid, LoaderCircle, Monitor, Search, ShoppingBag, Tag, UserRound, X,
} from 'lucide-react'
import { catalogLink, money, productLink, regionNames, regions, useDebounce, useResource, type Platform, type Product, type Region } from './data'
import { useStore } from './state'

export function PlatformIcon({ platform, size = 16 }: { platform: Platform; size?: number }) {
  if (platform === 'Steam') return <Monitor size={size} aria-hidden />
  if (platform === 'Xbox') return <Gamepad2 size={size} aria-hidden />
  return <LayoutGrid size={size} aria-hidden />
}

export function Wordmark() {
  return <Link to="/" className="wordmark" aria-label="Checkpoint home">
    <img src="/mark.svg" width="36" height="36" alt="" />
    <span>CHECKPOINT<span className="wordmark-dot">.</span></span>
  </Link>
}

function SiteSearch() {
  const location = useLocation()
  const navigate = useNavigate()
  const { region } = useStore()
  const initial = new URLSearchParams(location.search).get('q') ?? ''
  const [value, setValue] = useState(initial)
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(-1)
  const field = useRef<HTMLInputElement>(null)
  const query = value.trim()
  const debounced = useDebounce(query)
  const url = open && debounced.length >= 2 && debounced === query
    ? `/api/products?${new URLSearchParams({ q: debounced, region })}` : null
  const suggestions = useResource<{ items: Product[] }>(url)
  const items = suggestions.data?.items.slice(0, 4) ?? []
  const visible = open && query.length >= 2

  useEffect(() => { setValue(initial); setOpen(false); setActive(-1) }, [location.key, initial])
  useEffect(() => {
    function focusShortcut(event: globalThis.KeyboardEvent) {
      if ((event.key === 'k' && (event.metaKey || event.ctrlKey)) ||
        (event.key === '/' && !['INPUT', 'TEXTAREA', 'SELECT'].includes((event.target as HTMLElement)?.tagName))) {
        event.preventDefault()
        field.current?.focus()
      }
    }
    window.addEventListener('keydown', focusShortcut)
    return () => window.removeEventListener('keydown', focusShortcut)
  }, [])

  function submit(event: FormEvent) {
    event.preventDefault()
    if (active >= 0 && items[active]) navigate(`/game/${items[active].slug}`)
    else navigate(catalogLink({ q: query }))
    setOpen(false)
    field.current?.blur()
  }
  function keyboard(event: KeyboardEvent<HTMLInputElement>) {
    if (event.key === 'Escape') { setOpen(false); setActive(-1) }
    if (!items.length) return
    if (event.key === 'ArrowDown') { event.preventDefault(); setActive(index => (index + 1) % items.length) }
    if (event.key === 'ArrowUp') { event.preventDefault(); setActive(index => index <= 0 ? items.length - 1 : index - 1) }
  }
  return <form className="site-search" role="search" onSubmit={submit}
    onBlur={event => { if (!event.currentTarget.contains(event.relatedTarget)) setOpen(false) }}>
    <Search size={19} aria-hidden />
    <input ref={field} type="search" value={value} maxLength={80} aria-label="Search games" role="combobox"
      aria-autocomplete="list" aria-expanded={visible} aria-controls={visible ? 'search-suggestions' : undefined}
      aria-activedescendant={visible && items[active] ? `suggestion-${items[active].slug}` : undefined}
      onFocus={() => setOpen(true)} onKeyDown={keyboard}
      onChange={event => { setValue(event.target.value); setOpen(true); setActive(-1) }}
      placeholder="Search for a game…" />
    {value ? <button className="search-clear" type="button" aria-label="Clear search"
      onClick={() => { setValue(''); setActive(-1); field.current?.focus() }}><X size={15} /></button> : <kbd>/</kbd>}
    {visible && <div className="search-popup">
      <ul id="search-suggestions" role="listbox" aria-label="Suggested games">
        {items.map((item, index) => <li key={item.slug} id={`suggestion-${item.slug}`}
          role="option" aria-selected={active === index}>
          <Link to={`/game/${item.slug}`} tabIndex={-1} onMouseMove={() => setActive(index)}
            onMouseDown={event => event.preventDefault()} onClick={() => setOpen(false)}>
            <img src={item.image} alt="" /><span>{item.title}<small>{item.platform}</small></span>
            {item.priceCents !== null && <strong>{money(item.priceCents)}<small>listed fees included</small></strong>}
          </Link>
        </li>)}
      </ul>
      <Link to={catalogLink({ q: query })} className="search-all" onClick={() => setOpen(false)}>
        See all results <ArrowRight size={16} />
      </Link>
    </div>}
  </form>
}

function WatchLink() {
  const { user } = useStore()
  const location = useLocation()
  const [rev, update] = useState(0)
  useEffect(() => {
    if (!user) return
    const refresh = () => {
      if (!document.hidden) update((v) => v + 1)
    }
    const timer = window.setInterval(refresh, 60000)
    window.addEventListener('watch-updated', refresh)
    document.addEventListener('visibilitychange', refresh)
    return () => {
      window.clearInterval(timer)
      window.removeEventListener('watch-updated', refresh)
      document.removeEventListener('visibilitychange', refresh)
    }
  }, [user])
  const status = useResource<{ count: number }>(
    user ? '/api/watch/unread?v=' + location.key + '-' + rev : null,
  )
  const count = status.data?.count ?? 0
  return (
    <Link
      to="/wishlist"
      aria-label={count ? `Wishlist, ${count} unread price alert${count === 1 ? '' : 's'}` : 'Wishlist'}
    >
      Wishlist
      {count > 0 && (
        <span className="lab-badge" title="Unread price alerts">
          {count}
        </span>
      )}
    </Link>
  )
}

function Header() {
  const { region, setRegion, user, cart } = useStore()
  const location = useLocation()
  const params = new URLSearchParams(location.search)
  const storeActive = location.pathname === '/store'
  return <header className="site-header">
    <a className="skip" href="#main">Skip to content</a>
    <div className="header-top wrap">
      <Wordmark />
      <SiteSearch />
      <div className="header-actions">
        <label className="region-control" title="Activation region and currency">
          <Globe2 size={18} aria-hidden />
          <span className="region-desktop">{region} · EUR</span><span className="region-mobile">{region}</span>
          <ChevronDown size={13} aria-hidden />
          <select aria-label="Activation region" value={region} onChange={event => setRegion(event.target.value as typeof region)}>
            {regions.map(item => <option value={item} key={item}>{regionNames[item]} · EUR</option>)}
          </select>
        </label>
        <Link className="header-link" to={user ? '/orders' : '/signin'} aria-label={user ? 'Orders' : 'Sign in'}>
          <UserRound size={20} aria-hidden /><span>{user ? 'Orders' : 'Sign in'}</span>
        </Link>
        <NavLink className="header-cart" to="/cart" aria-label={`Cart, ${cart.length} ${cart.length === 1 ? 'item' : 'items'}`}>
          <ShoppingBag size={21} aria-hidden />{cart.length > 0 && <span>{cart.length}</span>}
        </NavLink>
      </div>
    </div>
    <nav className="nav-rail" aria-label="Marketplace">
      <div className="wrap nav-content">
        <Link className={storeActive && !params.get('deals') && !params.get('platform') ? 'rail-current' : ''}
          to="/store"><Grid2X2 size={16} /> Store</Link>
        <Link className={storeActive && params.get('deals') ? 'rail-current deals-link' : 'deals-link'}
          to="/store?deals=1&sort=discount"><Flame size={17} /> Deals</Link>
        <span className="rail-divider" />
        {(['Steam', 'Xbox', 'PlayStation'] as const).map(platform => <Link key={platform}
          className={storeActive && params.get('platform') === platform ? 'rail-current' : ''}
          to={catalogLink({ platform })}><PlatformIcon platform={platform} /> {platform}</Link>)}
        <WatchLink key={user?.id??'guest'}/>
        <span className="nav-demo"><span /> Test mode</span>
      </div>
    </nav>
  </header>
}

function Footer() {
  return <footer className="footer">
    <div className="wrap footer-inner">
      <div><Wordmark /><p>Digital game keys. A marketplace demo for the Eneba engineering assignment.</p></div>
      <nav aria-label="Footer"><Link to="/store">Store</Link><Link to="/store?deals=1&sort=discount">Deals</Link><Link to="/orders">Orders</Link><Link to="/help">Help & FAQ</Link><Link to="/support">Support</Link><Link to="/sell">Sell</Link><Link to="/merchant">Seller workspace</Link><Link to="/creators">Creators</Link></nav>
      <span>EUR · listed fees included · tax not configured · test payments only</span>
    </div>
  </footer>
}

export function Layout() {
  const { pathname, search } = useLocation()
  const { notice, user } = useStore()
  const lab = useResource<import('./security').Config>('/api/config').data
  useEffect(() => { window.scrollTo(0, 0) }, [pathname])
  useEffect(() => {
    if (pathname === '/store' && new URLSearchParams(search).has('q')) window.scrollTo(0, 0)
  }, [pathname, search])
  return <>
    <Header />
    {lab?.hostedLab && <aside className="lab-strip" aria-label="Demo information">
      <div className="wrap">
        <strong>{lab.providerDemo ? 'Google & Stripe simulation' : (lab.google ? 'Google sign-in' : 'Google setup pending') + (lab.stripe ? ' · Stripe test mode' : ' · Simulated payment')}</strong>
        <span>Test data only. Accounts and orders reset on sleep or restart.</span>
        {pathname !== '/setup' && <Link to="/setup">Provider status</Link>}
        {lab.google && (user || pathname === '/register' ? <Link to="/game/neon-divide">Try checkout →</Link> : <Link to="/register">Try Google sign-up →</Link>)}
      </div>
    </aside>}
    <main id="main" tabIndex={-1}><Outlet key={/^\/(account|payments|sell|support|orders|checkout|wishlist|game|creator|creators|insights|merchant|seller-cases)(\/|$)/.test(pathname) ? user?.id ?? 'guest' : 'public'} /></main>
    <Footer />
    <div className="toast-area" role="status" aria-live="polite">
      {notice && <span className="toast"><Check size={18} /> {notice}</span>}
    </div>
  </>
}

export function ProductCard({ item, region, showRegion }: { item: Product; region?: Region; showRegion?: boolean }) {
  return <Link className="product-card" to={productLink(item.slug, region)}>
    <div className="card-art">
      <img src={item.image} alt="" loading="lazy" width="412" height="412" />
      {item.discount > 0 && <span className="discount">−{item.discount}%</span>}
      <span className="card-platform"><PlatformIcon platform={item.platform} size={14} />{item.platform}</span>
    </div>
    <div className="card-main">
      <span className="card-genre">{item.genre}{showRegion && item.priceRegion ? ` · ${regionNames[item.priceRegion]}` : ''}</span>
      <h3>{item.title}</h3>
      <div className="card-price">
        {item.priceCents === null ? <span className="muted">Unavailable</span> : <>
          <span className="price-prefix">From</span><strong>{money(item.priceCents)}</strong>
          <small className="price-scope">listed fees included</small>
          {item.discount > 0 && <del>{money(item.retailCents)}</del>}
        </>}
        <ArrowRight size={17} className="card-arrow" aria-hidden />
      </div>
    </div>
  </Link>
}

export function Loading({ label = 'Loading…' }: { label?: string }) {
  return <div className="loading" role="status"><LoaderCircle size={21} /> {label}</div>
}

export function Problem({ children, retry }: { children: ReactNode; retry?: () => void }) {
  return <div className="problem" role="alert">
    <CircleAlert size={20} /><span>{children}</span>
    {retry && <button className="button secondary small" onClick={retry}>Try again</button>}
  </div>
}

export function Empty({ title, text, action, icon = 'search' }: {
  title: string; text: string; action?: ReactNode; icon?: 'search' | 'orders' | 'bag'
}) {
  const Icon = icon === 'orders' ? KeyRound : icon === 'bag' ? ShoppingBag : Search
  return <div className="empty panel"><span className="empty-icon"><Icon size={28} /></span>
    <h2>{title}</h2><p>{text}</p>{action}</div>
}

export function Breadcrumb({ children }: { children: ReactNode }) {
  return <div className="breadcrumbs"><Link to="/">Home</Link><span>/</span>{children}</div>
}

export function PageHead({ title, subtitle, children }: { title: string; subtitle?: string; children?: ReactNode }) {
  return <div className="page-head"><div><h1>{title}</h1>{subtitle && <p>{subtitle}</p>}</div>{children}</div>
}

export function BackLink({ to, children }: { to: string; children: ReactNode }) {
  return <Link className="back-link" to={to}><ArrowLeft size={17} /> {children}</Link>
}

export function SectionTitle({ title, subtitle, kind }: { title: string; subtitle: string; kind: 'trending' | 'deals' }) {
  return <div className="section-title">
    <div><h2>{kind === 'trending' ? <Flame size={25} /> : <Tag size={25} />}{title}</h2><p>{subtitle}</p></div>
    <Link to={kind === 'deals' ? '/store?deals=1&sort=discount' : '/store'}>View all <ArrowRight size={17} /></Link>
  </div>
}

export function OfferJump() {
  return <a className="button primary" href="#offers">Compare offers <ArrowDown size={17} /></a>
}
