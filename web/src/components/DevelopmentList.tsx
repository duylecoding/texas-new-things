import { Calendar, ExternalLink, Loader2, MapPin, Building2 } from 'lucide-react'
import { CATEGORY_META, type Development } from '../types'
import { buildLearnMoreUrl, formatCurrency, formatDateShort } from '../api'

export type SortKey = 'newest' | 'closest' | 'budget'

interface DevelopmentListProps {
  items: Development[]
  totalCount: number
  loading: boolean
  error: string | null
  warnings?: string[]
  sortBy: SortKey
  onSortChange: (s: SortKey) => void
  selectedId: string | null
  hoveredId: string | null
  onSelect: (item: Development) => void
  onHover: (id: string | null) => void
}

export function DevelopmentList({
  items,
  totalCount,
  loading,
  error,
  warnings,
  sortBy,
  onSortChange,
  selectedId,
  hoveredId,
  onSelect,
  onHover,
}: DevelopmentListProps) {
  return (
    <aside className="feed-pane" aria-label="Upcoming developments feed">
      <div className="feed-header">
        <span>
          Showing <strong>{items.length}</strong>
          {totalCount !== items.length ? ` of ${totalCount}` : ''} filings
        </span>
        <div className="feed-sort">
          <label htmlFor="sort-select">Sort</label>
          <select
            id="sort-select"
            value={sortBy}
            onChange={(e) => onSortChange(e.target.value as SortKey)}
          >
            <option value="newest">Newest Filed</option>
            <option value="closest">Closest First</option>
            <option value="budget">Highest Budget</option>
          </select>
        </div>
      </div>

      {warnings && warnings.length > 0 && (
        <div className="warning-banner">{warnings.join(' · ')}</div>
      )}

      <div className="feed-list">
        {loading && items.length === 0 ? (
          <div className="state-panel">
            <Loader2 size={28} color="#c84b24" className="spinner" />
            <h3>Pulling live Texas filings…</h3>
            <p>
              Querying TDLR Architectural Barriers &amp; TABC Open Data and geocoding project
              addresses.
            </p>
          </div>
        ) : error ? (
          <div className="state-panel">
            <h3>Couldn&apos;t load filings</h3>
            <p>{error}</p>
          </div>
        ) : items.length === 0 ? (
          <div className="state-panel">
            <Building2 size={28} color="#7a838f" />
            <h3>No matching developments</h3>
            <p>
              Try turning off <strong>Curated</strong>, expanding the radius, or clearing the
              keyword filter.
            </p>
          </div>
        ) : (
          items.map((item) => {
            const cat = CATEGORY_META[item.category] ?? CATEGORY_META.mixed_use
            const isSelected = item.id === selectedId || item.id === hoveredId
            return (
              <article
                key={item.id}
                className={`dev-card ${isSelected ? 'selected' : ''}`}
                onClick={() => onSelect(item)}
                onMouseEnter={() => onHover(item.id)}
                onMouseLeave={() => onHover(null)}
              >
                <div className="card-top">
                  <div className="card-badges">
                    <span
                      className="cat-badge"
                      style={{ color: cat.color, backgroundColor: cat.bg }}
                    >
                      {cat.label}
                    </span>
                    <span
                      className={`source-badge ${
                        item.source === 'tabc_pending' ? 'pending' : ''
                      }`}
                    >
                      {item.sourceLabel}
                    </span>
                  </div>
                  <span className="card-distance">
                    {item.approximateLocation
                      ? `~${item.city}`
                      : `${item.distanceMiles.toFixed(1)} mi`}
                  </span>
                </div>

                <h2 className="card-title">{item.title}</h2>
                {item.subtitle && <div className="card-subtitle">{item.subtitle}</div>}

                <div className="card-address">
                  <MapPin size={13} color="#7a838f" />
                  <span>
                    {item.address ? `${item.address}, ${item.city}` : `${item.city}, TX`}
                  </span>
                </div>

                {item.scopeOfWork && <p className="card-scope">{item.scopeOfWork}</p>}

                <div className="card-meta-row">
                  {item.estimatedCost ? (
                    <span className="cost">{formatCurrency(item.estimatedCost)}</span>
                  ) : null}
                  {item.squareFootage ? <span>{item.squareFootage}</span> : null}
                  <span>
                    <Calendar
                      size={11}
                      style={{ verticalAlign: '-1px', marginRight: 4 }}
                    />
                    Filed {formatDateShort(item.filedDate)}
                  </span>
                  {item.completionDate ? (
                    <span>Est. {item.completionDate}</span>
                  ) : null}
                  <a
                    href={buildLearnMoreUrl(item)}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="learn-more-link"
                    onClick={(e) => e.stopPropagation()}
                    title={`Search what ${item.title} is`}
                  >
                    <span>What is this?</span>
                    <ExternalLink size={11} />
                  </a>
                </div>
              </article>
            )
          })
        )}
      </div>
    </aside>
  )
}
