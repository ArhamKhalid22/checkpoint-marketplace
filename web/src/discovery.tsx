import { ArrowRight, CircleCheck, Gamepad2, Globe2, KeyRound, SlidersHorizontal, X } from 'lucide-react'
import { Link, useSearchParams } from 'react-router-dom'
import { Breadcrumb, Empty, Loading, PageHead, Problem, ProductCard, SectionTitle } from './components'
import { money, parseRegion, platforms, regionNames, regions, useResource, type Campaign, type Collection, type Product } from './data'
import { useStore } from './state'

function Hero() {
  const resource = useResource<Campaign>('/api/home/hero')
  if (resource.error) return <Problem retry={resource.retry}>{resource.error}</Problem>
  if (!resource.data) return <div className="hero hero-loading"><Loading label="Loading the featured release…" /></div>
  const campaign = resource.data
  return <section className="hero" aria-labelledby="featured-game">
    <img className="hero-art" src={campaign.image} alt="" fetchPriority="high" />
    <div className="hero-scrim" />
    <div className="hero-copy">
      <div className="eyebrow"><span />{campaign.eyebrow}</div>
      <h1 id="featured-game">{campaign.headline}</h1>
      <p>{campaign.description}</p>
      <Link className="button primary" to={`/game/${campaign.slug}`}>{campaign.cta} <ArrowRight size={18} /></Link>
    </div>
    <span className="hero-edge" aria-hidden />
  </section>
}

function HomeCollection({ kind }: { kind: 'trending' | 'deals' }) {
  const { region } = useStore()
  const resource = useResource<Collection>(`/api/home/${kind}?region=${region}`)
  if (resource.error) return <section className="home-section"><Problem retry={resource.retry}>{resource.error}</Problem></section>
  if (!resource.data) return <section className="home-section"><Loading label="Loading games…" /></section>
  const data = resource.data
  return <section className="home-section">
    <SectionTitle title={data.title} subtitle={data.description} kind={kind} />
    {data.items.length > 0
      ? <div className="product-grid home-grid">{data.items.map(item => <ProductCard key={item.slug} item={item} />)}</div>
      : <Empty title="No compatible games in this collection" text="Browse the store to explore other offers." />}
  </section>
}

const featureIcons = { price: CircleCheck, region: Globe2, delivery: KeyRound }
type Feature = { icon: keyof typeof featureIcons; title: string; detail: string }

function MarketplaceFeatures() {
  const block = useResource<Feature[]>('/api/home/features')
  if (block.error) return <Problem retry={block.retry}>{block.error}</Problem>
  if (!block.data) return <div className="assurance" aria-busy="true" />
  if (block.data.length === 0) return null
  return <section className="assurance" aria-label="Marketplace features">
    {block.data.map(({ icon, title, detail }) => {
      const Icon = featureIcons[icon] ?? CircleCheck
      return <div key={icon}>
        <span className="assurance-icon"><Icon size={22} aria-hidden /></span>
        <span><strong>{title}</strong><small>{detail}</small></span>
      </div>
    })}
  </section>
}

export function Home() {
  return <div className="wrap home-content">
    <Hero />
    <MarketplaceFeatures />
    <HomeCollection kind="trending" />
    <HomeCollection kind="deals" />
  </div>
}

export function StorePage() {
  const [params, setParams] = useSearchParams()
  const { region } = useStore()
  const query = params.get('q') ?? ''
  const platform = params.get('platform') ?? ''
  const deal = params.get('deals') === '1'
  const filterRegion = params.get('region')
  const selectedRegion = parseRegion(filterRegion)
  const activation = selectedRegion ?? region
  const allRegions = filterRegion === 'all'
  const maxPrice = params.get('max') ?? ''
  const order = params.get('sort') ?? (deal ? 'discount' : 'popular')
  const apiParams = new URLSearchParams({ sort: order })
  if (!allRegions) apiParams.set('region', activation)
  if (query) apiParams.set('q', query)
  if (platform) apiParams.set('platform', platform)
  if (deal) apiParams.set('deals', '1')
  if (maxPrice) apiParams.set('max', maxPrice)
  const result = useResource<{ items: Product[] }>(`/api/products?${apiParams}`)
  const title = query ? `Results for “${query}”` : deal ? 'Game deals' : 'Game store'
  const filtered = !!(platform || maxPrice || params.has('region'))
  function change(key: string, value: string) {
    setParams(previous => {
      const next = new URLSearchParams(previous)
      if (value) next.set(key, value)
      else next.delete(key)
      return next
    })
  }
  function clear() {
    setParams(previous => {
      const next = new URLSearchParams(previous)
      for (const key of ['platform', 'region', 'max']) next.delete(key)
      return next
    })
  }
  return <div className="wrap page">
    <Breadcrumb><span>Store</span></Breadcrumb>
    <PageHead title={title} subtitle={query ? 'Search by full name, a partial title, or a close spelling.' : 'Find your next game and compare the price you will actually pay.'} />
    <div className="catalog-layout">
      <aside className="filters panel" aria-label="Catalog filters">
        <div className="filter-title"><SlidersHorizontal size={18} /><h2>Filters</h2>{filtered && <button className="text-button" onClick={clear}>Reset</button>}</div>
        <fieldset><legend>Platform</legend>
          {['', ...platforms].map(value => <label key={value} className="filter-option">
            <input type="radio" name="platform" checked={platform === value} onChange={() => change('platform', value)} />
            {value || 'All platforms'}
          </label>)}
        </fieldset>
        <fieldset><legend>Activation region</legend>
          <label className="sr-only" htmlFor="catalog-region">Filter by activation region</label>
          <select id="catalog-region" value={allRegions ? 'all' : activation} onChange={event => change('region', event.target.value)}>
            <option value="all">All regions</option>
            {regions.map(value => <option value={value} key={value}>{regionNames[value]}</option>)}
          </select>
        </fieldset>
        <fieldset><legend>Maximum price</legend>
          <label className="sr-only" htmlFor="catalog-price">Maximum price</label>
          <select id="catalog-price" value={maxPrice} onChange={event => change('max', event.target.value)}>
            <option value="">Any price</option>
            {[1000, 1500, 2000, 2500].map(value => <option value={value} key={value}>Under or at {money(value)}</option>)}
          </select>
        </fieldset>
      </aside>
      <section className="catalog-results" aria-label="Game results">
        <div className="results-toolbar">
          <div className="results-count" role="status"><Gamepad2 size={18} />
            {result.data ? `${result.data.items.length} ${result.data.items.length === 1 ? 'game' : 'games'}` : 'Games'}
            {query && <button className="chip" onClick={() => change('q', '')}>Clear search <X size={14} /></button>}
          </div>
          <label>Sort by <select value={order} onChange={event => change('sort', event.target.value)}>
            <option value="popular">{query ? 'Best match' : 'Popularity'}</option>
            <option value="price-asc">Price low to high</option>
            <option value="price-desc">Price high to low</option>
            <option value="discount">Biggest discount</option>
            <option value="name">Name A–Z</option>
          </select></label>
        </div>
        {result.error ? <Problem retry={result.retry}>{result.error}</Problem> : result.loading ? <Loading label="Finding games…" /> :
          result.data?.items.length ? <div className="product-grid catalog-grid">{result.data.items.map(item =>
            <ProductCard key={item.slug} item={item} region={allRegions ? parseRegion(item.priceRegion) : selectedRegion}
              showRegion={allRegions} />)}</div> :
          <Empty title="No games found" text="Try a shorter game name or change your filters."
            action={<button className="button secondary" onClick={() => setParams(deal ? { deals: '1' } : {})}>Clear search and filters</button>} />}
      </section>
    </div>
  </div>
}
