import { describe, expect, it, vi } from 'vitest'
import { api, ApiError, catalogLink, compatible, money, post } from '../src/data'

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
