import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { api, post, regions, type Region, type User } from './data'

function stored<T>(key: string, fallback: T): T {
  try {
    const raw = localStorage.getItem(key)
    return raw ? JSON.parse(raw) as T : fallback
  } catch { return fallback }
}

interface StoreState {
  region: Region
  setRegion: (region: Region) => void
  cart: string[]
  add: (id: string) => void
  remove: (id: string) => void
  removePurchased: (ids: string[]) => void
  user: User | null | undefined
  sessionError: boolean
  setUser: (user: User | null) => void
  logout: () => Promise<void>
  notice: string
  notify: (message: string) => void
}
const Store = createContext<StoreState | null>(null)

export function StoreProvider({ children }: { children: ReactNode }) {
  const [region, setRegion] = useState<Region>(() => {
    const value = stored('checkpoint-region', 'EU')
    return regions.includes(value) ? value : 'EU'
  })
  const [cart, setCart] = useState<string[]>(() => {
    const value = stored<unknown>('checkpoint-cart', [])
    return Array.isArray(value) ? [...new Set(value.filter((id): id is string => typeof id === 'string'))].slice(0, 12) : []
  })
  const [user, setUser] = useState<User | null>()
  const [sessionError, setSessionError] = useState(false)
  const [notice, notify] = useState('')
  useEffect(() => {
    const controller = new AbortController()
    api<{ user: User | null }>('/api/auth/me', { signal: controller.signal }).then(
      result => setUser(result.user),
      () => { if (!controller.signal.aborted) { setUser(null); setSessionError(true) } },
    )
    return () => controller.abort()
  }, [])
  useEffect(() => { try { localStorage.setItem('checkpoint-region', JSON.stringify(region)) } catch { /* ephemeral preference */ } }, [region])
  useEffect(() => { try { localStorage.setItem('checkpoint-cart', JSON.stringify(cart)) } catch { /* ephemeral cart */ } }, [cart])
  useEffect(() => {
    if (!notice) return
    const timer = window.setTimeout(() => notify(''), 3500)
    return () => window.clearTimeout(timer)
  }, [notice])
  const value = useMemo<StoreState>(() => ({
    region, setRegion, cart, user, sessionError,
    setUser: user => { setUser(user); setSessionError(false) },
    notice, notify,
    add: id => {
      if (cart.includes(id)) return
      if (cart.length >= 12) { notify('Your cart can hold up to 12 offers.'); return }
      setCart(current => current.includes(id) ? current : [...current, id])
      notify('Offer added to your cart.')
    },
    remove: id => setCart(values => values.filter(value => value !== id)),
    removePurchased: ids => setCart(values => values.filter(value => !ids.includes(value))),
    logout: async () => { await post('/api/auth/logout', {}); setUser(null) },
  }), [region, cart, user, sessionError, notice])
  return <Store.Provider value={value}>{children}</Store.Provider>
}

export function useStore() {
  const state = useContext(Store)
  if (!state) throw new Error('Store provider is missing.')
  return state
}
