import { Filter, Search, Sparkles } from 'lucide-react'
import { CATEGORY_META, type Category } from '../types'

interface FilterBarProps {
  curatedOnly: boolean
  onToggleCurated: () => void
  selectedCategory: Category | 'all'
  onSelectCategory: (cat: Category | 'all') => void
  sourceFilter: 'all' | 'tdlr' | 'tabc' | 'comptroller' | 'city_gis'
  onSelectSource: (src: 'all' | 'tdlr' | 'tabc' | 'comptroller' | 'city_gis') => void
  keyword: string
  onKeywordChange: (val: string) => void
  categoryCounts: Record<string, number>
}

const ORDERED_CATEGORIES: Category[] = [
  'food_drink',
  'retail',
  'entertainment',
  'fitness_medical',
  'mixed_use',
  'office_industrial',
  'civic_other',
]

export function FilterBar({
  curatedOnly,
  onToggleCurated,
  selectedCategory,
  onSelectCategory,
  sourceFilter,
  onSelectSource,
  keyword,
  onKeywordChange,
  categoryCounts,
}: FilterBarProps) {
  return (
    <div className="filter-bar" role="region" aria-label="Development filters">
      <button
        id="curated-toggle-btn"
        type="button"
        className={`chip ${curatedOnly ? 'active' : ''}`}
        onClick={onToggleCurated}
        title="Hide industrial warehouses, utilities, and schools"
      >
        <Sparkles size={13} />
        <span>Curated</span>
      </button>

      <div className="filter-divider" />

      <button
        id="cat-all-btn"
        type="button"
        className={`chip ${selectedCategory === 'all' ? 'active' : ''}`}
        onClick={() => onSelectCategory('all')}
      >
        <span>All</span>
      </button>

      {ORDERED_CATEGORIES.map((cat) => {
        const meta = CATEGORY_META[cat]
        if (curatedOnly && !meta.highlight) return null
        const count = categoryCounts[cat] ?? 0
        return (
          <button
            key={cat}
            id={`cat-${cat}-btn`}
            type="button"
            className={`chip ${selectedCategory === cat ? 'active' : ''}`}
            onClick={() => onSelectCategory(selectedCategory === cat ? 'all' : cat)}
          >
            <span
              className="chip-dot"
              style={{
                backgroundColor: selectedCategory === cat ? '#ffffff' : meta.color,
              }}
            />
            <span>{meta.label}</span>
            <span className="chip-count">{count}</span>
          </button>
        )
      })}

      <div className="filter-divider" />

      <button
        id="source-all-btn"
        type="button"
        className={`chip ${sourceFilter === 'all' ? 'active' : ''}`}
        onClick={() => onSelectSource('all')}
      >
        <Filter size={12} />
        <span>All Sources</span>
      </button>
      <button
        id="source-tdlr-btn"
        type="button"
        className={`chip ${sourceFilter === 'tdlr' ? 'active' : ''}`}
        onClick={() => onSelectSource(sourceFilter === 'tdlr' ? 'all' : 'tdlr')}
      >
        <span>TDLR Build</span>
      </button>
      <button
        id="source-tabc-btn"
        type="button"
        className={`chip ${sourceFilter === 'tabc' ? 'active' : ''}`}
        onClick={() => onSelectSource(sourceFilter === 'tabc' ? 'all' : 'tabc')}
      >
        <span>TABC Alcohol</span>
      </button>
      <button
        id="source-comptroller-btn"
        type="button"
        className={`chip ${sourceFilter === 'comptroller' ? 'active' : ''}`}
        onClick={() =>
          onSelectSource(sourceFilter === 'comptroller' ? 'all' : 'comptroller')
        }
      >
        <span>Sales Tax</span>
      </button>
      <button
        id="source-gis-btn"
        type="button"
        className={`chip ${sourceFilter === 'city_gis' ? 'active' : ''}`}
        onClick={() => onSelectSource(sourceFilter === 'city_gis' ? 'all' : 'city_gis')}
      >
        <span>City GIS</span>
      </button>

      <div className="filter-search">
        <Search size={13} color="#7a838f" />
        <input
          id="keyword-filter-input"
          type="text"
          value={keyword}
          onChange={(e) => onKeywordChange(e.target.value)}
          placeholder="Filter by name, street..."
          aria-label="Filter filings by keyword"
        />
      </div>
    </div>
  )
}
