package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type cachedRegion struct {
	fetchedAt time.Time
	items     []Development
	warnings  []string
}

type AppServer struct {
	tdlr        *TDLRClient
	tabc        *TABCClient
	comptroller *ComptrollerClient
	gis         *CityGISClient
	news        *NewsClient
	geocoder    *Geocoder

	cacheMu sync.RWMutex
	cache   map[string]cachedRegion
}

func NewAppServer() *AppServer {
	return &AppServer{
		tdlr:        NewTDLRClient(),
		tabc:        NewTABCClient(),
		comptroller: NewComptrollerClient(),
		gis:         NewCityGISClient(),
		news:        NewNewsClient(),
		geocoder:    NewGeocoder(),
		cache:       make(map[string]cachedRegion),
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *AppServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"time":   time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *AppServer) handleSuggest(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) < 2 {
		writeJSON(w, http.StatusOK, map[string]any{"suggestions": []LocationSuggestion{}})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	suggestions, err := s.geocoder.SuggestTexas(ctx, q, 6)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Address lookup failed: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"suggestions": suggestions})
}

func (s *AppServer) handleDevelopments(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	q := r.URL.Query()

	address := strings.TrimSpace(q.Get("address"))
	city := strings.TrimSpace(q.Get("city"))
	county := strings.TrimSpace(q.Get("county"))
	lat, _ := strconv.ParseFloat(q.Get("lat"), 64)
	lng, _ := strconv.ParseFloat(q.Get("lng"), 64)
	radius, err := strconv.ParseFloat(q.Get("radius"), 64)
	if err != nil || radius <= 0 || radius > 50 {
		radius = 5
	}
	days, err := strconv.Atoi(q.Get("days"))
	if err != nil || days <= 0 || days > 730 {
		days = 180
	}
	forceRefresh := q.Get("refresh") == "true"

	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	defer cancel()

	resolvedLabel := address
	if lat == 0 || lng == 0 {
		if address == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Provide an address or lat/lng"})
			return
		}
		suggestions, err := s.geocoder.SuggestTexas(ctx, address, 1)
		if err != nil || len(suggestions) == 0 {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "Could not find that Texas location. Try including a city or ZIP code."})
			return
		}
		best := suggestions[0]
		lat, lng = best.Lat, best.Lng
		if city == "" {
			city = best.City
		}
		if county == "" {
			county = best.County
		}
		resolvedLabel = best.Label
	} else if city == "" || county == "" {
		rCity, rCounty, rLabel := s.geocoder.ReverseTexas(ctx, lat, lng)
		if city == "" {
			city = rCity
		}
		if county == "" {
			county = rCounty
		}
		if resolvedLabel == "" {
			resolvedLabel = rLabel
		}
	}

	if resolvedLabel == "" {
		resolvedLabel = fmt.Sprintf("%s, TX", city)
	}

	cacheKey := strings.ToLower(fmt.Sprintf("%s|%s|%d", city, county, days))
	var (
		rawItems []Development
		warnings []string
		cached   bool
	)

	if !forceRefresh {
		s.cacheMu.RLock()
		if entry, ok := s.cache[cacheKey]; ok && time.Since(entry.fetchedAt) < 30*time.Minute {
			rawItems = make([]Development, len(entry.items))
			copy(rawItems, entry.items)
			warnings = append([]string(nil), entry.warnings...)
			cached = true
		}
		s.cacheMu.RUnlock()
	}

	if !cached {
		var (
			wg        sync.WaitGroup
			tdlrItems []Development
			tabcItems []Development
			compItems []Development
			gisItems  []Development
			tdlrErr   error
			tabcErr   error
			compErr   error
		)

		wg.Add(4)
		go func() {
			defer wg.Done()
			tdlrItems, tdlrErr = s.tdlr.Search(ctx, city, county, days, radius)
		}()
		go func() {
			defer wg.Done()
			tabcItems, tabcErr = s.tabc.Search(ctx, city, county, days)
		}()
		go func() {
			defer wg.Done()
			compItems, compErr = s.comptroller.Search(ctx, city, days, 45)
		}()
		go func() {
			defer wg.Done()
			gisItems = s.gis.Search(ctx, city, county, days)
		}()
		wg.Wait()

		if tdlrErr != nil {
			warnings = append(warnings, "TDLR TABS partially unavailable: "+tdlrErr.Error())
		}
		if tabcErr != nil {
			warnings = append(warnings, "TABC partially unavailable: "+tabcErr.Error())
		}
		if compErr != nil {
			warnings = append(warnings, "Texas Comptroller partially unavailable: "+compErr.Error())
		}

		rawItems = make([]Development, 0, len(tdlrItems)+len(tabcItems)+len(compItems)+len(gisItems))
		rawItems = append(rawItems, gisItems...)
		rawItems = append(rawItems, tdlrItems...)
		rawItems = append(rawItems, tabcItems...)
		rawItems = append(rawItems, compItems...)

		// Batch geocode all addresses
		s.geocoder.BatchGeocode(ctx, rawItems, lat, lng)

		s.cacheMu.Lock()
		s.cache[cacheKey] = cachedRegion{
			fetchedAt: time.Now(),
			items:     append([]Development(nil), rawItems...),
			warnings:  append([]string(nil), warnings...),
		}
		s.cacheMu.Unlock()
	}

	// Filter by radius from searched point; keep same-city ungeocoded items at approximate city center
	filtered := make([]Development, 0, len(rawItems))
	tdlrCount := 0
	tabcCount := 0
	for i := range rawItems {
		it := rawItems[i]
		if it.Lat != 0 && it.Lng != 0 {
			dist := HaversineMiles(lat, lng, it.Lat, it.Lng)
			if dist > radius {
				continue
			}
			it.DistanceMiles = dist
			it.ApproximateLocation = false
		} else {
			// Only include ungeocoded filings if they are explicitly in the searched city
			if city == "" || !strings.EqualFold(it.City, city) {
				continue
			}
			it.Lat = lat
			it.Lng = lng
			it.DistanceMiles = 0
			it.ApproximateLocation = true
		}

		if it.Source == SourceTDLR {
			tdlrCount++
		} else {
			tabcCount++
		}
		filtered = append(filtered, it)
	}

	// Sort newest first, then closest
	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].FiledDate != filtered[j].FiledDate {
			return filtered[i].FiledDate > filtered[j].FiledDate
		}
		return filtered[i].DistanceMiles < filtered[j].DistanceMiles
	})

	resp := DevelopmentsResponse{
		Meta: SearchMeta{
			QueryAddress:  address,
			ResolvedLabel: resolvedLabel,
			City:          city,
			County:        county,
			Lat:           lat,
			Lng:           lng,
			RadiusMiles:   radius,
			Days:          days,
			TotalFound:    len(filtered),
			TDLRCount:     tdlrCount,
			TABCCount:     tabcCount,
			Cached:        cached,
			FetchMillis:   time.Since(start).Milliseconds(),
			GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
			Warnings:      warnings,
		},
		Items: filtered,
	}

	writeJSON(w, http.StatusOK, resp)
}

func (s *AppServer) handleNews(w http.ResponseWriter, r *http.Request) {
	city := strings.TrimSpace(r.URL.Query().Get("city"))
	county := strings.TrimSpace(r.URL.Query().Get("county"))
	metro := metroForLocation(city, county)

	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()

	articles, err := s.news.FetchMetroNews(ctx, metro, 24)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "News fetch failed: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"metro":    metro,
		"articles": articles,
	})
}

func spaHandler(staticDir string) http.Handler {
	fs := http.FileServer(http.Dir(staticDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := filepath.Join(staticDir, filepath.Clean(r.URL.Path))
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			fs.ServeHTTP(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(staticDir, "index.html"))
	})
}

func main() {
	exportPath := flag.String("export-snapshot", "", "Export static Texas developments JSON snapshot to path and exit")
	exportDays := flag.Int("days", 180, "Lookback days for snapshot export")
	flag.Parse()

	app := NewAppServer()

	if *exportPath != "" {
		if err := app.exportSnapshot(*exportPath, *exportDays); err != nil {
			log.Fatalf("snapshot export failed: %v", err)
		}
		return
	}

	// Warm TDLR city/county lookup tables asynchronously on startup
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := app.tdlr.EnsureLookups(ctx); err != nil {
			log.Printf("warning: initial TDLR lookup warmup failed: %v", err)
		} else {
			log.Printf("TDLR city & county lookup tables ready")
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", app.handleHealth)
	mux.HandleFunc("GET /api/suggest", app.handleSuggest)
	mux.HandleFunc("GET /api/developments", app.handleDevelopments)
	mux.HandleFunc("GET /api/news", app.handleNews)

	staticDir := os.Getenv("STATIC_DIR")
	if staticDir == "" {
		staticDir = filepath.Join("..", "web", "dist")
	}
	if _, err := os.Stat(filepath.Join(staticDir, "index.html")); err == nil {
		log.Printf("serving frontend from %s", staticDir)
		mux.Handle("/", spaHandler(staticDir))
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           corsMiddleware(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("Texas New Things API listening on http://localhost:%s", port)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
