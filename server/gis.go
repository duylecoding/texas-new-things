package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type CityGISClient struct {
	httpClient *http.Client
}

func NewCityGISClient() *CityGISClient {
	return &CityGISClient{
		httpClient: &http.Client{Timeout: 18 * time.Second},
	}
}

var reHrefExtract = regexp.MustCompile(`(?i)href=["']([^"']+)["']`)

func extractHref(htmlStr string) string {
	if m := reHrefExtract.FindStringSubmatch(htmlStr); len(m) == 2 {
		return strings.TrimSpace(m[1])
	}
	return ""
}

type leanderGISResp struct {
	Features []struct {
		Attributes struct {
			ObjectID        int    `json:"OBJECTID"`
			Project         string `json:"Project"`
			Description     string `json:"Description"`
			Features        string `json:"Features"`
			Status          string `json:"Status"`
			PropertyWebsite string `json:"Property_Website"`
			Brochure        string `json:"Brochure"`
		} `json:"attributes"`
		Geometry struct {
			Rings [][][]float64 `json:"rings"`
		} `json:"geometry"`
	} `json:"features"`
}

// FetchLeanderProjects pulls City of Leander Economic_Development_Projects ArcGIS layer
// with exact WGS84 polygon centroids, developer links, and leasing brochures.
func (c *CityGISClient) FetchLeanderProjects(ctx context.Context) ([]Development, error) {
	endpoint := "https://services1.arcgis.com/L0MLvN0Ay0iEjnCT/arcgis/rest/services/Economic_Development_Projects/FeatureServer/0/query?where=1%3D1&outFields=*&outSR=4326&f=json"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "TexasNewThings/1.0")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var parsed leanderGISResp
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}

	devs := make([]Development, 0, len(parsed.Features))

	for _, f := range parsed.Features {
		a := f.Attributes
		title := strings.TrimSpace(a.Project)
		if title == "" {
			continue
		}

		statusLower := strings.ToLower(strings.TrimSpace(a.Status))
		if containsAny(
			statusLower,
			"completed",
			"fully leased",
			"opening spring 2026",
			"opening summer 2026",
			"opening fall 2026",
			"delivering in q2 2026",
			"anticipated for q3 2025",
		) {
			continue
		}

		// Compute polygon centroid in WGS84
		var lat, lng float64
		if len(f.Geometry.Rings) > 0 && len(f.Geometry.Rings[0]) > 0 {
			pts := f.Geometry.Rings[0]
			var sumLat, sumLng float64
			for _, p := range pts {
				if len(p) >= 2 {
					sumLng += p[0]
					sumLat += p[1]
				}
			}
			lat = sumLat / float64(len(pts))
			lng = sumLng / float64(len(pts))
		}

		website := extractHref(a.PropertyWebsite)
		brochure := extractHref(a.Brochure)
		if brochure == website || strings.Contains(strings.ToLower(a.Brochure), "no brochure") {
			brochure = ""
		}
		sourceURL := website
		if sourceURL == "" {
			sourceURL = "https://gis-leander.hub.arcgis.com/"
		}

		scope := strings.TrimSpace(a.Description)
		if feat := strings.TrimSpace(a.Features); feat != "" {
			if scope != "" {
				scope += " " + feat
			} else {
				scope = feat
			}
		}

		cat, catLabel, highlight := classifyDevelopment(title, a.Status, scope, "", SourceCityGIS)
		// Master-planned economic development projects are always worth highlighting unless pure industrial
		if cat != CategoryOfficeInd {
			highlight = true
		}

		devs = append(devs, Development{
			ID:                  fmt.Sprintf("gis-leander-%d", a.ObjectID),
			Source:              SourceCityGIS,
			SourceLabel:         "City GIS",
			Title:               titleCaseSmart(title),
			Subtitle:            "Leander Economic Development Project",
			Category:            cat,
			CategoryLabel:       catLabel,
			IsHighlight:         highlight,
			Address:             "Leander Economic Development Site",
			City:                "Leander",
			County:              "Williamson",
			Lat:                 lat,
			Lng:                 lng,
			ApproximateLocation: lat == 0 || lng == 0,
			FiledDate:           "",
			Status:              strings.TrimSpace(a.Status),
			ScopeOfWork:         scope,
			BrochureURL:         brochure,
			SourceURL:           sourceURL,
		})
	}
	return devs, nil
}

type austinPermitRow struct {
	PermitNumber      string `json:"permit_number"`
	PermitClassMapped string `json:"permit_class_mapped"`
	WorkClass         string `json:"work_class"`
	Description       string `json:"description"`
	IssueDate         string `json:"issue_date"`
	OriginalAddress1  string `json:"original_address1"`
	OriginalCity      string `json:"original_city"`
	OriginalZip       string `json:"original_zip"`
	TotalJobValuation string `json:"total_job_valuation"`
	TotalNewAddSqft   string `json:"total_new_add_sqft"`
	Latitude          string `json:"latitude"`
	Longitude         string `json:"longitude"`
	Link              string `json:"link"`
	ContractorCompany string `json:"contractor_company_name"`
}

// FetchAustinCommercialPermits pulls major commercial construction & finish-out permits
// from City of Austin Open Data (data.austintexas.gov/resource/3syk-w9eu.json).
func (c *CityGISClient) FetchAustinCommercialPermits(ctx context.Context, days int, limit int) ([]Development, error) {
	if limit <= 0 || limit > 60 {
		limit = 35
	}
	cutoff := time.Now().AddDate(0, 0, -days).Format("2006-01-02T00:00:00.000")
	q := url.Values{}
	q.Set("$where", fmt.Sprintf("permit_class LIKE 'C-%%' AND issue_date >= '%s' AND total_job_valuation >= 250000", cutoff))
	q.Set("$order", "issue_date DESC")
	q.Set("$limit", strconv.Itoa(limit))

	endpoint := "https://data.austintexas.gov/resource/3syk-w9eu.json?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "TexasNewThings/1.0")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Austin Open Data returned HTTP %d", resp.StatusCode)
	}

	var rows []austinPermitRow
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		return nil, err
	}

	devs := make([]Development, 0, len(rows))
	seen := make(map[string]bool)

	for _, r := range rows {
		addr := strings.TrimSpace(r.OriginalAddress1)
		if addr == "" {
			continue
		}
		key := strings.ToLower(addr + "|" + r.WorkClass)
		if seen[key] {
			continue
		}
		seen[key] = true

		lat, _ := strconv.ParseFloat(r.Latitude, 64)
		lng, _ := strconv.ParseFloat(r.Longitude, 64)
		cost, _ := strconv.ParseFloat(r.TotalJobValuation, 64)
		filed := r.IssueDate
		if len(filed) >= 10 {
			filed = filed[:10]
		}

		desc := strings.TrimSpace(r.Description)
		title := titleCaseSmart(addr)
		if r.WorkClass != "" {
			title = fmt.Sprintf("%s (%s)", titleCaseSmart(addr), r.WorkClass)
		}

		cat, catLabel, highlight := classifyDevelopment(title, r.WorkClass, desc, "", SourceCityGIS)
		srcURL := strings.TrimSpace(r.Link)
		if srcURL == "" {
			srcURL = "https://data.austintexas.gov/Building-and-Development/Issued-Construction-Permits/3syk-w9eu"
		}

		sqft := ""
		if r.TotalNewAddSqft != "" && r.TotalNewAddSqft != "0" {
			sqft = r.TotalNewAddSqft + " sq ft"
		}

		devs = append(devs, Development{
			ID:                  "gis-austin-" + r.PermitNumber,
			Source:              SourceCityGIS,
			SourceLabel:         "Austin Permit",
			Title:               title,
			Subtitle:            "City of Austin Commercial Permit",
			Category:            cat,
			CategoryLabel:       catLabel,
			IsHighlight:         highlight,
			Address:             titleCaseSmart(addr),
			City:                "Austin",
			County:              "Travis",
			Zip:                 strings.TrimSpace(r.OriginalZip),
			Lat:                 lat,
			Lng:                 lng,
			ApproximateLocation: lat == 0 || lng == 0,
			FiledDate:           filed,
			EstimatedCost:       cost,
			SquareFootage:       sqft,
			WorkType:            r.WorkClass,
			Status:              "Issued Permit",
			ScopeOfWork:         desc,
			Owner:               titleCaseSmart(r.ContractorCompany),
			SourceURL:           srcURL,
		})
	}
	return devs, nil
}

// Search pulls relevant City GIS / municipal economic development layers for the searched region.
func (c *CityGISClient) Search(ctx context.Context, city, county string, days int) []Development {
	normCity := strings.ToLower(strings.TrimSpace(city))
	normCounty := strings.ToLower(strings.TrimSpace(county))
	var out []Development

	if normCity == "leander" || normCity == "cedar park" || normCounty == "williamson" {
		if items, err := c.FetchLeanderProjects(ctx); err == nil {
			out = append(out, items...)
		}
	}
	if normCity == "austin" || normCounty == "travis" {
		if items, err := c.FetchAustinCommercialPermits(ctx, days, 35); err == nil {
			out = append(out, items...)
		}
	}
	return out
}
