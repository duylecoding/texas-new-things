import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  fetchDevelopments,
  fetchNews,
  loadLastSearch,
  loadSavedPlaces,
  parseSearchFromUrl,
  saveLastSearch,
  savePlaces,
  syncSearchToUrl,
} from './api'
import {
  QUICK_PLACES,
  type Category,
  type Development,
  type DevelopmentsResponse,
  type NewsArticle,
  type SavedPlace,
} from './types'
import { SearchHeader } from './components/SearchHeader'
import { FilterBar } from './components/FilterBar'
import { DevelopmentMap } from './components/DevelopmentMap'
import { DevelopmentList, type SortKey } from './components/DevelopmentList'
import { DetailDrawer } from './components/DetailDrawer'

export default function App() {
  const initial = useMemo(() => parseSearchFromUrl() ?? loadLastSearch(), [])
  const [currentPlace, setCurrentPlace] = useState<SavedPlace>(
    initial?.place ?? QUICK_PLACES[0]
  )
  const [savedPlaces, setSavedPlaces] = useState<SavedPlace[]>(() => loadSavedPlaces())
  const [radius, setRadius] = useState<number>(initial?.radius ?? 5)
  const [days, setDays] = useState<number>(initial?.days ?? 180)

  const [data, setData] = useState<DevelopmentsResponse | null>(null)
  const [news, setNews] = useState<NewsArticle[]>([])
  const [newsLoading, setNewsLoading] = useState<boolean>(false)
  const [loading, setLoading] = useState<boolean>(false)
  const [error, setError] = useState<string | null>(null)

  const [curatedOnly, setCuratedOnly] = useState<boolean>(true)
  const [selectedCategory, setSelectedCategory] = useState<Category | 'all'>('all')
  const [sourceFilter, setSourceFilter] = useState<
    'all' | 'tdlr' | 'tabc' | 'comptroller' | 'city_gis'
  >('all')
  const [keyword, setKeyword] = useState<string>('')
  const [sortBy, setSortBy] = useState<SortKey>('newest')

  const [selectedItem, setSelectedItem] = useState<Development | null>(null)
  const [hoveredId, setHoveredId] = useState<string | null>(null)

  const abortRef = useRef<AbortController | null>(null)

  const runSearch = useCallback(
    async (place: SavedPlace, rad: number, lookbackDays: number, refresh = false) => {
      abortRef.current?.abort()
      const controller = new AbortController()
      abortRef.current = controller

      setLoading(true)
      setError(null)
      try {
        const res = await fetchDevelopments(
          {
            address: place.label,
            lat: place.lat || undefined,
            lng: place.lng || undefined,
            city: place.city || undefined,
            county: place.county || undefined,
            radius: rad,
            days: lookbackDays,
            refresh,
          },
          controller.signal
        )
        setData(res)
        const resolved: SavedPlace = {
          label: res.meta.resolvedLabel || place.label,
          city: res.meta.city || place.city,
          county: res.meta.county || place.county,
          lat: res.meta.lat,
          lng: res.meta.lng,
        }
        setCurrentPlace(resolved)
        const persisted = { place: resolved, radius: rad, days: lookbackDays }
        saveLastSearch(persisted)
        syncSearchToUrl(persisted)

        setNewsLoading(true)
        fetchNews(resolved.city, resolved.county, controller.signal)
          .then((articles) => setNews(articles))
          .catch(() => {})
          .finally(() => setNewsLoading(false))
      } catch (err) {
        if ((err as Error).name === 'AbortError') return
        setError((err as Error).message || 'Failed to load Texas filings')
      } finally {
        setLoading(false)
      }
    },
    []
  )

  // Initial pull on page load (URL hash takes priority over last search)
  useEffect(() => {
    runSearch(currentPlace, radius, days, false)
    const onHashChange = () => {
      const parsed = parseSearchFromUrl()
      if (!parsed) return
      setSelectedItem(null)
      setCurrentPlace(parsed.place)
      setRadius(parsed.radius)
      setDays(parsed.days)
      runSearch(parsed.place, parsed.radius, parsed.days, false)
    }
    window.addEventListener('hashchange', onHashChange)
    return () => {
      window.removeEventListener('hashchange', onHashChange)
      abortRef.current?.abort()
    }
  }, [])

  const handleSelectPlace = (place: SavedPlace) => {
    setSelectedItem(null)
    setCurrentPlace(place)
    runSearch(place, radius, days, false)
  }

  const handleSubmitRawAddress = (address: string) => {
    setSelectedItem(null)
    const rawPlace: SavedPlace = { label: address, city: '', county: '', lat: 0, lng: 0 }
    setCurrentPlace(rawPlace)
    runSearch(rawPlace, radius, days, false)
  }

  const handleRadiusChange = (r: number) => {
    setRadius(r)
    runSearch(currentPlace, r, days, false)
  }

  const handleDaysChange = (d: number) => {
    setDays(d)
    runSearch(currentPlace, radius, d, false)
  }

  const handleToggleSave = (place: SavedPlace) => {
    setSavedPlaces((prev) => {
      const exists = prev.some((p) => p.label.toLowerCase() === place.label.toLowerCase())
      const next = exists
        ? prev.filter((p) => p.label.toLowerCase() !== place.label.toLowerCase())
        : [place, ...prev]
      savePlaces(next)
      return next
    })
  }

  const allItems = data?.items ?? []

  const matchesSource = (src: Development['source']) => {
    if (sourceFilter === 'all') return true
    if (sourceFilter === 'tdlr') return src === 'tdlr'
    if (sourceFilter === 'tabc') return src === 'tabc_pending' || src === 'tabc_active'
    if (sourceFilter === 'comptroller') return src === 'comptroller'
    return src === 'city_gis'
  }

  const categoryCounts = useMemo(() => {
    const counts: Record<string, number> = {}
    for (const item of allItems) {
      if (!matchesSource(item.source)) continue
      counts[item.category] = (counts[item.category] ?? 0) + 1
    }
    return counts
  }, [allItems, sourceFilter])

  const filteredItems = useMemo(() => {
    const kw = keyword.trim().toLowerCase()
    const list = allItems.filter((item) => {
      if (curatedOnly && !item.isHighlight) return false
      if (selectedCategory !== 'all' && item.category !== selectedCategory) return false
      if (!matchesSource(item.source)) return false
      if (kw) {
        const hay = `${item.title} ${item.subtitle ?? ''} ${item.address} ${item.city} ${
          item.scopeOfWork ?? ''
        } ${item.owner ?? ''}`.toLowerCase()
        if (!hay.includes(kw)) return false
      }
      return true
    })

    const sorted = [...list]
    if (sortBy === 'closest') {
      sorted.sort((a, b) => {
        if (a.approximateLocation !== b.approximateLocation) {
          return a.approximateLocation ? 1 : -1
        }
        return a.distanceMiles - b.distanceMiles
      })
    } else if (sortBy === 'budget') {
      sorted.sort((a, b) => (b.estimatedCost ?? 0) - (a.estimatedCost ?? 0))
    } else {
      sorted.sort((a, b) => b.filedDate.localeCompare(a.filedDate))
    }
    return sorted
  }, [allItems, curatedOnly, selectedCategory, sourceFilter, keyword, sortBy])

  const handleDrawCircle = (lat: number, lng: number, drawnRadius: number) => {
    setSelectedItem(null)
    const customPlace: SavedPlace = {
      label: `Drawn Area (${lat.toFixed(3)}, ${lng.toFixed(3)})`,
      city: currentPlace.city,
      county: currentPlace.county,
      lat,
      lng,
    }
    setCurrentPlace(customPlace)
    setRadius(drawnRadius)
    runSearch(customPlace, drawnRadius, days, false)
  }

  return (
    <div className="app-shell">
      <SearchHeader
        currentPlace={currentPlace}
        savedPlaces={savedPlaces}
        radius={radius}
        days={days}
        loading={loading}
        onSelectPlace={handleSelectPlace}
        onSubmitRawAddress={handleSubmitRawAddress}
        onToggleSave={handleToggleSave}
        onRadiusChange={handleRadiusChange}
        onDaysChange={handleDaysChange}
        onRefresh={() => runSearch(currentPlace, radius, days, true)}
      />

      <FilterBar
        curatedOnly={curatedOnly}
        onToggleCurated={() => {
          setCuratedOnly((prev) => !prev)
          setSelectedCategory('all')
        }}
        selectedCategory={selectedCategory}
        onSelectCategory={setSelectedCategory}
        sourceFilter={sourceFilter}
        onSelectSource={setSourceFilter}
        keyword={keyword}
        onKeywordChange={setKeyword}
        categoryCounts={categoryCounts}
      />

      <main className="workspace">
        <DevelopmentMap
          centerLat={data?.meta.lat ?? currentPlace.lat}
          centerLng={data?.meta.lng ?? currentPlace.lng}
          radiusMiles={radius}
          items={filteredItems}
          meta={data?.meta ?? null}
          selectedId={selectedItem?.id ?? null}
          hoveredId={hoveredId}
          onSelect={setSelectedItem}
          onHover={setHoveredId}
          onDrawCircle={handleDrawCircle}
        />

        <DevelopmentList
          items={filteredItems}
          totalCount={allItems.length}
          news={news}
          newsLoading={newsLoading}
          loading={loading}
          error={error}
          warnings={data?.meta.warnings}
          sortBy={sortBy}
          onSortChange={setSortBy}
          selectedId={selectedItem?.id ?? null}
          hoveredId={hoveredId}
          onSelect={setSelectedItem}
          onHover={setHoveredId}
        />
      </main>

      <DetailDrawer item={selectedItem} onClose={() => setSelectedItem(null)} />
    </div>
  )
}
