# Texas New Things

Discover upcoming restaurants, retail, entertainment, and commercial developments near any Texas address—pulled live on demand from public Texas state filings, with zero API keys and zero database required.

## Data Sources
- **TDLR TABS (Texas Architectural Barriers System):** Commercial construction, remodels, and tenant finish-outs over $50,000 statewide, including exact address, estimated budget, square footage, projected start/completion dates, and scope of work.
- **TABC Open Data (Texas Alcoholic Beverage Commission):** Pending and recently issued alcohol permits (restaurants, bars, breweries, grocery/liquor stores) via the official `data.texas.gov` Socrata API.

## Architecture
- **Backend (`server/`):** Zero-dependency Go 1.24 HTTP server. Concurrently queries TDLR TABS (with a parallel cookieless worker pool for project detail pages), TABC Open Data, and the US Census Batch Geocoder, with an in-memory 30-minute TTL cache.
- **Frontend (`web/`):** Vite + React + TypeScript + Leaflet interactive map and filterable feed with `localStorage` persistence for your last search and starred places.

## Quick Start

### 1. Build & run as a single binary (recommended)
```bash
make build
make run
```
Then open `http://localhost:8080`.

### 2. Development mode (hot reload)
Terminal 1 (Go API on `:8080`):
```bash
cd server && go run .
```
Terminal 2 (Vite frontend on `:5173`):
```bash
cd web && npm install && npm run dev
```
