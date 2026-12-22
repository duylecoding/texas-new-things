package main

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type TDLRClient struct {
	httpClient   *http.Client
	detailClient *http.Client

	mu             sync.RWMutex
	lookupsLoaded  time.Time
	citiesByName   map[string]string // uppercase city name -> id
	citiesByID     map[string]string // id -> display name
	countiesByName map[string]string // uppercase county name -> id
	countiesByID   map[string]string // id -> display name

	detailMu    sync.RWMutex
	detailCache map[string]tdlrDetail
}

type tdlrSearchResp struct {
	RecordsTotal    int            `json:"recordsTotal"`
	RecordsFiltered int            `json:"recordsFiltered"`
	Data            []tdlrListItem `json:"data"`
}

type tdlrListItem struct {
	ProjectID        any     `json:"ProjectId"`
	ProjectNumber    string  `json:"ProjectNumber"`
	ProjectName      string  `json:"ProjectName"`
	ProjectCreatedOn string  `json:"ProjectCreatedOn"`
	ProjectStatus    int     `json:"ProjectStatus"`
	FacilityName     string  `json:"FacilityName"`
	City             int     `json:"City"`
	County           int     `json:"County"`
	TypeOfWork       int     `json:"TypeOfWork"`
	EstimatedCost    float64 `json:"EstimatedCost"`
}

type tdlrDetail struct {
	Address        string
	City           string
	Zip            string
	County         string
	StartDate      string
	CompletionDate string
	ScopeOfWork    string
	SquareFootage  string
	Owner          string
	Tenant         string
	DesignFirm     string
	Status         string
}

func NewTDLRClient() *TDLRClient {
	jar, _ := cookiejar.New(nil)
	return &TDLRClient{
		httpClient: &http.Client{
			Jar:     jar,
			Timeout: 18 * time.Second,
		},
		detailClient: &http.Client{
			Timeout: 10 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        30,
				MaxIdleConnsPerHost: 30,
				IdleConnTimeout:     60 * time.Second,
			},
		},
		citiesByName:   make(map[string]string),
		citiesByID:     make(map[string]string),
		countiesByName: make(map[string]string),
		countiesByID:   make(map[string]string),
		detailCache:    make(map[string]tdlrDetail),
	}
}

var (
	reLookupCities   = regexp.MustCompile(`CITIES\s*[:=]\s*(\{[^}]+\})`)
	reLookupCounties = regexp.MustCompile(`COUNTIES\s*[:=]\s*(\{[^}]+\})`)
	reScriptStyle    = regexp.MustCompile(`(?is)<(script|style)[^>]*>.*?</(script|style)>`)
	reHTMLTags       = regexp.MustCompile(`<[^>]+>`)
	reZipCode        = regexp.MustCompile(`\b(7[5-9]\d{3})(?:-\d{4})?\b`)
)

func (c *TDLRClient) EnsureLookups(ctx context.Context) error {
	c.mu.RLock()
	if !c.lookupsLoaded.IsZero() && time.Since(c.lookupsLoaded) < 12*time.Hour && len(c.citiesByName) > 0 {
		c.mu.RUnlock()
		return nil
	}
	c.mu.RUnlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.tdlr.texas.gov/TABS/Search", nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; TexasNewThings/1.0)")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("fetch TDLR search page: %w", err)
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	body := string(bodyBytes)

	cities := make(map[string]string)
	if m := reLookupCities.FindStringSubmatch(body); len(m) == 2 {
		_ = json.Unmarshal([]byte(m[1]), &cities)
	}
	counties := make(map[string]string)
	if m := reLookupCounties.FindStringSubmatch(body); len(m) == 2 {
		_ = json.Unmarshal([]byte(m[1]), &counties)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	for id, name := range cities {
		clean := strings.TrimSpace(name)
		c.citiesByID[id] = clean
		c.citiesByName[strings.ToUpper(clean)] = id
	}
	for id, name := range counties {
		clean := strings.TrimSpace(name)
		c.countiesByID[id] = clean
		c.countiesByName[strings.ToUpper(clean)] = id
	}
	c.lookupsLoaded = time.Now()
	return nil
}

func (c *TDLRClient) lookupCityID(city string) string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.citiesByName[strings.ToUpper(strings.TrimSpace(city))]
}

func (c *TDLRClient) lookupCountyID(county string) string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	norm := strings.ToUpper(strings.TrimSpace(county))
	norm = strings.TrimSuffix(norm, " COUNTY")
	return c.countiesByName[norm]
}

func (c *TDLRClient) cityName(id int) string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.citiesByID[strconv.Itoa(id)]
}

func (c *TDLRClient) countyName(id int) string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.countiesByID[strconv.Itoa(id)]
}

func tdlrWorkType(code int) string {
	switch code {
	case 9001:
		return "New Construction"
	case 9002:
		return "Renovation / Finish-Out"
	case 9003:
		return "Addition"
	case 9004:
		return "Historic Preservation"
	case 9005:
		return "Public Right of Way"
	default:
		return "Commercial Project"
	}
}

func tdlrStatus(code int) string {
	switch code {
	case 3001:
		return "Inspection Completed"
	case 3002:
		return "Inspection Process"
	case 3003:
		return "Inspection Scheduled"
	case 3004:
		return "Preliminary Plan Review"
	case 3005:
		return "Miscellaneous"
	case 3006:
		return "Preliminary Review Pending"
	case 3007:
		return "Project Closed"
	case 3008:
		return "Project Registered"
	case 3009:
		return "Review Complete"
	case 3010:
		return "Review Pending"
	default:
		return "Registered"
	}
}

func (c *TDLRClient) queryProjects(ctx context.Context, extra map[string]string, limit int) ([]tdlrListItem, error) {
	cols := []string{"ProjectId", "ProjectNumber", "ProjectName", "ProjectCreatedOn", "ProjectStatus", "FacilityName", "City", "County", "TypeOfWork", "EstimatedCost", "DataVersionId"}
	form := url.Values{}
	form.Set("draw", "1")
	form.Set("start", "0")
	form.Set("length", strconv.Itoa(limit))
	form.Set("order[0][column]", "3")
	form.Set("order[0][dir]", "desc")
	form.Set("search[value]", "")
	form.Set("search[regex]", "false")

	for i, col := range cols {
		form.Set(fmt.Sprintf("columns[%d][data]", i), col)
		form.Set(fmt.Sprintf("columns[%d][name]", i), "")
		form.Set(fmt.Sprintf("columns[%d][searchable]", i), "true")
		form.Set(fmt.Sprintf("columns[%d][orderable]", i), "true")
		form.Set(fmt.Sprintf("columns[%d][search][value]", i), "")
		form.Set(fmt.Sprintf("columns[%d][search][regex]", i), "false")
	}
	for k, v := range extra {
		if v != "" {
			form.Set(k, v)
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://www.tdlr.texas.gov/TABS/Search/SearchProjects", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; TexasNewThings/1.0)")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Referer", "https://www.tdlr.texas.gov/TABS/Search")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var parsed tdlrSearchResp
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decode TDLR search response: %w", err)
	}
	return parsed.Data, nil
}

func (c *TDLRClient) fetchDetail(ctx context.Context, projectNumber string) (tdlrDetail, error) {
	c.detailMu.RLock()
	if cached, ok := c.detailCache[projectNumber]; ok {
		c.detailMu.RUnlock()
		return cached, nil
	}
	c.detailMu.RUnlock()

	detailURL := "https://www.tdlr.texas.gov/TABS/Search/Project/" + url.PathEscape(projectNumber)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, detailURL, nil)
	if err != nil {
		return tdlrDetail{}, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; TexasNewThings/1.0)")

	resp, err := c.detailClient.Do(req)
	if err != nil {
		return tdlrDetail{}, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return tdlrDetail{}, err
	}

	detail := parseTDLRDetailHTML(string(raw))
	c.detailMu.Lock()
	c.detailCache[projectNumber] = detail
	c.detailMu.Unlock()
	return detail, nil
}

func parseTDLRDetailHTML(rawHTML string) tdlrDetail {
	cleaned := reScriptStyle.ReplaceAllString(rawHTML, "\n")
	cleaned = reHTMLTags.ReplaceAllString(cleaned, "\n")
	cleaned = html.UnescapeString(cleaned)

	rawLines := strings.Split(cleaned, "\n")
	lines := make([]string, 0, len(rawLines))
	for _, l := range rawLines {
		t := strings.TrimSpace(strings.ReplaceAll(l, "\u00a0", " "))
		if t != "" {
			lines = append(lines, t)
		}
	}

	var d tdlrDetail
	knownLabels := map[string]bool{
		"Project Name:": true, "Project Number:": true, "Facility Name:": true,
		"Location Address:": true, "Location County:": true, "Start Date:": true,
		"Completion Date:": true, "Estimated Cost:": true, "Type of Work:": true,
		"Type of Funds:": true, "Scope of Work:": true, "Square Footage:": true,
		"Current Status:": true, "Owner Name:": true, "Tenant Name:": true,
		"Design Firm Name:": true, "Contact Name:": true, "RAS Name:": true,
		"Owner Address:": true, "Owner Phone:": true, "Tenant Phone:": true,
		"Design Firm Address:": true, "Are the private funds provided by the tenant?": true,
	}

	section := ""
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		switch line {
		case "PROJECT", "OWNER", "TENANT", "DESIGN FIRM", "PERSON FILING FORM", "RAS":
			section = line
			continue
		}

		nextVal := func() string {
			if i+1 < len(lines) && !knownLabels[lines[i+1]] {
				return lines[i+1]
			}
			return ""
		}

		switch line {
		case "Location Address:":
			var addrParts []string
			for j := i + 1; j < len(lines) && j <= i+3; j++ {
				if knownLabels[lines[j]] {
					break
				}
				addrParts = append(addrParts, lines[j])
			}
			if len(addrParts) > 0 {
				d.Address = addrParts[0]
				full := strings.Join(addrParts, ", ")
				if zm := reZipCode.FindStringSubmatch(full); len(zm) == 2 {
					d.Zip = zm[1]
				}
				if len(addrParts) > 1 {
					if idx := strings.Index(addrParts[1], ","); idx > 0 {
						d.City = strings.TrimSpace(addrParts[1][:idx])
					}
				}
			}
		case "Location County:":
			d.County = nextVal()
		case "Start Date:":
			d.StartDate = nextVal()
		case "Completion Date:":
			d.CompletionDate = nextVal()
		case "Scope of Work:":
			d.ScopeOfWork = nextVal()
		case "Square Footage:":
			val := nextVal()
			if val != "" {
				// Often "3,705 ft" followed by "2"
				if i+2 < len(lines) && lines[i+2] == "2" {
					val = strings.TrimSuffix(val, "ft")
					val = strings.TrimSpace(val) + " sq ft"
				}
				d.SquareFootage = val
			}
		case "Current Status:":
			d.Status = nextVal()
		case "Owner Name:":
			if section == "OWNER" || d.Owner == "" {
				d.Owner = nextVal()
			}
		case "Tenant Name:":
			d.Tenant = nextVal()
		case "Design Firm Name:":
			d.DesignFirm = nextVal()
		}
	}
	return d
}

// Search fetches recent TDLR TABS projects for the given city and county, enriching details concurrently.
func (c *TDLRClient) Search(ctx context.Context, city, county string, days int, radiusMiles float64) ([]Development, error) {
	if err := c.EnsureLookups(ctx); err != nil {
		return nil, err
	}

	since := time.Now().AddDate(0, 0, -days).Format("01/02/2006")
	cityID := c.lookupCityID(city)
	countyID := c.lookupCountyID(county)

	if cityID == "" && countyID == "" {
		return nil, fmt.Errorf("could not resolve TDLR city/county for %q / %q", city, county)
	}

	var (
		wg          sync.WaitGroup
		mu          sync.Mutex
		cityItems   []tdlrListItem
		countyItems []tdlrListItem
		firstErr    error
	)

	if cityID != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			items, err := c.queryProjects(ctx, map[string]string{
				"LocationCity":          cityID,
				"RegistrationDateBegin": since,
			}, 55)
			mu.Lock()
			defer mu.Unlock()
			if err != nil && firstErr == nil {
				firstErr = err
			}
			cityItems = items
		}()
	}

	// Also pull county-level filings to capture neighboring towns within the radius
	if countyID != "" && (radiusMiles >= 3 || cityID == "") {
		wg.Add(1)
		go func() {
			defer wg.Done()
			items, err := c.queryProjects(ctx, map[string]string{
				"LocationCounty":        countyID,
				"RegistrationDateBegin": since,
			}, 45)
			mu.Lock()
			defer mu.Unlock()
			if err != nil && firstErr == nil {
				firstErr = err
			}
			countyItems = items
		}()
	}

	wg.Wait()

	// Merge and deduplicate, prioritizing city items first
	seen := make(map[string]bool)
	merged := make([]tdlrListItem, 0, len(cityItems)+len(countyItems))
	for _, it := range cityItems {
		if it.ProjectNumber != "" && !seen[it.ProjectNumber] {
			seen[it.ProjectNumber] = true
			merged = append(merged, it)
		}
	}
	for _, it := range countyItems {
		if it.ProjectNumber != "" && !seen[it.ProjectNumber] {
			seen[it.ProjectNumber] = true
			merged = append(merged, it)
		}
	}

	if len(merged) == 0 && firstErr != nil {
		return nil, firstErr
	}

	// Cap detail enrichment to 70 most relevant projects for fast cold-load performance
	if len(merged) > 70 {
		merged = merged[:70]
	}

	// Concurrently enrich project detail pages (worker pool of 14)
	details := make([]tdlrDetail, len(merged))
	sem := make(chan struct{}, 14)
	var dWg sync.WaitGroup
	for i, item := range merged {
		dWg.Add(1)
		go func(idx int, pn string) {
			defer dWg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			dCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			if d, err := c.fetchDetail(dCtx, pn); err == nil {
				details[idx] = d
			}
		}(i, item.ProjectNumber)
	}
	dWg.Wait()

	devs := make([]Development, 0, len(merged))
	for i, it := range merged {
		d := details[i]
		cityStr := d.City
		if cityStr == "" {
			cityStr = c.cityName(it.City)
		}
		countyStr := d.County
		if countyStr == "" {
			countyStr = c.countyName(it.County)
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

		devs = append(devs, Development{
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

	sort.Slice(devs, func(i, j int) bool {
		return devs[i].FiledDate > devs[j].FiledDate
	})

	return devs, nil
}
