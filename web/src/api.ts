import type { DevelopmentsResponse, LocationSuggestion, SavedPlace } from './types'

export async function fetchSuggestions(query: string, signal?: AbortSignal): Promise<LocationSuggestion[]> {
  if (query.trim().length < 2) return []
  const params = new URLSearchParams({ q: query.trim() })
  const res = await fetch(`/api/suggest?${params.toString()}`, { signal })
  if (!res.ok) return []
  const data = await res.json()
  return data.suggestions ?? []
}

export interface SearchParams {
  address: string
  lat?: number
  lng?: number
  city?: string
  county?: string
  radius: number
  days: number
  refresh?: boolean
}

export async function fetchDevelopments(
  params: SearchParams,
  signal?: AbortSignal
): Promise<DevelopmentsResponse> {
  const qs = new URLSearchParams({
    address: params.address,
    radius: String(params.radius),
    days: String(params.days),
  })
  if (params.lat && params.lng) {
    qs.set('lat', String(params.lat))
    qs.set('lng', String(params.lng))
  }
  if (params.city) qs.set('city', params.city)
  if (params.county) qs.set('county', params.county)
  if (params.refresh) qs.set('refresh', 'true')

  const res = await fetch(`/api/developments?${qs.toString()}`, { signal })
  const body = await res.json()
  if (!res.ok) {
    throw new Error(body.error || 'Failed to load developments')
  }
  return body as DevelopmentsResponse
}

const STORAGE_SAVED_KEY = 'tnt_saved_places_v1'
const STORAGE_LAST_KEY = 'tnt_last_search_v1'

export function loadSavedPlaces(): SavedPlace[] {
  try {
    const raw = localStorage.getItem(STORAGE_SAVED_KEY)
    if (!raw) return []
    const parsed = JSON.parse(raw)
    return Array.isArray(parsed) ? parsed : []
  } catch {
    return []
  }
}

export function savePlaces(places: SavedPlace[]) {
  try {
    localStorage.setItem(STORAGE_SAVED_KEY, JSON.stringify(places.slice(0, 8)))
  } catch {
    // ignore storage errors
  }
}

export interface PersistedSearch {
  place: SavedPlace
  radius: number
  days: number
}

export function loadLastSearch(): PersistedSearch | null {
  try {
    const raw = localStorage.getItem(STORAGE_LAST_KEY)
    if (!raw) return null
    return JSON.parse(raw) as PersistedSearch
  } catch {
    return null
  }
}

export function saveLastSearch(state: PersistedSearch) {
  try {
    localStorage.setItem(STORAGE_LAST_KEY, JSON.stringify(state))
  } catch {
    // ignore storage errors
  }
}

export function formatCurrency(amount?: number): string {
  if (!amount || amount <= 0) return ''
  if (amount >= 1_000_000) {
    const m = amount / 1_000_000
    return `$${m >= 10 ? m.toFixed(0) : m.toFixed(1)}M`
  }
  if (amount >= 1_000) {
    return `$${Math.round(amount / 1_000)}K`
  }
  return `$${amount.toLocaleString()}`
}

export function formatDateShort(iso?: string): string {
  if (!iso) return ''
  const d = new Date(iso.includes('T') ? iso : `${iso}T00:00:00`)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' })
}
