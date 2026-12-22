package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type GeoPoint struct {
	Lat float64
	Lng float64
}

type Geocoder struct {
	httpClient *http.Client
	mu         sync.RWMutex
	cache      map[string]GeoPoint // normalized address -> point
	misses     map[string]bool
}

func NewGeocoder() *Geocoder {
	return &Geocoder{
		httpClient: &http.Client{Timeout: 12 * time.Second},
		cache:      make(map[string]GeoPoint),
		misses:     make(map[string]bool),
	}
}

type photonResponse struct {
	Features []struct {
		Geometry struct {
			Coordinates []float64 `json:"coordinates"` // [lng, lat]
		} `json:"geometry"`
		Properties struct {
			Name        string `json:"name"`
			Street      string `json:"street"`
			HouseNumber string `json:"housenumber"`
			City        string `json:"city"`
			Town        string `json:"town"`
			County      string `json:"county"`
			State       string `json:"state"`
			Postcode    string `json:"postcode"`
			CountryCode string `json:"countrycode"`
		} `json:"properties"`
	} `json:"features"`
}

func (g *Geocoder) SuggestTexas(ctx context.Context, query string, limit int) ([]LocationSuggestion, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, nil
	}
	if limit <= 0 || limit > 8 {
		limit = 6
	}

	params := url.Values{}
	params.Set("q", q)
	params.Set("limit", strconv.Itoa(limit+4))
	// Texas bounding box: lon_min, lat_min, lon_max, lat_max
	params.Set("bbox", "-106.65,25.84,-93.51,36.50")
	params.Set("lang", "en")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://photon.komoot.io/api/?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "TexasNewThings/1.0")

	resp, err := g.httpClient.Do(req)
	if err != nil {
		return g.suggestNominatimTexas(ctx, q, limit)
	}
	defer resp.Body.Close()

	var parsed photonResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return g.suggestNominatimTexas(ctx, q, limit)
	}

	results := make([]LocationSuggestion, 0, limit)
	seen := make(map[string]bool)

	for _, f := range parsed.Features {
		if len(f.Geometry.Coordinates) < 2 {
			continue
		}
		p := f.Properties
		if p.State != "" && !strings.EqualFold(p.State, "Texas") && !strings.EqualFold(p.State, "TX") {
			continue
		}

		city := p.City
		if city == "" {
			city = p.Town
		}

		var parts []string
		if p.HouseNumber != "" && p.Street != "" {
			parts = append(parts, p.HouseNumber+" "+p.Street)
		} else if p.Name != "" {
			parts = append(parts, p.Name)
		} else if p.Street != "" {
			parts = append(parts, p.Street)
		}
		if city != "" && (len(parts) == 0 || !strings.EqualFold(parts[0], city)) {
			parts = append(parts, city)
		}
		if len(parts) == 0 {
			continue
		}
		parts = append(parts, "TX")
		if p.Postcode != "" {
			parts[len(parts)-1] = "TX " + p.Postcode
		}
		label := strings.Join(parts, ", ")
		key := strings.ToLower(label)
		if seen[key] {
			continue
		}
		seen[key] = true

		// If the query itself was a city name (e.g. "Leander"), use name as city if city is empty
		if city == "" && p.Name != "" {
			city = p.Name
		}

		results = append(results, LocationSuggestion{
			Label:  label,
			Name:   p.Name,
			City:   city,
			County: strings.TrimSuffix(strings.TrimSpace(p.County), " County"),
			State:  "TX",
			Zip:    p.Postcode,
			Lat:    f.Geometry.Coordinates[1],
			Lng:    f.Geometry.Coordinates[0],
		})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return g.suggestNominatimTexas(ctx, q, limit)
	}
	return results, nil
}

type nominatimResult struct {
	DisplayName string `json:"display_name"`
	Lat         string `json:"lat"`
	Lon         string `json:"lon"`
	Name        string `json:"name"`
	Address     struct {
		HouseNumber string `json:"house_number"`
		Road        string `json:"road"`
		City        string `json:"city"`
		Town        string `json:"town"`
		Village     string `json:"village"`
		County      string `json:"county"`
		State       string `json:"state"`
		Postcode    string `json:"postcode"`
	} `json:"address"`
}

func (g *Geocoder) suggestNominatimTexas(ctx context.Context, query string, limit int) ([]LocationSuggestion, error) {
	params := url.Values{}
	params.Set("q", query)
	params.Set("format", "json")
	params.Set("addressdetails", "1")
	params.Set("countrycodes", "us")
	params.Set("viewbox", "-106.65,36.50,-93.51,25.84")
	params.Set("bounded", "1")
	params.Set("limit", strconv.Itoa(limit))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://nominatim.openstreetmap.org/search?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "TexasNewThings/1.0 (https://github.com/duylecoding/texas-new-things)")

	resp, err := g.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var rows []nominatimResult
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		return nil, err
	}

	results := make([]LocationSuggestion, 0, len(rows))
	for _, r := range rows {
		if r.Address.State != "" && !strings.EqualFold(r.Address.State, "Texas") && !strings.EqualFold(r.Address.State, "TX") {
			continue
		}
		lat, err1 := strconv.ParseFloat(r.Lat, 64)
		lng, err2 := strconv.ParseFloat(r.Lon, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		city := r.Address.City
		if city == "" {
			city = r.Address.Town
		}
		if city == "" {
			city = r.Address.Village
		}
		if city == "" {
			city = r.Name
		}
		label := r.DisplayName
		if parts := strings.Split(label, ","); len(parts) > 3 {
			label = strings.TrimSpace(parts[0]) + ", " + strings.TrimSpace(parts[1]) + ", TX"
		}
		results = append(results, LocationSuggestion{
			Label:  label,
			Name:   r.Name,
			City:   city,
			County: strings.TrimSuffix(strings.TrimSpace(r.Address.County), " County"),
			State:  "TX",
			Zip:    r.Address.Postcode,
			Lat:    lat,
			Lng:    lng,
		})
	}
	return results, nil
}

func (g *Geocoder) ReverseTexas(ctx context.Context, lat, lng float64) (city, county, label string) {
	params := url.Values{}
	params.Set("lat", fmt.Sprintf("%.6f", lat))
	params.Set("lon", fmt.Sprintf("%.6f", lng))
	params.Set("lang", "en")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://photon.komoot.io/reverse?"+params.Encode(), nil)
	if err != nil {
		return "", "", ""
	}
	req.Header.Set("User-Agent", "TexasNewThings/1.0")
	resp, err := g.httpClient.Do(req)
	if err != nil {
		return "", "", ""
	}
	defer resp.Body.Close()

	var parsed photonResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil || len(parsed.Features) == 0 {
		return "", "", ""
	}
	p := parsed.Features[0].Properties
	city = p.City
	if city == "" {
		city = p.Town
	}
	county = strings.TrimSuffix(strings.TrimSpace(p.County), " County")
	if city != "" {
		label = city + ", TX"
	} else if county != "" {
		label = county + " County, TX"
	}
	return city, county, label
}

var reSuiteStrip = regexp.MustCompile(`(?i)\b(ste\.?|suite|bldg\.?|building|unit|apt\.?|lot|tract|#)\b.*$`)

func cleanStreetForGeocoder(addr string) string {
	s := strings.TrimSpace(addr)
	s = reSuiteStrip.ReplaceAllString(s, "")
	s = strings.TrimRight(strings.TrimSpace(s), ",- ")
	return s
}

func geocodeKey(street, city, zip string) string {
	return strings.ToLower(strings.TrimSpace(street) + "|" + strings.TrimSpace(city) + "|" + strings.TrimSpace(zip))
}

type geocodeRequest struct {
	idx    int
	key    string
	street string
	city   string
	zip    string
}

func (g *Geocoder) BatchGeocode(ctx context.Context, items []Development, centerLat, centerLng float64) {
	var uncached []geocodeRequest
	seenKeys := make(map[string]bool)

	// 1. Check cache first
	g.mu.RLock()
	for i := range items {
		street := cleanStreetForGeocoder(items[i].Address)
		if street == "" {
			continue
		}
		key := geocodeKey(street, items[i].City, items[i].Zip)
		if pt, ok := g.cache[key]; ok {
			items[i].Lat = pt.Lat
			items[i].Lng = pt.Lng
			continue
		}
		if g.misses[key] {
			continue
		}
		if !seenKeys[key] {
			seenKeys[key] = true
			uncached = append(uncached, geocodeRequest{
				idx:    i,
				key:    key,
				street: street,
				city:   items[i].City,
				zip:    items[i].Zip,
			})
		}
	}
	g.mu.RUnlock()

	if len(uncached) > 0 {
		// 2. Single-shot US Census Batch Geocoder
		censusCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		g.runCensusBatch(censusCtx, uncached)
		cancel()

		// 3. Concurrent Photon fallback for remaining misses (e.g. brand-new streets)
		var fallback []geocodeRequest
		g.mu.RLock()
		for _, u := range uncached {
			if _, ok := g.cache[u.key]; !ok {
				fallback = append(fallback, u)
			}
		}
		g.mu.RUnlock()

		if len(fallback) > 12 {
			fallback = fallback[:12]
		}

		sem := make(chan struct{}, 3)
		var wg sync.WaitGroup
		var failMu sync.Mutex
		photonDown := false
		for _, fb := range fallback {
			wg.Add(1)
			go func(item geocodeRequest) {
				defer wg.Done()
				failMu.Lock()
				if photonDown {
					failMu.Unlock()
					return
				}
				failMu.Unlock()

				sem <- struct{}{}
				defer func() { <-sem }()
				pCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
				defer cancel()
				if pt, ok, netErr := g.geocodePhotonSingle(pCtx, item.street, item.city, item.zip, centerLat, centerLng); ok {
					g.mu.Lock()
					g.cache[item.key] = pt
					g.mu.Unlock()
				} else if netErr {
					failMu.Lock()
					photonDown = true
					failMu.Unlock()
				} else {
					g.mu.Lock()
					g.misses[item.key] = true
					g.mu.Unlock()
				}
			}(fb)
		}
		wg.Wait()
	}

	// Apply cached coordinates back to all items
	g.mu.RLock()
	for i := range items {
		if items[i].Lat != 0 || items[i].Lng != 0 {
			continue
		}
		street := cleanStreetForGeocoder(items[i].Address)
		if street == "" {
			continue
		}
		key := geocodeKey(street, items[i].City, items[i].Zip)
		if pt, ok := g.cache[key]; ok {
			items[i].Lat = pt.Lat
			items[i].Lng = pt.Lng
		}
	}
	g.mu.RUnlock()
}

func (g *Geocoder) runCensusBatch(ctx context.Context, items []geocodeRequest) {
	var csvBuf bytes.Buffer
	w := csv.NewWriter(&csvBuf)
	keyByRowID := make(map[string]string, len(items))
	for i, it := range items {
		id := strconv.Itoa(i + 1)
		keyByRowID[id] = it.key
		_ = w.Write([]string{id, it.street, it.city, "TX", it.zip})
	}
	w.Flush()

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("benchmark", "Public_AR_Current")
	part, err := mw.CreateFormFile("addressFile", "addresses.csv")
	if err != nil {
		return
	}
	_, _ = part.Write(csvBuf.Bytes())
	_ = mw.Close()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://geocoding.geo.census.gov/geocoder/locations/addressbatch", &body)
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("User-Agent", "TexasNewThings/1.0")

	resp, err := g.httpClient.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()

	cr := csv.NewReader(resp.Body)
	cr.FieldsPerRecord = -1
	g.mu.Lock()
	defer g.mu.Unlock()
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(rec) < 6 {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(rec[2]), "Match") {
			coords := strings.Split(strings.TrimSpace(rec[5]), ",")
			if len(coords) == 2 {
				lng, err1 := strconv.ParseFloat(strings.TrimSpace(coords[0]), 64)
				lat, err2 := strconv.ParseFloat(strings.TrimSpace(coords[1]), 64)
				if err1 == nil && err2 == nil {
					if key, ok := keyByRowID[strings.TrimSpace(rec[0])]; ok {
						g.cache[key] = GeoPoint{Lat: lat, Lng: lng}
					}
				}
			}
		}
	}
}

type arcgisGeocodeResp struct {
	Candidates []struct {
		Address  string  `json:"address"`
		Score    float64 `json:"score"`
		Location struct {
			X float64 `json:"x"` // lng
			Y float64 `json:"y"` // lat
		} `json:"location"`
	} `json:"candidates"`
}

func (g *Geocoder) geocodeArcGIS(ctx context.Context, street, city, zip string) (GeoPoint, bool) {
	singleLine := strings.TrimSpace(fmt.Sprintf("%s, %s, TX %s", street, city, zip))
	if street == "" {
		return GeoPoint{}, false
	}
	params := url.Values{}
	params.Set("SingleLine", singleLine)
	params.Set("f", "json")
	params.Set("maxLocations", "1")
	params.Set("countryCode", "USA")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://geocode.arcgis.com/arcgis/rest/services/World/GeocodeServer/findAddressCandidates?"+params.Encode(), nil)
	if err != nil {
		return GeoPoint{}, false
	}
	req.Header.Set("User-Agent", "TexasNewThings/1.0")

	resp, err := g.httpClient.Do(req)
	if err != nil {
		return GeoPoint{}, false
	}
	defer resp.Body.Close()

	var parsed arcgisGeocodeResp
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil || len(parsed.Candidates) == 0 {
		return GeoPoint{}, false
	}
	best := parsed.Candidates[0]
	// Require high confidence street/rooftop match (avoid city-centroid fallbacks)
	if best.Score < 82 {
		return GeoPoint{}, false
	}
	// Sanity-check coordinates are inside Texas bounding box
	if best.Location.Y < 25.5 || best.Location.Y > 36.8 || best.Location.X < -107.0 || best.Location.X > -93.0 {
		return GeoPoint{}, false
	}
	return GeoPoint{Lat: best.Location.Y, Lng: best.Location.X}, true
}

func (g *Geocoder) BatchGeocodeArcGIS(ctx context.Context, items []Development, workers int) int {
	if workers <= 0 {
		workers = 14
	}
	var uncached []geocodeRequest
	seenKeys := make(map[string]bool)

	g.mu.RLock()
	for i := range items {
		if items[i].Lat != 0 && items[i].Lng != 0 {
			continue
		}
		street := cleanStreetForGeocoder(items[i].Address)
		if street == "" {
			continue
		}
		key := geocodeKey(street, items[i].City, items[i].Zip)
		if pt, ok := g.cache[key]; ok {
			items[i].Lat = pt.Lat
			items[i].Lng = pt.Lng
			items[i].ApproximateLocation = false
			continue
		}
		if g.misses[key] {
			continue
		}
		if !seenKeys[key] {
			seenKeys[key] = true
			uncached = append(uncached, geocodeRequest{
				idx:    i,
				key:    key,
				street: street,
				city:   items[i].City,
				zip:    items[i].Zip,
			})
		}
	}
	g.mu.RUnlock()

	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for _, u := range uncached {
		wg.Add(1)
		go func(item geocodeRequest) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			aCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
			defer cancel()
			if pt, ok := g.geocodeArcGIS(aCtx, item.street, item.city, item.zip); ok {
				g.mu.Lock()
				g.cache[item.key] = pt
				g.mu.Unlock()
			} else {
				g.mu.Lock()
				g.misses[item.key] = true
				g.mu.Unlock()
			}
		}(u)
	}
	wg.Wait()

	matched := 0
	g.mu.RLock()
	for i := range items {
		if items[i].Lat != 0 && items[i].Lng != 0 {
			items[i].ApproximateLocation = false
			matched++
			continue
		}
		street := cleanStreetForGeocoder(items[i].Address)
		if street == "" {
			items[i].ApproximateLocation = true
			continue
		}
		key := geocodeKey(street, items[i].City, items[i].Zip)
		if pt, ok := g.cache[key]; ok {
			items[i].Lat = pt.Lat
			items[i].Lng = pt.Lng
			items[i].ApproximateLocation = false
			matched++
		} else {
			items[i].ApproximateLocation = true
		}
	}
	g.mu.RUnlock()
	return matched
}

func (g *Geocoder) geocodePhotonSingle(ctx context.Context, street, city, zip string, biasLat, biasLng float64) (GeoPoint, bool, bool) {
	if pt, ok := g.geocodeArcGIS(ctx, street, city, zip); ok {
		return pt, true, false
	}
	query := strings.TrimSpace(fmt.Sprintf("%s, %s, TX %s", street, city, zip))
	params := url.Values{}
	params.Set("q", query)
	params.Set("limit", "1")
	params.Set("bbox", "-106.65,25.84,-93.51,36.50")
	if biasLat != 0 && biasLng != 0 {
		params.Set("lat", fmt.Sprintf("%.5f", biasLat))
		params.Set("lon", fmt.Sprintf("%.5f", biasLng))
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://photon.komoot.io/api/?"+params.Encode(), nil)
	if err != nil {
		return GeoPoint{}, false, true
	}
	req.Header.Set("User-Agent", "TexasNewThings/1.0")

	resp, err := g.httpClient.Do(req)
	if err != nil {
		return GeoPoint{}, false, true
	}
	defer resp.Body.Close()

	var parsed photonResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil || len(parsed.Features) == 0 {
		return GeoPoint{}, false, false
	}
	coords := parsed.Features[0].Geometry.Coordinates
	if len(coords) < 2 {
		return GeoPoint{}, false, false
	}
	return GeoPoint{Lat: coords[1], Lng: coords[0]}, true, false
}

func HaversineMiles(lat1, lng1, lat2, lng2 float64) float64 {
	const earthRadiusMiles = 3958.7613
	dLat := (lat2 - lat1) * math.Pi / 180.0
	dLng := (lng2 - lng1) * math.Pi / 180.0
	rLat1 := lat1 * math.Pi / 180.0
	rLat2 := lat2 * math.Pi / 180.0

	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(rLat1)*math.Cos(rLat2)*math.Sin(dLng/2)*math.Sin(dLng/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return math.Round(earthRadiusMiles*c*10) / 10
}
