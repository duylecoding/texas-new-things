import { useEffect, useRef } from 'react'
import L from 'leaflet'
import { CATEGORY_META, type Development, type SearchMeta } from '../types'
import { formatCurrency } from '../api'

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
}

// Deterministic tiny spiral offset so multiple approximate city-center pins don't overlap identically
function approxOffset(index: number): [number, number] {
  const angle = index * 2.39996 // golden angle
  const r = 0.0022 * Math.sqrt(index + 1)
  return [Math.cos(angle) * r, Math.sin(angle) * r]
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
}: DevelopmentMapProps) {
  const mapElRef = useRef<HTMLDivElement>(null)
  const mapRef = useRef<L.Map | null>(null)
  const layerGroupRef = useRef<L.LayerGroup | null>(null)
  const markersRef = useRef<Map<string, L.Marker>>(new Map())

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

    layerGroupRef.current = L.layerGroup().addTo(map)
    mapRef.current = map

    return () => {
      map.remove()
      mapRef.current = null
      layerGroupRef.current = null
    }
  }, [])

  // Update center, radius circle, and development markers
  useEffect(() => {
    const map = mapRef.current
    const group = layerGroupRef.current
    if (!map || !group) return

    group.clearLayers()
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
    }).addTo(group)

    // Home / searched address pin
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
      .addTo(group)

    let approxIdx = 0
    items.forEach((item) => {
      let lat = item.lat
      let lng = item.lng
      if (item.approximateLocation) {
        const [dLat, dLng] = approxOffset(approxIdx++)
        lat += dLat
        lng += dLng
      }

      const cat = CATEGORY_META[item.category] ?? CATEGORY_META.mixed_use
      const isActive = item.id === selectedId || item.id === hoveredId
      const icon = L.divIcon({
        className: '',
        html: `<div class="tnt-marker-pin ${isActive ? 'active' : ''}" style="background:${cat.color};${
          item.approximateLocation ? 'opacity:0.8;' : ''
        }"></div>`,
        iconSize: [16, 16],
        iconAnchor: [8, 8],
      })

      const costStr = item.estimatedCost ? ` · ${formatCurrency(item.estimatedCost)}` : ''
      const marker = L.marker([lat, lng], {
        icon,
        zIndexOffset: isActive ? 900 : 100,
      })
        .bindTooltip(
          `<strong>${item.title}</strong><br/><span style="color:#545d69">${cat.label}${costStr}</span>`,
          { direction: 'top', offset: [0, -10] }
        )
        .on('click', () => onSelect(item))
        .on('mouseover', () => onHover(item.id))
        .on('mouseout', () => onHover(null))
        .addTo(group)

      markersRef.current.set(item.id, marker)
    })

    // Fit map cleanly to the radius circle whenever location/radius changes
    const bounds = circle.getBounds()
    if (bounds.isValid()) {
      map.fitBounds(bounds, { padding: [26, 26], maxZoom: 13 })
    }
  }, [centerLat, centerLng, radiusMiles, items])

  // Lightweight marker active-state highlight without resetting map zoom
  useEffect(() => {
    items.forEach((item) => {
      const marker = markersRef.current.get(item.id)
      if (!marker) return
      const cat = CATEGORY_META[item.category] ?? CATEGORY_META.mixed_use
      const isActive = item.id === selectedId || item.id === hoveredId
      marker.setIcon(
        L.divIcon({
          className: '',
          html: `<div class="tnt-marker-pin ${isActive ? 'active' : ''}" style="background:${cat.color};${
            item.approximateLocation ? 'opacity:0.8;' : ''
          }"></div>`,
          iconSize: [16, 16],
          iconAnchor: [8, 8],
        })
      )
      marker.setZIndexOffset(isActive ? 900 : 100)
    })
  }, [selectedId, hoveredId, items])

  // Pan smoothly to selected marker
  useEffect(() => {
    if (!selectedId || !mapRef.current) return
    const marker = markersRef.current.get(selectedId)
    if (marker) {
      mapRef.current.panTo(marker.getLatLng(), { animate: true, duration: 0.35 })
    }
  }, [selectedId])

  return (
    <section className="map-pane" aria-label="Interactive Texas development map">
      <div className="map-overlay-pill">
        <strong>{meta?.resolvedLabel || 'Texas'}</strong>
        <span>
          {items.length} shown
        </span>
        {meta && (
          <span className="mono">
            {meta.cached
              ? `cached · ${meta.fetchMillis}ms`
              : `${(meta.fetchMillis / 1000).toFixed(1)}s`}
          </span>
        )}
      </div>
      <div id="development-map" ref={mapElRef} className="map-container" />
    </section>
  )
}
