package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type StaticSnapshot struct {
	GeneratedAt string                   `json:"generatedAt"`
	Days        int                      `json:"days"`
	Counties    []string                 `json:"counties"`
	TotalItems  int                      `json:"totalItems"`
	Items       []Development            `json:"items"`
	NewsByMetro map[string][]NewsArticle `json:"newsByMetro,omitempty"`
}

type targetCounty struct {
	Name   string
	Cities []string // priority cities to ensure local coverage (e.g. Leander)
}

var defaultSnapshotCounties = []targetCounty{
	{Name: "Williamson", Cities: []string{"Leander", "Cedar Park", "Round Rock", "Georgetown"}},
	{Name: "Travis", Cities: []string{"Austin"}},
	{Name: "Hays", Cities: []string{"San Marcos", "Kyle", "Dripping Springs"}},
	{Name: "Collin", Cities: []string{"Plano", "Frisco", "McKinney"}},
	{Name: "Dallas", Cities: []string{"Dallas"}},
	{Name: "Denton", Cities: []string{"Denton", "Lewisville"}},
	{Name: "Tarrant", Cities: []string{"Fort Worth"}},
	{Name: "Harris", Cities: []string{"Houston"}},
	{Name: "Bexar", Cities: []string{"San Antonio"}},
}

// exportSnapshot fetches recent TDLR TABS + TABC filings across major Texas metro counties,
// batch-geocodes them, and writes a compact JSON file for GitHub Pages static hosting.
func (s *AppServer) exportSnapshot(outputPath string, days int) error {
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	tdlrAvailable := true
	if err := s.tdlr.EnsureLookups(ctx); err != nil {
		log.Printf("warning: TDLR unavailable (%v); continuing with TABC, Comptroller, City GIS, and News", err)
		tdlrAvailable = false
	}

	since := time.Now().AddDate(0, 0, -days).Format("01/02/2006")
	seenTDLR := make(map[string]bool)
	var rawTDLR []tdlrListItem

	// 1. Collect TDLR list items politely (sequentially to avoid hammering TDLR)
	if tdlrAvailable {
		for _, tc := range defaultSnapshotCounties {
			for _, city := range tc.Cities {
				if cid := s.tdlr.lookupCityID(city); cid != "" {
					limit := 35
					if strings.EqualFold(city, "Leander") {
						limit = 60
					}
					items, err := s.tdlr.queryProjects(ctx, map[string]string{
						"LocationCity":          cid,
						"RegistrationDateBegin": since,
					}, limit)
					if err != nil {
						log.Printf("warning: TDLR city %s failed: %v", city, err)
						continue
					}
					for _, it := range items {
						if it.ProjectNumber != "" && !seenTDLR[it.ProjectNumber] {
							seenTDLR[it.ProjectNumber] = true
							rawTDLR = append(rawTDLR, it)
						}
					}
				}
			}
			if countyID := s.tdlr.lookupCountyID(tc.Name); countyID != "" {
				items, err := s.tdlr.queryProjects(ctx, map[string]string{
					"LocationCounty":        countyID,
					"RegistrationDateBegin": since,
				}, 30)
				if err != nil {
					log.Printf("warning: TDLR county %s failed: %v", tc.Name, err)
					continue
				}
				for _, it := range items {
					if it.ProjectNumber != "" && !seenTDLR[it.ProjectNumber] {
						seenTDLR[it.ProjectNumber] = true
						rawTDLR = append(rawTDLR, it)
					}
				}
			}
		}
	}

	log.Printf("collected %d unique TDLR projects; enriching details...", len(rawTDLR))

	// 2. Enrich TDLR detail pages with a 20-worker cookieless pool
	details := make([]tdlrDetail, len(rawTDLR))
	sem := make(chan struct{}, 20)
	var wg sync.WaitGroup
	for i, it := range rawTDLR {
		wg.Add(1)
		go func(idx int, pn string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			dCtx, dCancel := context.WithTimeout(ctx, 10*time.Second)
			defer dCancel()
			if d, err := s.tdlr.fetchDetail(dCtx, pn); err == nil {
				details[idx] = d
			}
		}(i, it.ProjectNumber)
	}
	wg.Wait()

	allItems := make([]Development, 0, len(rawTDLR)+300)
	for i, it := range rawTDLR {
		d := details[i]
		cityStr := d.City
		if cityStr == "" {
			cityStr = s.tdlr.cityName(it.City)
		}
		countyStr := d.County
		if countyStr == "" {
			countyStr = s.tdlr.countyName(it.County)
		}
		title := strings.TrimSpace(it.ProjectName)
		subtitle := strings.TrimSpace(it.FacilityName)
		if subtitle == "*" || strings.EqualFold(subtitle, title) {
			subtitle = ""
		}
		if title == "" {
			title = subtitle
			subtitle = ""
		}
		filed := it.ProjectCreatedOn
		if len(filed) >= 10 {
			filed = filed[:10]
		}
		cat, catLabel, highlight := classifyDevelopment(title, subtitle, d.ScopeOfWork, "", SourceTDLR)
		status := d.Status
		if status == "" {
			status = tdlrStatus(it.ProjectStatus)
		}
		allItems = append(allItems, Development{
			ID:             "tdlr-" + it.ProjectNumber,
			Source:         SourceTDLR,
			SourceLabel:    "TDLR Construction",
			Title:          title,
			Subtitle:       subtitle,
			Category:       cat,
			CategoryLabel:  catLabel,
			IsHighlight:    highlight,
			Address:        strings.TrimSpace(d.Address),
			City:           cityStr,
			County:         countyStr,
			Zip:            d.Zip,
			FiledDate:      filed,
			StartDate:      d.StartDate,
			CompletionDate: d.CompletionDate,
			EstimatedCost:  it.EstimatedCost,
			SquareFootage:  d.SquareFootage,
			WorkType:       tdlrWorkType(it.TypeOfWork),
			Status:         status,
			ScopeOfWork:    d.ScopeOfWork,
			Owner:          d.Owner,
			Tenant:         d.Tenant,
			DesignFirm:     d.DesignFirm,
			SourceURL:      "https://www.tdlr.texas.gov/TABS/Search/Project/" + it.ProjectNumber,
		})
	}

	// 3. Collect TABC filings per county
	var tabcMu sync.Mutex
	var tabcWg sync.WaitGroup
	tabcSem := make(chan struct{}, 4)
	for _, tc := range defaultSnapshotCounties {
		tabcWg.Add(1)
		go func(countyName string) {
			defer tabcWg.Done()
			tabcSem <- struct{}{}
			defer func() { <-tabcSem }()
			items, err := s.tabc.Search(ctx, "", countyName, days)
			if err != nil {
				log.Printf("warning: TABC county %s failed: %v", countyName, err)
				return
			}
			tabcMu.Lock()
			allItems = append(allItems, items...)
			tabcMu.Unlock()
		}(tc.Name)
	}
	tabcWg.Wait()

	// 4. Collect Texas Comptroller new sales tax permits (catches coffee shops, gyms, retail & non-alcohol restaurants)
	var compMu sync.Mutex
	var compWg sync.WaitGroup
	compSem := make(chan struct{}, 4)
	for _, tc := range defaultSnapshotCounties {
		for _, cityName := range tc.Cities {
			compWg.Add(1)
			go func(cName, countyName string) {
				defer compWg.Done()
				compSem <- struct{}{}
				defer func() { <-compSem }()
				limit := 30
				if strings.EqualFold(cName, "Leander") {
					limit = 45
				}
				items, err := s.comptroller.Search(ctx, cName, days, limit)
				if err != nil {
					log.Printf("warning: Comptroller city %s failed: %v", cName, err)
					return
				}
				for i := range items {
					if items[i].County == "" {
						items[i].County = countyName
					}
				}
				compMu.Lock()
				allItems = append(allItems, items...)
				compMu.Unlock()
			}(cityName, tc.Name)
		}
	}
	compWg.Wait()

	// 5. Collect City GIS / Economic Development Projects (Leander & Austin)
	if leanderGIS, err := s.gis.FetchLeanderProjects(ctx); err == nil {
		log.Printf("collected %d Leander GIS economic development projects", len(leanderGIS))
		allItems = append(allItems, leanderGIS...)
	} else {
		log.Printf("warning: Leander GIS failed: %v", err)
	}
	if austinGIS, err := s.gis.FetchAustinCommercialPermits(ctx, days, 40); err == nil {
		log.Printf("collected %d Austin commercial permits", len(austinGIS))
		allItems = append(allItems, austinGIS...)
	} else {
		log.Printf("warning: Austin GIS permits failed: %v", err)
	}

	// 6. Collect Local News RSS per Texas metro (Community Impact, Eater, CultureMap, Business Journal)
	newsByMetro := make(map[string][]NewsArticle)
	for _, metro := range []string{"austin", "dfw", "houston", "san_antonio"} {
		if articles, err := s.news.FetchMetroNews(ctx, metro, 24); err == nil {
			newsByMetro[metro] = articles
			log.Printf("collected %d local news articles for %s", len(articles), metro)
		} else {
			log.Printf("warning: news for %s failed: %v", metro, err)
		}
	}

	log.Printf("geocoding %d total items via ArcGIS World Geocoder...", len(allItems))
	matched := s.geocoder.BatchGeocodeArcGIS(ctx, allItems, 16)

	sort.Slice(allItems, func(i, j int) bool {
		return allItems[i].FiledDate > allItems[j].FiledDate
	})

	countyNames := make([]string, 0, len(defaultSnapshotCounties))
	for _, tc := range defaultSnapshotCounties {
		countyNames = append(countyNames, tc.Name)
	}

	snap := StaticSnapshot{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Days:        days,
		Counties:    countyNames,
		TotalItems:  len(allItems),
		Items:       allItems,
		NewsByMetro: newsByMetro,
	}

	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return err
	}
	f, err := os.Create(outputPath)
	if err != nil {
		return err
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	if err := enc.Encode(snap); err != nil {
		return err
	}

	log.Printf("exported %d filings (%d exact geocoded) to %s in %s", len(allItems), matched, outputPath, time.Since(start).Round(time.Millisecond))
	return nil
}
