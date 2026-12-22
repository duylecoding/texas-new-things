# Texas New Things

Discover upcoming restaurants, coffee shops, retail, gyms, and commercial developments near any Texas address—using live public Texas state filings, with zero API keys and zero database required.

**Live site (GitHub Pages):** https://duylecoding.github.io/texas-new-things/

---

## Features
- **Interactive Map + Editorial Feed:** Clean Esri Light Gray Canvas basemap with color-coded category pins synced with a filterable, sortable feed.
- **Smart Overlapping Pin Popout:** Multiple filings at the same address/strip center group into a numbered stack pin; clicking opens a floating popout listing every filing at that location.
- **Draw Circle + Live Radius Slider:** Click **Draw Circle** to click-and-drag a custom search area anywhere on the map, or slide the **Radius** (`0.5–25 mi`) smoothly to expand/shrink results in real time.
- **Bookmarkable & Shareable URL Hash:** Your current location, coordinates, radius, and timeframe stay synced in the URL hash (`#q=...&lat=...&lng=...&r=...&d=...`) so you can bookmark or share any neighborhood view.
- **Curated Noise Filtering:** Hides industrial warehouses, utilities, and schools by default (**Curated** mode) while keeping Food & Drink, Retail, Entertainment, Fitness & Medical, and Mixed-Use front and center.
- **"What is this?" Lookup Links:** Cleans store numbers, LLC suffixes, and construction tags from filing names and provides 1-click Google lookup links on every card and detail drawer.
- **Saved Places:** Star favorite addresses (saved in `localStorage`) and jump quickly between Texas growth hubs.

---

## Data Sources
1. **TDLR TABS (Texas Architectural Barriers System):** Commercial construction, remodels, and tenant finish-outs over $50,000 statewide—includes address, estimated budget, square footage, projected start/completion dates, scope of work, owner, and tenant.
2. **TABC Open Data (`data.texas.gov`):** Pending and newly issued alcohol permits (restaurants, bars, breweries, package stores).
3. **Texas Comptroller — Active Sales Tax Permits (`data.texas.gov`, `jrea-zgmq`):** Brick-and-mortar consumer openings (coffee shops, bakeries, non-alcohol restaurants, grocery, gyms, entertainment) filtered by commercial NAICS codes and excluding residential apartments.

---

## Architecture & Deployment
- **Backend (`server/`):** Zero-dependency Go 1.24 server (`net/http`). Concurrently queries TDLR TABS (cookieless worker pool for detail pages), TABC Open Data, and Texas Comptroller Sales Tax Permits, geocodes addresses via **ArcGIS World Geocoder** (with US Census / Nominatim fallback), and caches responses in memory for 30 minutes.
- **Frontend (`web/`):** Vite + React + TypeScript + Vanilla CSS + Leaflet. Runs in two modes:
  - **Static / GitHub Pages mode (`VITE_STATIC_MODE=true`):** Loads the weekly `data/texas-snapshot.json` directly in the browser for instant (`<20ms`) filtering, radius sliding, and circle drawing.
  - **Live local server mode:** Queries `/api/developments` on the Go backend for live on-demand lookups across all 254 Texas counties.
- **GitHub Actions (`.github/workflows/deploy-pages.yml`):**
  - **Weekly schedule (Mondays 7:00 AM CST / `0 13 * * 1`):** Re-scrapes TDLR, TABC, and Comptroller across 9 major Texas metro counties (Williamson, Travis, Hays, Collin, Dallas, Denton, Tarrant, Harris, Bexar), geocodes with ArcGIS, and deploys to GitHub Pages.
  - **Code pushes to `main`:** Reuses the existing live `texas-snapshot.json` in `<1s` so UI updates deploy in ~30 seconds.
  - **Manual trigger (`workflow_dispatch`):** Includes a `refresh_data` toggle to force a fresh scrape anytime.

---

## Running Locally

### Single binary (recommended — live on-demand for all 254 Texas counties)
```bash
make build
make run
```
Open `http://localhost:8080`.

### Development mode (hot reload)
Terminal 1 (Go API on `:8080`):
```bash
cd server && go run .
```
Terminal 2 (Vite frontend on `:5173`):
```bash
cd web && npm install && npm run dev
```

### Manually export a static snapshot
```bash
cd server && go run . --export-snapshot ../web/public/data/texas-snapshot.json --days 180
```
