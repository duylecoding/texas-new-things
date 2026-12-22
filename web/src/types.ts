export type Category =
  | 'food_drink'
  | 'retail'
  | 'entertainment'
  | 'fitness_medical'
  | 'mixed_use'
  | 'office_industrial'
  | 'civic_other'

export type Source = 'tdlr' | 'tabc_pending' | 'tabc_active' | 'comptroller' | 'city_gis'

export interface LocationSuggestion {
  label: string
  name: string
  city: string
  county: string
  state: string
  zip?: string
  lat: number
  lng: number
}

export interface Development {
  id: string
  source: Source
  sourceLabel: string
  title: string
  subtitle?: string
  category: Category
  categoryLabel: string
  isHighlight: boolean
  address: string
  city: string
  county?: string
  zip?: string
  lat: number
  lng: number
  approximateLocation: boolean
  distanceMiles: number
  filedDate: string
  startDate?: string
  completionDate?: string
  estimatedCost?: number
  squareFootage?: string
  workType?: string
  status?: string
  scopeOfWork?: string
  owner?: string
  tenant?: string
  designFirm?: string
  licenseType?: string
  brochureUrl?: string
  sourceUrl: string
}

export interface NewsArticle {
  id: string
  title: string
  source: string
  publishedAt: string
  url: string
  metro: string
}

export interface SearchMeta {
  queryAddress: string
  resolvedLabel: string
  city: string
  county: string
  lat: number
  lng: number
  radiusMiles: number
  days: number
  totalFound: number
  tdlrCount: number
  tabcCount: number
  cached: boolean
  fetchMillis: number
  generatedAt: string
  warnings?: string[]
}

export interface DevelopmentsResponse {
  meta: SearchMeta
  items: Development[]
}

export interface SavedPlace {
  label: string
  city: string
  county: string
  lat: number
  lng: number
}

export const CATEGORY_META: Record<
  Category,
  { label: string; color: string; bg: string; highlight: boolean }
> = {
  food_drink: {
    label: 'Food & Drink',
    color: '#C84B24',
    bg: '#FDF0EB',
    highlight: true,
  },
  retail: {
    label: 'Retail & Shops',
    color: '#1D4ED8',
    bg: '#EFF4FF',
    highlight: true,
  },
  entertainment: {
    label: 'Entertainment',
    color: '#0F766E',
    bg: '#ECFAFA',
    highlight: true,
  },
  fitness_medical: {
    label: 'Fitness & Medical',
    color: '#047857',
    bg: '#ECFDF5',
    highlight: true,
  },
  mixed_use: {
    label: 'Mixed-Use & Dev',
    color: '#B45309',
    bg: '#FEF7EC',
    highlight: true,
  },
  office_industrial: {
    label: 'Office & Industrial',
    color: '#475569',
    bg: '#F1F5F9',
    highlight: false,
  },
  civic_other: {
    label: 'Civic & Other',
    color: '#6B6560',
    bg: '#F3F2EF',
    highlight: false,
  },
}

export const QUICK_PLACES: SavedPlace[] = [
  {
    label: 'Northline, Leander, TX',
    city: 'Leander',
    county: 'Williamson',
    lat: 30.5920201,
    lng: -97.8535022,
  },
  {
    label: 'The Domain, Austin, TX',
    city: 'Austin',
    county: 'Travis',
    lat: 30.4021,
    lng: -97.7253,
  },
  {
    label: 'Legacy West, Plano, TX',
    city: 'Plano',
    county: 'Collin',
    lat: 33.0816,
    lng: -96.8266,
  },
  {
    label: 'The Heights, Houston, TX',
    city: 'Houston',
    county: 'Harris',
    lat: 29.7989,
    lng: -95.3987,
  },
]
