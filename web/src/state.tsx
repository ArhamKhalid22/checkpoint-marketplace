import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { api, post, parseRegion, checkoutID, type Region, type User } from './data'

const sessionKey = 'checkpoint-session-changed'
export function sessionChanged() { save(sessionKey, checkoutID()) }
const cartKey = 'checkpoint-cart'
const regionKey = 'checkpoint-region'
type Basket = { id: string | null; offerIds: string[] }
const emptyBasket: Basket = { id: null, offerIds: [] }

function stored<T>(key: string, fallback: T): T {
  try {
    const raw = localStorage.getItem(key)
    return raw ? JSON.parse(raw) as T : fallback
  } catch { return fallback }
}

function readBasket(fallback = emptyBasket): Basket {
  const raw = stored<Partial<Basket> | unknown[]>(cartKey, fallback)
  const ids = Array.isArray(raw) ? raw : raw?.offerIds
  if (!Array.isArray(ids)) return emptyBasket
  const offerIds = [...new Set(ids.filter((id): id is string => typeof id === 'string' && id.length > 0 && id.length <= 100))].slice(0, 12)
  const id = !Array.isArray(raw) && typeof raw.id === 'string' && /^[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}$/i.test(raw.id) ? raw.id : null
  return offerIds.length ? { id, offerIds } : emptyBasket
}

function save(key: string, value: unknown) {
  try { localStorage.setItem(key, JSON.stringify(value)) } catch { /* use in-page state when storage is unavailable */ }
}

interface StoreState {
  region: Region
  setRegion: (region: Region) => void
  cart: string[]
  cartId: string | null
  add: (id: string) => void
  remove: (id: string) => void
  removePurchased: (ids: string[], checkoutCart?: string) => void
  user: User | null | undefined
  sessionError: boolean
  setUser: (user: User | null) => void
  logout: () => Promise<void>
  notice: string
  notify: (message: string) => void
}
const Store = createContext<StoreState | null>(null)

export function StoreProvider({ children }: { children: ReactNode }) {
  const [region, setRegionState] = useState<Region>(() => parseRegion(stored(regionKey, 'EU')) ?? 'EU')
  const [basket, setBasket] = useState(() => readBasket())
  const latestBasket = useRef(basket)
  const [user, setUserState] = useState<User | null>()
  const [sessionError, setSessionError] = useState(false)
  const [notice, notify] = useState('')
  const sessionRequest = useRef<AbortController | null>(null)
  const setUser = useCallback((current: User | null) => {
    sessionRequest.current?.abort()
    sessionChanged()
    setUserState(current)
    setSessionError(false)
  }, [])
  const applyBasket = useCallback((current: Basket) => {
    latestBasket.current = current
    setBasket(current)
  }, [])
  const updateBasket = useCallback((update: (current: Basket) => string[]) => {
    const current = readBasket(latestBasket.current)
    const offerIds = update(current)
    const changed = offerIds !== current.offerIds || (offerIds.length > 0 && !current.id)
    const next = changed ? (offerIds.length ? { id: checkoutID(), offerIds } : emptyBasket) : current
    if (changed) save(cartKey, next)
    applyBasket(next)
  }, [applyBasket])

  useEffect(() => {
    const controller = new AbortController()
    sessionRequest.current = controller
    api<{ user: User | null }>('/api/auth/me', { signal: controller.signal }).then(
      result => { if (!controller.signal.aborted) setUserState(result.user) },
      () => { if (!controller.signal.aborted) { setUserState(null); setSessionError(true) } },
    )
    return () => controller.abort()
  }, [])

  useEffect(() => {
    let active = true
    function syncBasket() {
      if (!active) return
      // Older versions saved an array. Migrate it once so tabs share the same revision.
      updateBasket(current => current.offerIds)
    }
    function sync(event: StorageEvent) {
      if (event.storageArea !== localStorage) return
      if (event.key === sessionKey) { window.location.reload(); return }
      if (event.key === cartKey || event.key === null) applyBasket(readBasket())
      if (event.key === regionKey || event.key === null) setRegionState(parseRegion(stored(regionKey, 'EU')) ?? 'EU')
    }
    window.addEventListener('storage', sync)
    if (navigator.locks && !latestBasket.current.id && latestBasket.current.offerIds.length) {
      void navigator.locks.request(cartKey, syncBasket).catch(syncBasket)
    } else syncBasket()
    return () => { active = false; window.removeEventListener('storage', sync) }
  }, [applyBasket, updateBasket])

  useEffect(() => {
    if (!notice) return
    const timer = window.setTimeout(() => notify(''), 3500)
    return () => window.clearTimeout(timer)
  }, [notice])
  const value = useMemo<StoreState>(() => ({
    region, cart: basket.offerIds, cartId: basket.id, user, sessionError,
    setRegion: value => { save(regionKey, value); setRegionState(value) },
    setUser, notice, notify,
    add: id => {
      const current = readBasket(latestBasket.current)
      if (current.offerIds.includes(id)) return
      if (current.offerIds.length >= 12) { notify('Your cart can hold up to 12 offers.'); return }
      updateBasket(basket => basket.offerIds.includes(id) || basket.offerIds.length >= 12 ? basket.offerIds : [...basket.offerIds, id])
      notify('Offer added to your cart.')
    },
    remove: id => updateBasket(current => current.offerIds.includes(id) ? current.offerIds.filter(value => value !== id) : current.offerIds),
    removePurchased: (ids, checkoutCart) => updateBasket(current => {
      if (checkoutCart !== undefined && current.id !== checkoutCart) return current.offerIds
      return current.offerIds.some(value => ids.includes(value))
        ? current.offerIds.filter(value => !ids.includes(value)) : current.offerIds
    }),
    logout: async () => { await post('/api/auth/logout', {}); sessionChanged() },
  }), [region, basket, user, sessionError, notice, setUser, updateBasket])
  return <Store.Provider value={value}>{children}</Store.Provider>
}

export function useStore() {
  const state = useContext(Store)
  if (!state) throw new Error('Store provider is missing.')
  return state
}
