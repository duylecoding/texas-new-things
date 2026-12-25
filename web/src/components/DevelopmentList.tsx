import { useState } from 'react'
import { Calendar, ExternalLink, Loader2, MapPin, Building2, Newspaper } from 'lucide-react'
import { CATEGORY_META, type Development, type NewsArticle } from '../types'
import { buildLearnMoreUrl, formatCurrency, formatDateShort } from '../api'

export type SortKey = 'newest' | 'closest' | 'budget'

interface DevelopmentListProps {
  items: Development[]
  totalCount: number
  news: NewsArticle[]
  newsLoading: boolean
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
  news,
  newsLoading,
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
  const [activeTab, setActiveTab] = useState<'filings' | 'news'>('filings')

  return (
    <aside className="feed-pane" aria-label="Upcoming developments feed">
      <div className="feed-tabs" role="tablist">
        <button
          id="tab-filings-btn"
          type="button"
          role="tab"
          aria-selected={activeTab === 'filings'}
          className={`feed-tab ${activeTab === 'filings' ? 'active' : ''}`}
          onClick={() => setActiveTab('filings')}
        >
          <span>Filings</span>
          <span className="tab-count">{items.length}</span>
        </button>
        <button
          id="tab-news-btn"
          type="button"
          role="tab"
          aria-selected={activeTab === 'news'}
          className={`feed-tab ${activeTab === 'news' ? 'active' : ''}`}
          onClick={() => setActiveTab('news')}
        >
          <Newspaper size={13} />
          <span>Local Buzz</span>
          <span className="tab-count">{news.length}</span>
        </button>
      </div>

      {activeTab === 'filings' ? (
        <>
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
                  Querying TDLR, TABC, Texas Comptroller &amp; City GIS and geocoding project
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
                        {item.filedDate
                          ? `Filed ${formatDateShort(item.filedDate)}`
                          : 'City Map · Ongoing'}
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
        </>
      ) : (
        <div className="feed-list">
          <div className="news-intro">
            Early restaurant, retail &amp; developer announcements from{' '}
            <strong>Community Impact</strong>, <strong>Eater</strong>,{' '}
            <strong>CultureMap</strong>, and <strong>Business Journal</strong> — often months before
            construction permits are filed.
          </div>

          {newsLoading && news.length === 0 ? (
            <div className="state-panel">
              <Loader2 size={24} color="#c84b24" className="spinner" />
              <h3>Loading local development news…</h3>
            </div>
          ) : news.length === 0 ? (
            <div className="state-panel">
              <Newspaper size={26} color="#7a838f" />
              <h3>No local news loaded yet</h3>
              <p>Local buzz refreshes automatically with the weekly Texas snapshot.</p>
            </div>
          ) : (
            news.map((article) => (
              <a
                key={article.id}
                href={article.url}
                target="_blank"
                rel="noopener noreferrer"
                className="news-card"
              >
                <div className="news-card-meta">
                  <span className="source-badge">{article.source}</span>
                  {article.publishedAt && (
                    <span className="card-distance">{formatDateShort(article.publishedAt)}</span>
                  )}
                </div>
                <h3 className="news-card-title">{article.title}</h3>
                <div className="news-card-cta">
                  <span>Read story</span>
                  <ExternalLink size={12} />
                </div>
              </a>
            ))
          )}
        </div>
      )}
    </aside>
  )
}
