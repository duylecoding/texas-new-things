import { useEffect, useMemo, useRef, useState } from 'react'
import L from 'leaflet'
import { ChevronRight, CircleDashed, MapPin, X } from 'lucide-react'
import { CATEGORY_META, type Development, type SearchMeta } from '../types'
import { formatCurrency, formatDateShort } from '../api'

interface DevelopmentMapProps {
  centerLat: number
  centerLng: number
  radiusMiles: number
  items: Development[]
  meta: SearchMeta | null
  selectedId: string | null
  hoveredId: string | null
  onSelect: (item: Development) => void
  onHover: (id: string | null) => void
  onDrawCircle: (lat: number, lng: number, radiusMiles: number) => void
}

interface PinGroup {
  key: string
  lat: number
  lng: number
  items: Development[]
}

export function DevelopmentMap({
  centerLat,
  centerLng,
  radiusMiles,
  items,
  meta,
  selectedId,
  hoveredId,
  onSelect,
  onHover,
  onDrawCircle,
}: DevelopmentMapProps) {
  const mapElRef = useRef<HTMLDivElement>(null)
  const mapRef = useRef<L.Map | null>(null)
  const layerGroupRef = useRef<L.LayerGroup | null>(null)
  const markersRef = useRef<Map<string, L.Marker>>(new Map())

  const [activeClusterKey, setActiveClusterKey] = useState<string | null>(null)
  const [drawMode, setDrawMode] = useState(false)
  const [liveDrawRadius, setLiveDrawRadius] = useState<number | null>(null)
  const onDrawCircleRef = useRef(onDrawCircle)
  onDrawCircleRef.current = onDrawCircle

  // Group exact-geocoded items sharing the same building/address (~11m precision)
  const pinGroups = useMemo<PinGroup[]>(() => {
    const map = new Map<string, PinGroup>()
    for (const item of items) {
      if (item.approximateLocation || !item.lat || !item.lng) continue
      const key = `${item.lat.toFixed(4)},${item.lng.toFixed(4)}`
      const existing = map.get(key)
      if (existing) {
        existing.items.push(item)
      } else {
        map.set(key, { key, lat: item.lat, lng: item.lng, items: [item] })
      }
    }
    return Array.from(map.values())
  }, [items])

  const activeCluster = useMemo(
    () => (activeClusterKey ? pinGroups.find((g) => g.key === activeClusterKey) ?? null : null),
    [activeClusterKey, pinGroups]
  )

  // Map each item ID to its group key so hover/select highlights the right pin
  const itemToGroupKey = useMemo(() => {
    const m = new Map<string, string>()
    for (const g of pinGroups) {
      for (const it of g.items) {
        m.set(it.id, g.key)
      }
    }
    return m
  }, [pinGroups])

  // Close cluster popout on Escape
  useEffect(() => {
    if (!activeClusterKey) return
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setActiveClusterKey(null)
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [activeClusterKey])

  // Initialize Leaflet map once
  useEffect(() => {
    if (!mapElRef.current || mapRef.current) return
    const map = L.map(mapElRef.current, {
      center: [centerLat, centerLng],
      zoom: 12,
      zoomControl: true,
    })

    L.tileLayer(
      'https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Light_Gray_Base/MapServer/tile/{z}/{y}/{x}',
      {
        attribution: 'Tiles &copy; Esri',
        maxZoom: 16,
      }
    ).addTo(map)
    L.tileLayer(
      'https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Light_Gray_Reference/MapServer/tile/{z}/{y}/{x}',
      {
        maxZoom: 16,
        pane: 'overlayPane',
      }
    ).addTo(map)

    map.on('click', () => setActiveClusterKey(null))

    layerGroupRef.current = L.layerGroup().addTo(map)
    mapRef.current = map

    return () => {
      map.remove()
      mapRef.current = null
      layerGroupRef.current = null
    }
  }, [])

  const makePinIcon = (group: PinGroup, isActive: boolean) => {
    if (group.items.length === 1) {
      const item = group.items[0]
      const cat = CATEGORY_META[item.category] ?? CATEGORY_META.mixed_use
      return L.divIcon({
        className: '',
        html: `<div class="tnt-marker-pin ${isActive ? 'active' : ''}" style="background:${cat.color};"></div>`,
        iconSize: [16, 16],
        iconAnchor: [8, 8],
      })
    }
    return L.divIcon({
      className: '',
      html: `<div class="tnt-cluster-pin ${isActive ? 'active' : ''}">${group.items.length}</div>`,
      iconSize: [28, 28],
      iconAnchor: [14, 14],
    })
  }

  // Update center, radius circle, and markers
  useEffect(() => {
    const map = mapRef.current
    const groupLayer = layerGroupRef.current
    if (!map || !groupLayer) return

    groupLayer.clearLayers()
    markersRef.current.clear()

    const radiusMeters = radiusMiles * 1609.34
    const circle = L.circle([centerLat, centerLng], {
      radius: radiusMeters,
      color: '#c84b24',
      weight: 1.5,
      dashArray: '6 6',
      fillColor: '#c84b24',
      fillOpacity: 0.04,
      interactive: false,
    }).addTo(groupLayer)

    const homeIcon = L.divIcon({
      className: '',
      html: `<div class="tnt-home-pin"></div>`,
      iconSize: [18, 18],
      iconAnchor: [9, 9],
    })
    L.marker([centerLat, centerLng], { icon: homeIcon, zIndexOffset: 500 })
      .bindTooltip(meta?.resolvedLabel || 'Searched Location', {
        direction: 'top',
        offset: [0, -10],
      })
      .addTo(groupLayer)

    pinGroups.forEach((group) => {
      const isActive =
        group.key === activeClusterKey ||
        group.items.some((it) => it.id === selectedId || it.id === hoveredId)

      let tooltipHtml: string
      if (group.items.length === 1) {
        const item = group.items[0]
        const cat = CATEGORY_META[item.category] ?? CATEGORY_META.mixed_use
        const costStr = item.estimatedCost ? ` · ${formatCurrency(item.estimatedCost)}` : ''
        tooltipHtml = `<strong>${item.title}</strong><br/><span style="color:#545d69">${cat.label}${costStr}</span>`
      } else {
        const preview = group.items
          .slice(0, 3)
          .map((it) => it.title)
          .join(', ')
        const more = group.items.length > 3 ? ` +${group.items.length - 3} more` : ''
        tooltipHtml = `<strong>${group.items.length} filings at this location</strong><br/><span style="color:#545d69">${preview}${more}</span>`
      }

      const marker = L.marker([group.lat, group.lng], {
        icon: makePinIcon(group, isActive),
        zIndexOffset: isActive ? 900 : group.items.length > 1 ? 300 : 100,
      })
        .bindTooltip(tooltipHtml, {
          direction: 'top',
          offset: [0, group.items.length > 1 ? -14 : -10],
        })
        .on('click', (e) => {
          L.DomEvent.stopPropagation(e)
          if (group.items.length === 1) {
            setActiveClusterKey(null)
            onSelect(group.items[0])
          } else {
            setActiveClusterKey((prev) => (prev === group.key ? null : group.key))
            map.panTo([group.lat, group.lng], { animate: true, duration: 0.3 })
          }
        })
        .on('mouseover', () => {
          if (group.items.length === 1) onHover(group.items[0].id)
        })
        .on('mouseout', () => {
          if (group.items.length === 1) onHover(null)
        })
        .addTo(groupLayer)

      markersRef.current.set(group.key, marker)
    })

    const bounds = circle.getBounds()
    if (bounds.isValid()) {
      map.fitBounds(bounds, { padding: [26, 26], maxZoom: 13 })
    }
  }, [centerLat, centerLng, radiusMiles, pinGroups])

  // Lightweight marker active-state highlight without resetting map zoom
  useEffect(() => {
    pinGroups.forEach((group) => {
      const marker = markersRef.current.get(group.key)
      if (!marker) return
      const isActive =
        group.key === activeClusterKey ||
        group.items.some((it) => it.id === selectedId || it.id === hoveredId)
      marker.setIcon(makePinIcon(group, isActive))
      marker.setZIndexOffset(isActive ? 900 : group.items.length > 1 ? 300 : 100)
    })
  }, [selectedId, hoveredId, activeClusterKey, pinGroups])

  // Pan smoothly to selected marker
  useEffect(() => {
    if (!selectedId || !mapRef.current) return
    const gKey = itemToGroupKey.get(selectedId)
    if (!gKey) return
    const marker = markersRef.current.get(gKey)
    if (marker) {
      mapRef.current.panTo(marker.getLatLng(), { animate: true, duration: 0.35 })
    }
  }, [selectedId, itemToGroupKey])

  // Interactive click-and-drag circle drawing on the map
  useEffect(() => {
    const map = mapRef.current
    if (!map) return
    const container = map.getContainer()

    if (!drawMode) {
      map.dragging.enable()
      container.style.cursor = ''
      setLiveDrawRadius(null)
      return
    }

    map.dragging.disable()
    container.style.cursor = 'crosshair'
    setActiveClusterKey(null)

    let startLatLng: L.LatLng | null = null
    let previewCircle: L.Circle | null = null
    let centerDot: L.CircleMarker | null = null

    const onMouseDown = (e: L.LeafletMouseEvent) => {
      startLatLng = e.latlng
      centerDot = L.circleMarker(startLatLng, {
        radius: 5,
        color: '#ffffff',
        weight: 2,
        fillColor: '#c84b24',
        fillOpacity: 1,
        interactive: false,
      }).addTo(map)
      previewCircle = L.circle(startLatLng, {
        radius: 200,
        color: '#c84b24',
        weight: 2,
        dashArray: '6 5',
        fillColor: '#c84b24',
        fillOpacity: 0.1,
        interactive: false,
      }).addTo(map)
      setLiveDrawRadius(0.2)
    }

    const onMouseMove = (e: L.LeafletMouseEvent) => {
      if (!startLatLng || !previewCircle) return
      const meters = startLatLng.distanceTo(e.latlng)
      const miles = Math.min(30, Math.max(0.5, meters / 1609.34))
      previewCircle.setRadius(miles * 1609.34)
      setLiveDrawRadius(Math.round(miles * 10) / 10)
    }

    const finishDraw = (e: L.LeafletMouseEvent) => {
      if (!startLatLng) return
      const meters = startLatLng.distanceTo(e.latlng)
      const miles = Math.min(30, Math.max(0.5, Math.round((meters / 1609.34) * 2) / 2))
      const lat = startLatLng.lat
      const lng = startLatLng.lng

      if (previewCircle) map.removeLayer(previewCircle)
      if (centerDot) map.removeLayer(centerDot)
      startLatLng = null
      previewCircle = null
      centerDot = null

      setDrawMode(false)
      setLiveDrawRadius(null)
      onDrawCircleRef.current(lat, lng, miles)
    }

    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        if (previewCircle) map.removeLayer(previewCircle)
        if (centerDot) map.removeLayer(centerDot)
        setDrawMode(false)
      }
    }

    map.on('mousedown', onMouseDown)
    map.on('mousemove', onMouseMove)
    map.on('mouseup', finishDraw)
    window.addEventListener('keydown', onKeyDown)

    return () => {
      map.off('mousedown', onMouseDown)
      map.off('mousemove', onMouseMove)
      map.off('mouseup', finishDraw)
      window.removeEventListener('keydown', onKeyDown)
      if (previewCircle) map.removeLayer(previewCircle)
      if (centerDot) map.removeLayer(centerDot)
      map.dragging.enable()
      container.style.cursor = ''
    }
  }, [drawMode])

  const pinnedCount = useMemo(
    () => pinGroups.reduce((sum, g) => sum + g.items.length, 0),
    [pinGroups]
  )

  return (
    <section className="map-pane" aria-label="Interactive Texas development map">
      <div className="map-overlay-pill">
        <strong>{meta?.resolvedLabel || 'Texas'}</strong>
        <span>{pinnedCount} pinned</span>
        {meta && (
          <span className="mono">
            {meta.cached
              ? `cached · ${meta.fetchMillis}ms`
              : `${(meta.fetchMillis / 1000).toFixed(1)}s`}
          </span>
        )}
      </div>

      <button
        id="draw-circle-btn"
        type="button"
        className={`map-draw-btn ${drawMode ? 'active' : ''}`}
        onClick={() => setDrawMode((prev) => !prev)}
        title="Click and drag on the map to draw a custom search circle"
      >
        <CircleDashed size={15} />
        <span>
          {drawMode
            ? liveDrawRadius !== null
              ? `Radius: ${liveDrawRadius.toFixed(1)} mi`
              : 'Drag on map… (Esc to cancel)'
            : 'Draw Circle'}
        </span>
      </button>

      <div id="development-map" ref={mapElRef} className="map-container" />

      {activeCluster && (
        <div
          id="cluster-popout"
          className="cluster-popout"
          role="dialog"
          aria-label={`${activeCluster.items.length} filings at this location`}
        >
          <div className="cluster-popout-header">
            <div>
              <div className="cluster-popout-title">
                {activeCluster.items.length} filings at this location
              </div>
              <div className="cluster-popout-addr">
                <MapPin size={12} />
                <span>
                  {activeCluster.items[0].address
                    ? `${activeCluster.items[0].address}, ${activeCluster.items[0].city}`
                    : `${activeCluster.items[0].city}, TX`}
                </span>
              </div>
            </div>
            <button
              type="button"
              className="icon-btn"
              onClick={() => setActiveClusterKey(null)}
              aria-label="Close location list"
            >
              <X size={16} />
            </button>
          </div>

          <div className="cluster-popout-list">
            {activeCluster.items.map((item) => {
              const cat = CATEGORY_META[item.category] ?? CATEGORY_META.mixed_use
              return (
                <button
                  key={item.id}
                  type="button"
                  className={`cluster-popout-item ${item.id === selectedId ? 'selected' : ''}`}
                  onClick={() => onSelect(item)}
                  onMouseEnter={() => onHover(item.id)}
                  onMouseLeave={() => onHover(null)}
                >
                  <span
                    className="cluster-item-dot"
                    style={{ backgroundColor: cat.color }}
                  />
                  <div className="cluster-item-body">
                    <div className="cluster-item-name">{item.title}</div>
                    <div className="cluster-item-meta">
                      <span>{cat.label}</span>
                      <span>·</span>
                      <span>{item.sourceLabel}</span>
                      {item.estimatedCost ? (
                        <>
                          <span>·</span>
                          <span className="mono">{formatCurrency(item.estimatedCost)}</span>
                        </>
                      ) : null}
                      <span>·</span>
                      <span className="mono">{formatDateShort(item.filedDate)}</span>
                    </div>
                  </div>
                  <ChevronRight size={15} className="cluster-item-chevron" />
                </button>
              )
            })}
          </div>
        </div>
      )}
    </section>
  )
}
