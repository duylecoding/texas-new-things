import { ExternalLink, MapPin, Search, X } from 'lucide-react'
import { CATEGORY_META, type Development } from '../types'
import { buildLearnMoreUrl, cleanBrandName, formatCurrency, formatDateShort } from '../api'

interface DetailDrawerProps {
  item: Development | null
  onClose: () => void
}

export function DetailDrawer({ item, onClose }: DetailDrawerProps) {
  if (!item) return null

  const cat = CATEGORY_META[item.category] ?? CATEGORY_META.mixed_use
  const fullAddress = item.address
    ? `${item.address}, ${item.city}, TX ${item.zip ?? ''}`.trim()
    : `${item.title}, ${item.city}, TX`
  const mapsUrl = `https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(fullAddress)}`

  return (
    <div
      className="detail-backdrop"
      role="dialog"
      aria-modal="true"
      aria-labelledby="drawer-title"
      onClick={onClose}
    >
      <div className="detail-drawer" onClick={(e) => e.stopPropagation()}>
        <div className="drawer-header">
          <div>
            <div className="card-badges">
              <span
                className="cat-badge"
                style={{ color: cat.color, backgroundColor: cat.bg }}
              >
                {cat.label}
              </span>
              <span
                className={`source-badge ${item.source === 'tabc_pending' ? 'pending' : ''}`}
              >
                {item.sourceLabel}
              </span>
            </div>
            <h2 id="drawer-title">{item.title}</h2>
            {item.subtitle && <div className="card-subtitle">{item.subtitle}</div>}
          </div>
          <button
            id="close-drawer-btn"
            type="button"
            className="icon-btn"
            onClick={onClose}
            aria-label="Close project details"
          >
            <X size={18} />
          </button>
        </div>

        <div className="drawer-body">
          <div className="drawer-stats">
            <div className="stat-box">
              <div className="label">Est. Cost</div>
              <div className="value">
                {item.estimatedCost ? formatCurrency(item.estimatedCost) : 'N/A'}
              </div>
            </div>
            <div className="stat-box">
              <div className="label">Size</div>
              <div className="value">{item.squareFootage || 'N/A'}</div>
            </div>
            <div className="stat-box">
              <div className="label">Filed Date</div>
              <div className="value">{formatDateShort(item.filedDate) || 'Ongoing'}</div>
            </div>
            <div className="stat-box">
              <div className="label">Est. Completion</div>
              <div className="value">{item.completionDate || item.status || 'TBD'}</div>
            </div>
          </div>

          {item.scopeOfWork && (
            <div className="drawer-section">
              <h3>Scope of Work</h3>
              <p>{item.scopeOfWork}</p>
            </div>
          )}

          <div className="drawer-section">
            <h3>Filing Details</h3>
            <dl className="detail-dl">
              <dt>Address</dt>
              <dd>{fullAddress}</dd>

              {item.workType && (
                <>
                  <dt>Work Type</dt>
                  <dd>{item.workType}</dd>
                </>
              )}

              {item.startDate && (
                <>
                  <dt>Est. Start</dt>
                  <dd>{item.startDate}</dd>
                </>
              )}

              {item.status && (
                <>
                  <dt>Status</dt>
                  <dd>{item.status}</dd>
                </>
              )}

              {item.owner && (
                <>
                  <dt>Owner</dt>
                  <dd>{item.owner}</dd>
                </>
              )}

              {item.tenant && (
                <>
                  <dt>Tenant</dt>
                  <dd>{item.tenant}</dd>
                </>
              )}

              {item.designFirm && (
                <>
                  <dt>Design Firm</dt>
                  <dd>{item.designFirm}</dd>
                </>
              )}

              {item.licenseType && (
                <>
                  <dt>License Type</dt>
                  <dd>{item.licenseType}</dd>
                </>
              )}

              {item.brochureUrl && (
                <>
                  <dt>Brochure</dt>
                  <dd>
                    <a
                      href={item.brochureUrl}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="drawer-inline-link"
                    >
                      Leasing Flyer / Brochure ↗
                    </a>
                  </dd>
                </>
              )}

              <dt>Distance</dt>
              <dd>
                {item.approximateLocation
                  ? `Approximate location in ${item.city}`
                  : `${item.distanceMiles.toFixed(1)} miles away`}
              </dd>
            </dl>
          </div>
        </div>

        <div className="drawer-actions">
          <a
            href={buildLearnMoreUrl(item)}
            target="_blank"
            rel="noopener noreferrer"
            className="btn-secondary"
            title={`Look up ${cleanBrandName(item.title, item.city)}`}
          >
            <Search size={14} />
            <span>What is this?</span>
          </a>
          <a
            href={mapsUrl}
            target="_blank"
            rel="noopener noreferrer"
            className="btn-secondary"
          >
            <MapPin size={14} />
            <span>Maps</span>
          </a>
          <a
            href={item.sourceUrl}
            target="_blank"
            rel="noopener noreferrer"
            className="btn-primary"
          >
            <ExternalLink size={14} />
            <span>Filing</span>
          </a>
        </div>
      </div>
    </div>
  )
}
