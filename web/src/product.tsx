import { useState } from 'react'
import { Check, ChevronDown, CircleAlert, Globe2, KeyRound, ShieldCheck, ShoppingBag, Star, Zap } from 'lucide-react'
import { Link, useParams, useSearchParams } from 'react-router-dom'
import { Breadcrumb, Empty, Loading, OfferJump, PlatformIcon, Problem } from './components'
import { catalogLink, compatible, count, money, offerOptions, parseRegion, productLink, regionNames, useResource, type Offer, type Product, type Region } from './data'
import { useStore } from './state'

function OfferRow({ offer, region, lowest, higherRated }: { offer: Offer; region: Region; lowest?: boolean; higherRated?: boolean }) {
  const { cart, add, region: cartRegion, setRegion } = useStore()
  const eligible = compatible(offer, region)
  const added = cart.includes(offer.id)
  const switchRegion = region !== cartRegion
  function useOfferRegion() {
    if (switchRegion) setRegion(region)
  }
  return <article className={`offer-row panel${lowest ? ' best-offer' : ''}${!eligible || !offer.stock ? ' blocked-offer' : ''}`}>
    <div className="seller-meta">
      <span className="seller-mark" aria-hidden>{offer.seller.split(' ').map(word => word[0]).join('')}</span>
      <div><h3>{offer.seller}</h3>
        <p><Star size={13} /> {offer.rating}% positive <span className="seller-sales">· {count(offer.sales)} sales</span></p>
      </div>
    </div>
    <div className="offer-activation">
      <span><Globe2 size={16} /> {regionNames[offer.region]}</span>
      <small className={eligible ? 'good' : 'caution'}>
        {eligible ? <><Check size={13} /> Activates in {regionNames[region]}</> : <><CircleAlert size={13} /> Region mismatch</>}
      </small>
    </div>
    <div className="offer-stock">
      {lowest && <span className="offer-label"><Zap size={13} /> Lowest total</span>}
      {higherRated && <span className="offer-label rated-label"><Star size={13} /> Higher rating</span>}
      {offer.stock === 1 ? <small className="caution">Last key</small> : offer.stock === 0 ? <small>Sold out</small> : null}
    </div>
    <div className="offer-price"><strong>{money(offer.totalCents)}</strong>
      <small>{money(offer.baseCents)} + {money(offer.feeCents)} fee</small>
    </div>
    {added && eligible && offer.stock > 0
      ? <Link className="button secondary" to="/cart" onClick={useOfferRegion}><Check size={17} /> {switchRegion ? 'Switch region and view cart' : 'View cart'}</Link>
      : <button className={`button ${lowest ? 'primary' : 'secondary'}`} disabled={!eligible || !offer.stock}
          aria-label={switchRegion
            ? `Switch to ${regionNames[region]} and add ${offer.seller} offer for ${money(offer.totalCents)} to cart`
            : `Add ${offer.seller} offer for ${money(offer.totalCents)} to cart`}
          onClick={() => { useOfferRegion(); add(offer.id) }}><ShoppingBag size={17} /> {switchRegion ? 'Switch region and add' : 'Add to cart'}</button>}
  </article>
}

export function ProductPage() {
  const { slug } = useParams()
  return <ProductContent key={slug} slug={slug ?? ''} />
}

function ProductContent({ slug }: { slug: string }) {
  const { region: cartRegion } = useStore()
  const [params] = useSearchParams()
  const priceRegion = parseRegion(params.get('region'))
  const region = priceRegion ?? cartRegion
  const [showAll, setShowAll] = useState(false)
  const resource = useResource<{ product: Product; offers: Offer[] }>(`/api/products/${encodeURIComponent(slug)}`)
  if (resource.error) return <div className="wrap page"><Problem retry={resource.retry}>{resource.error}</Problem></div>
  if (!resource.data) return <div className="wrap page"><Loading label="Loading the game and seller offers…" /></div>
  const { product, offers } = resource.data
  const { eligible, lowest, higherRated } = offerOptions(offers, region)
  const other = offers.filter(offer => !eligible.includes(offer))
  const lowestList = eligible.reduce<Offer | undefined>((lowest, offer) => !lowest || offer.baseCents < lowest.baseCents ? offer : lowest, undefined)
  const diff = (lowestList?.totalCents ?? 0) - (lowest?.totalCents ?? 0)
  return <div className="wrap page product-page">
    <Breadcrumb><Link to={catalogLink({ region: priceRegion ?? '' })}>Store</Link><span>/</span><span>{product.title}</span></Breadcrumb>
    <section className="product-intro panel">
      <div className="product-art"><img src={product.image} width="412" height="412" alt="" /></div>
      <div className="product-intro-copy">
        <div className="product-tags"><span><PlatformIcon platform={product.platform} /> {product.platform}</span><span>{product.genre}</span><span>{product.edition}</span></div>
        <h1>{product.title}</h1>
        <p>{product.description}</p>
        <div className="product-actions">
          <div className="intro-price"><span>{lowest ? `Lowest total for ${regionNames[region]}` : 'No in-stock offers for this region'}</span>
            {lowest && <div><strong>{money(lowest.totalCents)}</strong>{lowest.totalCents < product.retailCents && <del>{money(product.retailCents)}</del>}</div>}
          </div>
          <OfferJump />
        </div>
      </div>
    </section>
    <div className="product-trust">
      <span><Globe2 size={17} /> Activation checked for {regionNames[region]}</span>
      <span><ShieldCheck size={17} /> All fees included in totals</span>
      <span><KeyRound size={17} /> Digital demo key</span>
    </div>
    <section id="offers" className="offers" aria-labelledby="offer-title">
      <div className="offers-head">
        <div><h2 id="offer-title">Compare seller offers</h2><p>{eligible.length} available for {regionNames[region]} · Ranked by total price</p></div>
        {other.length > 0 && <button className="button secondary small" aria-expanded={showAll} onClick={() => setShowAll(value => !value)}>
          {showAll ? 'Hide' : 'Show'} other offers ({other.length}) <ChevronDown size={16} className={showAll ? 'turned' : ''} />
        </button>}
      </div>
      {region !== cartRegion && <div className="offer-insight region-insight">
        <Globe2 size={18} />
        <p>These prices are for <strong>{regionNames[region]}</strong>. Your cart is set to {regionNames[cartRegion]}. Adding an offer here switches your cart region.</p>
        <Link to={productLink(slug)}>Compare in {regionNames[cartRegion]}</Link>
      </div>}
      {diff > 0 && <div className="offer-insight"><Zap size={18} />
        <p>The lowest list price has a higher fee. The best total saves you <strong>{money(diff)}</strong> on this game.</p>
      </div>}
      {lowest && higherRated && <div className="offer-insight" aria-label="Higher-rated option">
        <Star size={18} />
        <p><strong>{higherRated.seller}</strong> costs {money(higherRated.totalCents)} all-in, {money(higherRated.totalCents - lowest.totalCents)} more than {lowest.seller}.
          It has {higherRated.rating}% positive ratings versus {lowest.rating}% and {higherRated.sales.toLocaleString('en-IE')} recorded sales.</p>
      </div>}
      <div className="offer-list">
        {eligible.map(offer => <OfferRow key={offer.id} offer={offer} region={region} lowest={lowest?.id === offer.id} higherRated={higherRated?.id === offer.id} />)}
        {!eligible.length && <Empty title="No compatible offers in stock" text="Select a different activation region if you play there, or browse other games." />}
        {showAll && other.map(offer => <OfferRow key={offer.id} offer={offer} region={region} />)}
      </div>
      {!!offers.length && <p className="seller-demo-note">Seller ratings and sales are fictional demo data.</p>}
    </section>
  </div>
}
