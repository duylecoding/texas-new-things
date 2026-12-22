import { useEffect, useRef, useState } from 'react'
import { MapPin, RefreshCw, Search, Star, Compass } from 'lucide-react'
import { fetchSuggestions } from '../api'
import { QUICK_PLACES, type LocationSuggestion, type SavedPlace } from '../types'

interface SearchHeaderProps {
  currentPlace: SavedPlace
  savedPlaces: SavedPlace[]
  radius: number
  days: number
  loading: boolean
  onSelectPlace: (place: SavedPlace) => void
  onSubmitRawAddress: (address: string) => void
  onToggleSave: (place: SavedPlace) => void
  onRadiusChange: (r: number) => void
  onDaysChange: (d: number) => void
  onRefresh: () => void
}

export function SearchHeader({
  currentPlace,
  savedPlaces,
  radius,
  days,
  loading,
  onSelectPlace,
  onSubmitRawAddress,
  onToggleSave,
  onRadiusChange,
  onDaysChange,
  onRefresh,
}: SearchHeaderProps) {
  const [inputValue, setInputValue] = useState(currentPlace.label)
  const [draftRadius, setDraftRadius] = useState(radius)
  const [open, setOpen] = useState(false)
  const [suggestions, setSuggestions] = useState<LocationSuggestion[]>([])
  const [suggestLoading, setSuggestLoading] = useState(false)
  const containerRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    setInputValue(currentPlace.label)
  }, [currentPlace.label])

  useEffect(() => {
    setDraftRadius(radius)
  }, [radius])

  useEffect(() => {
    const onDocClick = (e: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(e.target as Node)) {
        setOpen(false)
      }
    }
    document.addEventListener('mousedown', onDocClick)
    return () => document.removeEventListener('mousedown', onDocClick)
  }, [])

  useEffect(() => {
    if (!open || inputValue.trim().length < 2 || inputValue === currentPlace.label) {
      setSuggestions([])
      return
    }
    const controller = new AbortController()
    const timer = window.setTimeout(async () => {
      setSuggestLoading(true)
      try {
        const res = await fetchSuggestions(inputValue, controller.signal)
        setSuggestions(res)
      } catch {
        // ignore abort/network error
      } finally {
        setSuggestLoading(false)
      }
    }, 220)
    return () => {
      window.clearTimeout(timer)
      controller.abort()
    }
  }, [inputValue, open, currentPlace.label])

  const isStarred = savedPlaces.some(
    (p) => p.label.toLowerCase() === currentPlace.label.toLowerCase()
  )

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    setOpen(false)
    if (suggestions.length > 0) {
      const s = suggestions[0]
      onSelectPlace({
        label: s.label,
        city: s.city,
        county: s.county,
        lat: s.lat,
        lng: s.lng,
      })
    } else if (inputValue.trim()) {
      onSubmitRawAddress(inputValue.trim())
    }
  }

  return (
    <header className="top-header">
      <div className="brand">
        <div className="brand-mark" aria-hidden="true">
          TX
        </div>
        <div className="brand-text">
          <h1>Texas New Things</h1>
          <span>TDLR · TABC · Texas Sales Tax Filings</span>
        </div>
      </div>

      <div className="search-group" ref={containerRef}>
        <form onSubmit={handleSubmit} className="search-input-wrap">
          <Search size={16} className="search-icon" />
          <input
            id="address-search-input"
            className="search-input"
            type="text"
            value={inputValue}
            onFocus={() => setOpen(true)}
            onChange={(e) => {
              setInputValue(e.target.value)
              setOpen(true)
            }}
            onKeyDown={(e) => {
              if (e.key === 'Escape') setOpen(false)
            }}
            placeholder="Enter any Texas address, neighborhood, or city..."
            aria-label="Search Texas address"
            autoComplete="off"
          />
          <button
            id="save-place-btn"
            type="button"
            className={`icon-btn ${isStarred ? 'starred' : ''}`}
            onClick={() => onToggleSave(currentPlace)}
            title={isStarred ? 'Remove from saved places' : 'Save this location'}
            aria-label={isStarred ? 'Remove from saved places' : 'Save this location'}
          >
            <Star size={16} fill={isStarred ? 'currentColor' : 'none'} />
          </button>
          <button id="search-submit-btn" type="submit" className="search-submit">
            Search
          </button>
        </form>

        {open && (
          <div className="suggestions-menu" role="listbox">
            {suggestions.length > 0 && (
              <>
                <div className="suggestions-section-label">Texas Matches</div>
                {suggestions.map((s) => (
                  <button
                    key={`${s.label}-${s.lat}`}
                    type="button"
                    className="suggestion-row"
                    onClick={() => {
                      setOpen(false)
                      onSelectPlace({
                        label: s.label,
                        city: s.city,
                        county: s.county,
                        lat: s.lat,
                        lng: s.lng,
                      })
                    }}
                  >
                    <MapPin size={15} color="#c84b24" />
                    <span>{s.label}</span>
                    {s.county && <span className="sub">{s.county} Co.</span>}
                  </button>
                ))}
              </>
            )}

            {suggestLoading && (
              <div className="suggestions-section-label">Searching Texas...</div>
            )}

            {savedPlaces.length > 0 && (
              <>
                <div className="suggestions-section-label">Saved Places</div>
                {savedPlaces.map((p) => (
                  <button
                    key={`saved-${p.label}`}
                    type="button"
                    className="suggestion-row"
                    onClick={() => {
                      setOpen(false)
                      onSelectPlace(p)
                    }}
                  >
                    <Star size={14} color="#d97706" fill="#d97706" />
                    <span>{p.label}</span>
                    <span className="sub">{p.county ? `${p.county} Co.` : p.city}</span>
                  </button>
                ))}
              </>
            )}

            <div className="suggestions-section-label">Popular Texas Growth Areas</div>
            {QUICK_PLACES.map((p) => (
              <button
                key={`quick-${p.label}`}
                type="button"
                className="suggestion-row"
                onClick={() => {
                  setOpen(false)
                  onSelectPlace(p)
                }}
              >
                <Compass size={14} color="#545d69" />
                <span>{p.label}</span>
                <span className="sub">{p.county} Co.</span>
              </button>
            ))}
          </div>
        )}
      </div>

      <div className="header-controls">
        <label className="select-pill radius-slider-pill" htmlFor="radius-slider">
          <span>Radius</span>
          <input
            id="radius-slider"
            className="radius-slider"
            type="range"
            min={0.5}
            max={25}
            step={0.5}
            value={Math.min(25, Math.max(0.5, draftRadius))}
            onChange={(e) => setDraftRadius(Number(e.target.value))}
            onPointerUp={() => {
              if (draftRadius !== radius) onRadiusChange(draftRadius)
            }}
            onTouchEnd={() => {
              if (draftRadius !== radius) onRadiusChange(draftRadius)
            }}
            onKeyUp={(e) => {
              if (
                ['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown', 'Home', 'End'].includes(
                  e.key
                ) &&
                draftRadius !== radius
              ) {
                onRadiusChange(draftRadius)
              }
            }}
            aria-label="Search radius in miles"
          />
          <span className="radius-value">
            {Number.isInteger(draftRadius) ? `${draftRadius} mi` : `${draftRadius.toFixed(1)} mi`}
          </span>
        </label>

        <label className="select-pill" htmlFor="days-select">
          <span>Filed</span>
          <select
            id="days-select"
            value={days}
            onChange={(e) => onDaysChange(Number(e.target.value))}
          >
            <option value={90}>Last 90d</option>
            <option value={180}>Last 6m</option>
            <option value={365}>Last 1y</option>
          </select>
        </label>

        <button
          id="refresh-btn"
          type="button"
          className="refresh-btn"
          onClick={onRefresh}
          disabled={loading}
          title="Pull fresh data from TDLR and TABC"
        >
          <RefreshCw size={14} className={loading ? 'spinner' : ''} />
          <span>{loading ? 'Pulling...' : 'Refresh'}</span>
        </button>
      </div>
    </header>
  )
}
