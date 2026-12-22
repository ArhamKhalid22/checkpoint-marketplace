import {riskTotal} from '../src/scoring'
import { describe, expect, it, vi } from 'vitest'
import { api, ApiError, catalogLink, compatible, money, offerOptions, post, type Offer } from '../src/data'

function offer(id: string, totalCents: number, overrides: Partial<Offer> = {}): Offer {
  return {
    id, totalCents, stock: 5, region: 'EU',
    baseCents: totalCents - 125, feeCents: 125, seller: id,
    title: 'Neon Divide', image: '/art/neon-divide.webp', productSlug: 'neon-divide', platform: 'Steam',
    ...overrides,
  }
}

describe('marketplace UI contract', () => {
  it('encodes shareable query filters without empty parameters', () => {
    expect(catalogLink({ q: 'glass & snow', platform: 'Steam', max: '' })).toBe('/store?q=glass+%26+snow&platform=Steam')
  })

  it('displays integer cents and matches Global or the buyer region', () => {
    expect(money(1733)).toBe('€17.33')
    expect(compatible({ region: 'GLOBAL' }, 'NA')).toBe(true)
    expect(compatible({ region: 'EU' }, 'NA')).toBe(false)
    expect(compatible({ region: 'UK' }, 'UK')).toBe(true)
  })

  it('ranks available compatible offers by total price without invented seller trust signals', () => {
    const offers = [
      offer('sold-out', 1200, { stock: 0 }),
      offer('wrong-region', 1500, { region: 'UK' }),
      offer('over-budget', 1934),
      offer('price-first', 1733),
      offer('same-price-z', 1733),
    ]
    const result = offerOptions(offers, 'EU')
    expect(result.eligible.map(item => item.id)).not.toContain('wrong-region')
    expect(result.eligible.map(item => item.id)).not.toContain('sold-out')
    expect(result.lowest?.id).toBe('price-first')
    expect(result.eligible.map(item => item.id)).toEqual(['price-first', 'same-price-z', 'over-budget'])
    expect(offerOptions([offers[0], offers[1]], 'NA').lowest).toBeUndefined()
  })

  it('preserves structured API errors and distinguishes an empty successful response', async () => {
    const fetch = vi.fn()
      .mockResolvedValueOnce(Response.json({ code: 'cart_changed', message: 'Review your cart.' }, { status: 409 }))
      .mockResolvedValueOnce(new Response(null, { status: 204 }))
    vi.stubGlobal('fetch', fetch)
    try {
      await expect(post('/api/checkout/commit', { payment: 'approve' }, { 'Idempotency-Key': 'fixture-key' }))
        .rejects.toMatchObject({ status: 409, code: 'cart_changed' } satisfies Partial<ApiError>)
      expect(fetch.mock.calls[0][1].headers).toMatchObject({
        'Content-Type': 'application/json', 'Idempotency-Key': 'fixture-key',
      })
      await expect(api('/api/auth/logout')).resolves.toBeUndefined()
    } finally { vi.unstubAllGlobals() }
  })
})

it('bounds seller risk and weights only measured outcomes',()=>{
 const best={sample:100,fulfilled:100,disputed:0,onTime:100}
 expect(riskTotal(1000,best)).toBe(1000)
 expect(riskTotal(1000,{...best,disputed:30})).toBe(1010)
 expect(riskTotal(1000,{...best,onTime:10})).toBe(1015)
 expect(riskTotal(1000,{sample:1000,fulfilled:0,onTime:0,disputed:1000})).toBeLessThanOrEqual(1100)
})
