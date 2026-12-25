import type {
  Development,
  DevelopmentsResponse,
  LocationSuggestion,
  NewsArticle,
  SavedPlace,
} from './types'

const IS_STATIC_MODE = import.meta.env.VITE_STATIC_MODE === 'true'

interface StaticSnapshot {
  generatedAt: string
  days: number
  counties: string[]
  totalItems: number
  items: Development[]
  newsByMetro?: Record<string, NewsArticle[]>
}

let cachedSnapshot: StaticSnapshot | null = null

function haversineMiles(lat1: number, lng1: number, lat2: number, lng2: number): number {
  const R = 3958.7613
  const dLat = ((lat2 - lat1) * Math.PI) / 180
  const dLng = ((lng2 - lng1) * Math.PI) / 180
  const r1 = (lat1 * Math.PI) / 180
  const r2 = (lat2 * Math.PI) / 180
  const a =
    Math.sin(dLat / 2) * Math.sin(dLat / 2) +
    Math.cos(r1) * Math.cos(r2) * Math.sin(dLng / 2) * Math.sin(dLng / 2)
  const c = 2 * Math.atan2(Math.sqrt(a), Math.sqrt(1 - a))
  return Math.round(R * c * 10) / 10
}

async function suggestNominatimBrowser(
  query: string,
  signal?: AbortSignal
): Promise<LocationSuggestion[]> {
  const qs = new URLSearchParams({
    q: query,
    format: 'json',
    addressdetails: '1',
    countrycodes: 'us',
    viewbox: '-106.65,36.50,-93.51,25.84',
    bounded: '1',
    limit: '6',
  })
  const res = await fetch(`https://nominatim.openstreetmap.org/search?${qs.toString()}`, {
    signal,
    headers: { Accept: 'application/json' },
  })
  if (!res.ok) return []
  const rows = (await res.json()) as Array<{
    display_name: string
    lat: string
    lon: string
    name?: string
    address?: {
      city?: string
      town?: string
      village?: string
      county?: string
      state?: string
      postcode?: string
    }
  }>

  const results: LocationSuggestion[] = []
  for (const r of rows) {
    const addr = r.address ?? {}
    if (addr.state && addr.state.toLowerCase() !== 'texas' && addr.state.toLowerCase() !== 'tx') {
      continue
    }
    const lat = Number(r.lat)
    const lng = Number(r.lon)
    if (Number.isNaN(lat) || Number.isNaN(lng)) continue
    const city = addr.city || addr.town || addr.village || r.name || ''
    const county = (addr.county || '').replace(/\s+County$/i, '')
    const parts = r.display_name.split(',').map((s) => s.trim())
    const label = parts.length > 2 ? `${parts[0]}, ${parts[1]}, TX` : r.display_name
    results.push({
      label,
      name: r.name || parts[0] || '',
      city,
      county,
      state: 'TX',
      zip: addr.postcode,
      lat,
      lng,
    })
  }
  return results
}

async function loadSnapshot(forceRefresh: boolean, signal?: AbortSignal): Promise<StaticSnapshot> {
  if (cachedSnapshot && !forceRefresh) {
    return cachedSnapshot
  }
  const url = forceRefresh
    ? `./data/texas-snapshot.json?t=${Date.now()}`
    : './data/texas-snapshot.json'
  const res = await fetch(url, { signal })
  if (!res.ok) {
    throw new Error('Could not load the Texas weekly data snapshot.')
  }
  const snap = (await res.json()) as StaticSnapshot
  cachedSnapshot = snap
  return snap
}

export async function fetchSuggestions(
  query: string,
  signal?: AbortSignal
): Promise<LocationSuggestion[]> {
  if (query.trim().length < 2) return []
  if (IS_STATIC_MODE) {
    return suggestNominatimBrowser(query.trim(), signal)
  }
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

async function fetchDevelopmentsStatic(
  params: SearchParams,
  signal?: AbortSignal
): Promise<DevelopmentsResponse> {
  const start = performance.now()
  const wasCached = Boolean(cachedSnapshot && !params.refresh)
  const snap = await loadSnapshot(Boolean(params.refresh), signal)

  let lat = params.lat ?? 0
  let lng = params.lng ?? 0
  let city = params.city ?? ''
  let county = params.county ?? ''
  let resolvedLabel = params.address

  if (!lat || !lng) {
    const matches = await suggestNominatimBrowser(params.address, signal)
    if (matches.length === 0) {
      throw new Error('Could not find that Texas location. Try including a city or ZIP code.')
    }
    const best = matches[0]
    lat = best.lat
    lng = best.lng
    city = city || best.city
    county = county || best.county
    resolvedLabel = best.label
  }

  const cutoff = new Date()
  cutoff.setDate(cutoff.getDate() - params.days)
  const cutoffIso = cutoff.toISOString().slice(0, 10)

  const filtered: Development[] = []
  let tdlrCount = 0
  let tabcCount = 0

  const staleGISStatuses = [
    'completed',
    'fully leased',
    'opening spring 2026',
    'opening summer 2026',
    'opening fall 2026',
    'delivering in q2 2026',
    'anticipated for q3 2025',
  ]

  for (const rawItem of snap.items) {
    let raw = rawItem
    if (raw.source === 'city_gis' && raw.id.startsWith('gis-leander-')) {
      const st = (raw.status || '').toLowerCase()
      if (staleGISStatuses.some((term) => st.includes(term))) {
        continue
      }
      if (raw.filedDate) {
        raw = { ...raw, filedDate: '' }
      }
    }

    if (raw.filedDate && raw.filedDate < cutoffIso) continue

    if (!raw.approximateLocation && raw.lat && raw.lng) {
      const dist = haversineMiles(lat, lng, raw.lat, raw.lng)
      if (dist > params.radius) continue
      const item: Development = { ...raw, distanceMiles: dist }
      filtered.push(item)
      if (item.source === 'tdlr') tdlrCount++
      else tabcCount++
    } else if (city && raw.city && raw.city.toLowerCase() === city.toLowerCase()) {
      const item: Development = {
        ...raw,
        lat,
        lng,
        distanceMiles: 0,
        approximateLocation: true,
      }
      filtered.push(item)
      if (item.source === 'tdlr') tdlrCount++
      else tabcCount++
    }
  }

  filtered.sort((a, b) => {
    if (a.filedDate !== b.filedDate) return b.filedDate.localeCompare(a.filedDate)
    return a.distanceMiles - b.distanceMiles
  })

  const warnings: string[] = []
  if (
    county &&
    snap.counties.length > 0 &&
    !snap.counties.some((c) => c.toLowerCase() === county.toLowerCase())
  ) {
    warnings.push(
      `Weekly Pages snapshot covers ${snap.counties.join(', ')} counties. Run the Go server locally for all 254 Texas counties.`
    )
  }

  return {
    meta: {
      queryAddress: params.address,
      resolvedLabel: resolvedLabel || `${city}, TX`,
      city,
      county,
      lat,
      lng,
      radiusMiles: params.radius,
      days: params.days,
      totalFound: filtered.length,
      tdlrCount,
      tabcCount,
      cached: wasCached,
      fetchMillis: Math.max(1, Math.round(performance.now() - start)),
      generatedAt: snap.generatedAt,
      warnings: warnings.length > 0 ? warnings : undefined,
    },
    items: filtered,
  }
}

export async function fetchDevelopments(
  params: SearchParams,
  signal?: AbortSignal
): Promise<DevelopmentsResponse> {
  if (IS_STATIC_MODE) {
    return fetchDevelopmentsStatic(params, signal)
  }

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

function metroForLocation(city?: string, county?: string): string {
  const c = (city || '').trim().toLowerCase()
  const co = (county || '').trim().toLowerCase()
  if (
    ['williamson', 'travis', 'hays'].includes(co) ||
    ['leander', 'cedar park', 'austin', 'round rock', 'georgetown', 'kyle', 'san marcos'].includes(c)
  ) {
    return 'austin'
  }
  if (
    ['collin', 'dallas', 'denton', 'tarrant'].includes(co) ||
    ['plano', 'frisco', 'mckinney', 'dallas', 'fort worth', 'denton'].includes(c)
  ) {
    return 'dfw'
  }
  if (
    ['harris', 'fort bend', 'montgomery'].includes(co) ||
    ['houston', 'katy', 'sugar land', 'the woodlands'].includes(c)
  ) {
    return 'houston'
  }
  if (co === 'bexar' || c === 'san antonio') {
    return 'san_antonio'
  }
  return 'austin'
}

export async function fetchNews(
  city?: string,
  county?: string,
  signal?: AbortSignal
): Promise<NewsArticle[]> {
  if (IS_STATIC_MODE) {
    const snap = await loadSnapshot(false, signal)
    const metro = metroForLocation(city, county)
    return snap.newsByMetro?.[metro] ?? []
  }
  const qs = new URLSearchParams()
  if (city) qs.set('city', city)
  if (county) qs.set('county', county)
  const res = await fetch(`/api/news?${qs.toString()}`, { signal })
  if (!res.ok) return []
  const body = await res.json()
  return (body.articles ?? []) as NewsArticle[]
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

export function parseSearchFromUrl(): PersistedSearch | null {
  try {
    const rawHash = window.location.hash.replace(/^#/, '')
    const rawSearch = window.location.search.replace(/^\?/, '')
    const raw = rawHash.includes('=') ? rawHash : rawSearch
    if (!raw) return null

    const params = new URLSearchParams(raw)
    const q = (params.get('q') || params.get('address') || '').trim()
    const lat = Number(params.get('lat') || 0)
    const lng = Number(params.get('lng') || 0)
    const city = (params.get('city') || '').trim()
    const county = (params.get('county') || '').trim()
    const r = Number(params.get('r') || params.get('radius') || 0)
    const d = Number(params.get('d') || params.get('days') || 0)

    if (!q && (!lat || !lng)) return null

    const label = q || (city ? `${city}, TX` : `${lat.toFixed(3)}, ${lng.toFixed(3)}`)
    return {
      place: {
        label,
        city,
        county,
        lat: Number.isFinite(lat) ? lat : 0,
        lng: Number.isFinite(lng) ? lng : 0,
      },
      radius: r > 0 && r <= 50 ? r : 5,
      days: d > 0 && d <= 730 ? d : 180,
    }
  } catch {
    return null
  }
}

export function syncSearchToUrl(state: PersistedSearch) {
  try {
    const params = new URLSearchParams()
    if (state.place.label) params.set('q', state.place.label)
    if (state.place.lat && state.place.lng) {
      params.set('lat', state.place.lat.toFixed(5))
      params.set('lng', state.place.lng.toFixed(5))
    }
    if (state.place.city) params.set('city', state.place.city)
    if (state.place.county) params.set('county', state.place.county)
    params.set('r', String(state.radius))
    params.set('d', String(state.days))

    const nextHash = `#${params.toString()}`
    if (window.location.hash !== nextHash) {
      window.history.replaceState(null, '', nextHash)
    }
  } catch {
    // ignore history errors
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

export function cleanBrandName(title: string, city?: string): string {
  let name = title.trim()
  // Remove store numbers like "#6121" or "(02)"
  name = name.replace(/\s*#\d+\b/g, '')
  name = name.replace(/\s*\(\d+\)\s*/g, ' ')
  // Remove trailing "- Leander, TX", "- Austin", ", Leander"
  if (city) {
    const escapedCity = city.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
    name = name.replace(new RegExp(`\\s*[-,]\\s*${escapedCity}(?:,?\\s*TX)?\\s*$`, 'i'), '')
  }
  name = name.replace(/\s*[-,]?\s*\bTX\b\s*$/i, '')
  // Remove legal suffixes & construction suffixes
  name = name.replace(/\b(LLC|L\.L\.C\.|Inc\.?|Corp\.?|Ltd\.?|LP|LLP|PLLC)\b/gi, '')
  name = name.replace(/\s*[-,]?\s*\b(Phase\s+\w+|Bldg\.?\s+\w+|Building\s+\w+|Suite\s+\w+|Ste\.?\s+\w+|Fresh Wave\s+\w+)\b/gi, '')
  name = name.replace(/\s{2,}/g, ' ').replace(/[-,\s]+$/g, '').trim()
  return name || title.trim()
}

export function buildLearnMoreUrl(item: Development): string {
  const brand = cleanBrandName(item.title, item.city)
  const wordCount = brand.split(/\s+/).filter(Boolean).length

  let hint = ''
  if (wordCount <= 2) {
    switch (item.category) {
      case 'food_drink':
        hint = 'restaurant'
        break
      case 'retail':
        hint = 'store'
        break
      case 'entertainment':
        hint = item.city ? `${item.city} TX` : 'Texas'
        break
      case 'fitness_medical':
        hint = 'clinic fitness'
        break
      default:
        hint = item.city ? `${item.city} TX` : 'Texas'
    }
  } else if (item.city && !brand.toLowerCase().includes(item.city.toLowerCase())) {
    hint = `${item.city} TX`
  }

  const query = hint ? `${brand} ${hint}` : brand
  return `https://www.google.com/search?q=${encodeURIComponent(query)}`
}

