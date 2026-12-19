import { useEffect, useState } from 'react'

export type Region = 'EU' | 'NA' | 'UK'
export type OfferRegion = Region | 'GLOBAL'
export const regionNames: Record<OfferRegion, string> = {
  EU: 'Europe', NA: 'North America', UK: 'United Kingdom', GLOBAL: 'Global',
}
export const regions: Region[] = ['EU', 'NA', 'UK']
export function parseRegion(value: unknown): Region | undefined {
  return regions.find(region => region === value)
}

export function checkoutID() {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  const bytes = crypto.getRandomValues(new Uint8Array(16))
  bytes[6] = (bytes[6] & 15) | 64
  bytes[8] = (bytes[8] & 63) | 128
  const hex = Array.from(bytes, byte => byte.toString(16).padStart(2, '0')).join('')
  return [hex.slice(0, 8), hex.slice(8, 12), hex.slice(12, 16), hex.slice(16, 20), hex.slice(20)].join('-')
}
export const platforms = ['Steam', 'Xbox', 'PlayStation'] as const
export type Platform = typeof platforms[number]

export interface Product {
  slug: string
  title: string
  platform: Platform
  genre: string
  edition: string
  description: string
  image: string
  retailCents: number
  priceCents: number | null
  priceRegion?: OfferRegion
  discount: number
}
export interface Offer {
  id: string
  productSlug: string
  title: string
  platform: Platform
  image: string
  seller: string
  region: OfferRegion
  baseCents: number
  feeCents: number
  totalCents: number
  stock: number
}
export interface Campaign {
  slug: string
  eyebrow: string
  headline: string
  description: string
  image: string
  cta: string
}
export interface Collection { title: string; description: string; items: Product[] }
export interface User { id: string; email: string }
export interface CartLine { id: string; offer?: Offer; issue?: string }
export interface Cart {
  lines: CartLine[]
  baseCents: number
  feeCents: number
  totalCents: number
  ready: boolean
}
export interface Quote { token: string; expiresAt: number; cart: Cart }
export interface OrderItem {
  offerId: string
  productSlug: string
  title: string
  seller: string
  platform: Platform
  region: OfferRegion
  image: string
  baseCents: number
  feeCents: number
  key: string
  passport: KeyPassport
}
export type PassportReviewStatus = 'unrecorded' | 'pending' | 'verified' | 'rejected'
export interface KeyPassport {
  sellerVerification: PassportReviewStatus
  sellerVerifiedAt?: number
  supplierProvenance: PassportReviewStatus
  supplierName?: string
  provenanceReviewedAt?: number
  productRegion: OfferRegion
  platform: Platform
  inventoryBatch?: string
  deliveryStatus: 'not_delivered' | 'delivered'
  deliveredAt?: number
}
export interface Order { merchant?: string; paymentMode?: 'seller' | 'platform'; id: string; createdAt: number; region: Region; totalCents: number; items: OrderItem[] }

export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string) { super(message) }
}
export async function api<T>(url: string, init?: RequestInit): Promise<T> {
  const response = await fetch(url, { credentials: 'same-origin', ...init })
  if (!response.ok) {
    const data = await response.json().catch(() => ({})) as { code?: string; message?: string }
    throw new ApiError(response.status, data.code ?? 'unknown', data.message ?? 'Checkpoint is temporarily unavailable.')
  }
  if (response.status === 204) return undefined as T
  return response.json() as Promise<T>
}
export function post<T>(url: string, data: unknown, headers?: Record<string, string>, signal?: AbortSignal) {
  return api<T>(url, {
    method: 'POST', headers: { 'Content-Type': 'application/json', ...headers }, body: JSON.stringify(data), signal,
  })
}
export function describe(error: unknown) {
  return error instanceof ApiError ? error.message : 'The connection was interrupted. Try again.'
}

type RequestState<T> = { key: string; value?: T; error?: string }
export function useResource<T>(path: string | null) {
  const [revision, setRevision] = useState(0)
  const [result, setResult] = useState<RequestState<T>>()
  const key = `${path ?? ''}|${revision}`
  useEffect(() => {
    if (!path) return
    const controller = new AbortController()
    api<T>(path, { signal: controller.signal }).then(
      value => setResult({ key, value }),
      error => { if (!controller.signal.aborted) setResult({ key, error: describe(error) }) },
    )
    return () => controller.abort()
  }, [path, key])
  const current = result?.key === key ? result : undefined
  return { data: current?.value, error: current?.error, loading: !!path && !current, retry: () => setRevision(value => value + 1) }
}

export function useDebounce(value: string, ms = 180) {
  const [debounced, setDebounced] = useState(value)
  useEffect(() => {
    const timer = window.setTimeout(() => setDebounced(value), ms)
    return () => window.clearTimeout(timer)
  }, [value, ms])
  return debounced
}

export function compatible(offer: Pick<Offer, 'region'>, region: Region) {
  return offer.region === 'GLOBAL' || offer.region === region
}

export function offerOptions(offers: Offer[], region: Region) {
  const byPrice = (a: Offer, b: Offer) =>
    a.totalCents - b.totalCents || a.id.localeCompare(b.id)
  const eligible = offers.filter(offer => offer.stock > 0 && compatible(offer, region)).sort(byPrice)
  const lowest = eligible[0]
  return { eligible, lowest }
}

const formatter = new Intl.NumberFormat('en-IE', { style: 'currency', currency: 'EUR' })
export const money = (cents: number) => formatter.format(cents / 100)
export const count = (value: number) => new Intl.NumberFormat('en', { notation: 'compact' }).format(value)
export const date = (unix: number) => new Intl.DateTimeFormat('en', { dateStyle: 'medium' }).format(new Date(unix * 1000))
export function catalogLink(params: Record<string, string> = {}) {
  const query = new URLSearchParams(Object.entries(params).filter(([, value]) => value))
  return query.size ? `/store?${query}` : '/store'
}
export function productLink(slug: string, region?: Region) {
  const path = `/game/${encodeURIComponent(slug)}`
  return region ? `${path}?${new URLSearchParams({ region })}` : path
}
