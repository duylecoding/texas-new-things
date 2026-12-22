package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type ComptrollerClient struct {
	httpClient *http.Client
}

func NewComptrollerClient() *ComptrollerClient {
	return &ComptrollerClient{
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}
}

type comptrollerRow struct {
	TaxpayerNumber        string `json:"taxpayer_number"`
	TaxpayerName          string `json:"taxpayer_name"`
	OutletNumber          string `json:"outlet_number"`
	OutletName            string `json:"outlet_name"`
	OutletAddress         string `json:"outlet_address"`
	OutletCity            string `json:"outlet_city"`
	OutletZipCode         string `json:"outlet_zip_code"`
	OutletNAICSCode       string `json:"outlet_naics_code"`
	OutletPermitIssueDate string `json:"outlet_permit_issue_date"`
	OutletFirstSalesDate  string `json:"outlet_first_sales_date"`
}

var reAptUnit = regexp.MustCompile(`(?i)\b(APT\.?|APARTMENT|#\s*\d{3,4})\b`)

func comptrollerCategoryFromNAICS(naics string) (Category, string, string) {
	switch {
	case strings.HasPrefix(naics, "722511"):
		return CategoryFoodDrink, categoryLabel(CategoryFoodDrink), "Full-Service Restaurant"
	case strings.HasPrefix(naics, "722513"):
		return CategoryFoodDrink, categoryLabel(CategoryFoodDrink), "Quick-Service Restaurant"
	case strings.HasPrefix(naics, "722515"):
		return CategoryFoodDrink, categoryLabel(CategoryFoodDrink), "Coffee, Snack & Beverage Shop"
	case strings.HasPrefix(naics, "722410"):
		return CategoryFoodDrink, categoryLabel(CategoryFoodDrink), "Bar / Drinking Place"
	case strings.HasPrefix(naics, "722"):
		return CategoryFoodDrink, categoryLabel(CategoryFoodDrink), "Food & Beverage"
	case strings.HasPrefix(naics, "713940"):
		return CategoryFitnessMedical, categoryLabel(CategoryFitnessMedical), "Fitness & Recreation Center"
	case strings.HasPrefix(naics, "713"):
		return CategoryEntertainment, categoryLabel(CategoryEntertainment), "Amusement & Recreation"
	case strings.HasPrefix(naics, "4451"):
		return CategoryRetail, categoryLabel(CategoryRetail), "Grocery / Supermarket"
	case strings.HasPrefix(naics, "445"):
		return CategoryRetail, categoryLabel(CategoryRetail), "Specialty Food / Beverage Retail"
	default:
		return CategoryRetail, categoryLabel(CategoryRetail), "Retail Business"
	}
}

func titleCaseSmart(s string) string {
	words := strings.Fields(strings.ToLower(strings.TrimSpace(s)))
	acronyms := map[string]string{
		"llc": "LLC", "inc": "Inc.", "inc.": "Inc.", "tx": "TX", "heb": "H-E-B",
		"bbq": "BBQ", "usa": "USA", "us": "US", "nw": "NW", "ne": "NE", "sw": "SW", "se": "SE",
	}
	for i, w := range words {
		if rep, ok := acronyms[w]; ok {
			words[i] = rep
		} else if len(w) > 0 {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

// Search fetches newly issued Texas Comptroller sales tax permits for restaurants, cafes,
// grocery/specialty retail, fitness centers, and entertainment venues in the given city.
func (c *ComptrollerClient) Search(ctx context.Context, city string, days int, limit int) ([]Development, error) {
	normCity := strings.ToUpper(strings.TrimSpace(city))
	if normCity == "" {
		return nil, nil
	}
	if limit <= 0 || limit > 80 {
		limit = 45
	}

	cutoff := time.Now().AddDate(0, 0, -days).Format("2006-01-02T00:00:00.000")

	// Focus on brick-and-mortar consumer spots:
	// 722511-722515 (Restaurants, Coffee/Snack), 722410 (Bars), 445110-445310 (Grocery/Specialty Food), 713940 (Gyms/Fitness), 713110-713990 (Entertainment)
	where := fmt.Sprintf(
		"outlet_city = '%s' AND outlet_permit_issue_date >= '%s' AND ((outlet_naics_code >= 722410 AND outlet_naics_code <= 722515) OR (outlet_naics_code >= 445110 AND outlet_naics_code <= 445310) OR (outlet_naics_code >= 713110 AND outlet_naics_code <= 713990))",
		escapeSoQL(normCity),
		cutoff,
	)

	q := url.Values{}
	q.Set("$where", where)
	q.Set("$order", "outlet_permit_issue_date DESC")
	q.Set("$limit", fmt.Sprintf("%d", limit))

	endpoint := "https://data.texas.gov/resource/jrea-zgmq.json?" + q.Encode()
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
		return nil, fmt.Errorf("comptroller API returned HTTP %d", resp.StatusCode)
	}

	var rows []comptrollerRow
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		return nil, err
	}

	devs := make([]Development, 0, len(rows))
	seen := make(map[string]bool)

	for _, r := range rows {
		addr := strings.TrimSpace(r.OutletAddress)
		if addr == "" || reAptUnit.MatchString(addr) {
			// Skip home-based apartment registrations to keep map commercial & high-signal
			continue
		}

		name := strings.TrimSpace(r.OutletName)
		if name == "" {
			name = strings.TrimSpace(r.TaxpayerName)
		}
		if name == "" {
			continue
		}

		key := strings.ToLower(name + "|" + addr)
		if seen[key] {
			continue
		}
		seen[key] = true

		filed := r.OutletPermitIssueDate
		if len(filed) >= 10 {
			filed = filed[:10]
		}
		firstSales := r.OutletFirstSalesDate
		if len(firstSales) >= 10 {
			firstSales = firstSales[:10]
		}

		cat, catLabel, naicsDesc := comptrollerCategoryFromNAICS(r.OutletNAICSCode)
		zip5 := r.OutletZipCode
		if len(zip5) > 5 {
			zip5 = zip5[:5]
		}

		scope := fmt.Sprintf("New Texas Sales Tax Permit (%s, NAICS %s).", naicsDesc, r.OutletNAICSCode)
		if firstSales != "" {
			scope = fmt.Sprintf("New Texas Sales Tax Permit (%s, NAICS %s). First sales date: %s.", naicsDesc, r.OutletNAICSCode, firstSales)
		}

		devs = append(devs, Development{
			ID:            fmt.Sprintf("txcomp-%s-%s", r.TaxpayerNumber, r.OutletNumber),
			Source:        SourceComptroller,
			SourceLabel:   "Sales Tax Permit",
			Title:         titleCaseSmart(name),
			Subtitle:      naicsDesc,
			Category:      cat,
			CategoryLabel: catLabel,
			IsHighlight:   true,
			Address:       titleCaseSmart(addr),
			City:          titleCaseSmart(r.OutletCity),
			Zip:           zip5,
			FiledDate:     filed,
			StartDate:     firstSales,
			Status:        "Active Sales Tax Permit",
			Owner:         titleCaseSmart(r.TaxpayerName),
			ScopeOfWork:   scope,
			SourceURL:     "https://data.texas.gov/Government-and-Taxes/Active-Sales-Tax-Permit-Holders/jrea-zgmq",
		})
	}

	return devs, nil
}
