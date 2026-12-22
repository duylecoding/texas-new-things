package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type TABCClient struct {
	httpClient *http.Client
}

func NewTABCClient() *TABCClient {
	return &TABCClient{
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}
}

type tabcPendingRow struct {
	ApplicationID     string `json:"application_id"`
	LicenseType       string `json:"license_type"`
	ApplicationStatus string `json:"applicationstatus"`
	SubmissionDate    string `json:"submission_date"`
	TradeName         string `json:"trade_name"`
	Owner             string `json:"owner"`
	Address           string `json:"address"`
	Address2          string `json:"address_2"`
	City              string `json:"city"`
	Zip               string `json:"zip"`
	County            string `json:"county"`
}

type tabcActiveRow struct {
	LicenseID         string `json:"license_id"`
	LicenseType       string `json:"license_type"`
	PrimaryStatus     string `json:"primary_status"`
	OriginalIssueDate string `json:"original_issue_date"`
	TradeName         string `json:"trade_name"`
	Owner             string `json:"owner"`
	Address           string `json:"address"`
	City              string `json:"city"`
	Zip               string `json:"zip"`
	County            string `json:"county"`
}

func tabcLicenseDesc(code string) string {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "MB":
		return "Mixed Beverage (Full Bar / Restaurant)"
	case "RM":
		return "Mixed Beverage Restaurant"
	case "BG":
		return "Wine & Beer Retailer (On-Premise)"
	case "BQ":
		return "Wine & Beer Retailer (Off-Premise)"
	case "BE":
		return "Malt Beverage Retailer"
	case "BF":
		return "Malt Beverage Off-Premise"
	case "P":
		return "Package Store (Liquor)"
	case "BP":
		return "Brewpub"
	case "BW":
		return "Brewer / Winery"
	case "G":
		return "Winery"
	case "FB":
		return "Food & Beverage Certificate"
	case "NT":
		return "Nonprofit / Event Permit"
	default:
		if code == "" {
			return "Alcohol Permit"
		}
		return "TABC Permit (" + code + ")"
	}
}

func escapeSoQL(s string) string {
	return strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(s)), "'", "''")
}

func (c *TABCClient) Search(ctx context.Context, city, county string, days int) ([]Development, error) {
	normCounty := strings.TrimSuffix(strings.ToUpper(strings.TrimSpace(county)), " COUNTY")
	normCity := strings.ToUpper(strings.TrimSpace(city))

	var whereGeo string
	if normCounty != "" {
		whereGeo = fmt.Sprintf("upper(county) = '%s'", escapeSoQL(normCounty))
	} else if normCity != "" {
		whereGeo = fmt.Sprintf("upper(city) = '%s'", escapeSoQL(normCity))
	} else {
		return nil, nil
	}

	cutoff := time.Now().AddDate(0, 0, -days).Format("2006-01-02")

	var (
		wg          sync.WaitGroup
		pendingRows []tabcPendingRow
		activeRows  []tabcActiveRow
		pendingErr  error
		activeErr   error
	)

	// 1. Pending TABC applications (all pending in county/city)
	wg.Add(1)
	go func() {
		defer wg.Done()
		q := url.Values{}
		q.Set("$where", whereGeo)
		q.Set("$order", "submission_date DESC")
		q.Set("$limit", "80")
		endpoint := "https://data.texas.gov/resource/mxm5-tdpj.json?" + q.Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			pendingErr = err
			return
		}
		resp, err := c.httpClient.Do(req)
		if err != nil {
			pendingErr = err
			return
		}
		defer resp.Body.Close()
		pendingErr = json.NewDecoder(resp.Body).Decode(&pendingRows)
	}()

	// 2. Recently issued TABC active licenses
	wg.Add(1)
	go func() {
		defer wg.Done()
		q := url.Values{}
		q.Set("$where", fmt.Sprintf("%s AND original_issue_date >= '%s'", whereGeo, cutoff))
		q.Set("$order", "original_issue_date DESC")
		q.Set("$limit", "80")
		endpoint := "https://data.texas.gov/resource/7hf9-qc9f.json?" + q.Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			activeErr = err
			return
		}
		resp, err := c.httpClient.Do(req)
		if err != nil {
			activeErr = err
			return
		}
		defer resp.Body.Close()
		activeErr = json.NewDecoder(resp.Body).Decode(&activeRows)
	}()

	wg.Wait()

	if pendingErr != nil && activeErr != nil {
		return nil, fmt.Errorf("TABC fetch failed: pending=%v, active=%v", pendingErr, activeErr)
	}

	devs := make([]Development, 0, len(pendingRows)+len(activeRows))
	seen := make(map[string]bool)

	for _, r := range pendingRows {
		title := strings.TrimSpace(r.TradeName)
		if title == "" {
			title = strings.TrimSpace(r.Owner)
		}
		if title == "" {
			continue
		}
		addr := strings.TrimSpace(r.Address)
		if a2 := strings.TrimSpace(r.Address2); a2 != "" {
			addr += ", " + a2
		}
		key := strings.ToLower(title + "|" + addr)
		if seen[key] {
			continue
		}
		seen[key] = true

		filed := r.SubmissionDate
		if len(filed) >= 10 {
			filed = filed[:10]
		}
		zip5 := r.Zip
		if len(zip5) > 5 {
			zip5 = zip5[:5]
		}

		licDesc := tabcLicenseDesc(r.LicenseType)
		cat, catLabel, highlight := classifyDevelopment(title, r.Owner, licDesc, r.LicenseType, SourceTABCPending)

		devs = append(devs, Development{
			ID:            "tabc-p-" + r.ApplicationID,
			Source:        SourceTABCPending,
			SourceLabel:   "TABC Pending",
			Title:         title,
			Subtitle:      licDesc,
			Category:      cat,
			CategoryLabel: catLabel,
			IsHighlight:   highlight,
			Address:       addr,
			City:          strings.TrimSpace(r.City),
			County:        strings.TrimSpace(r.County),
			Zip:           zip5,
			FiledDate:     filed,
			Status:        strings.TrimSpace(r.ApplicationStatus),
			Owner:         strings.TrimSpace(r.Owner),
			LicenseType:   licDesc,
			ScopeOfWork:   fmt.Sprintf("Pending %s application with the Texas Alcoholic Beverage Commission.", licDesc),
			SourceURL:     "https://data.texas.gov/dataset/Pending-Original-New-Primary-and-Subordinate-Licen/mxm5-tdpj",
		})
	}

	for _, r := range activeRows {
		title := strings.TrimSpace(r.TradeName)
		if title == "" {
			title = strings.TrimSpace(r.Owner)
		}
		if title == "" {
			continue
		}
		addr := strings.TrimSpace(r.Address)
		key := strings.ToLower(title + "|" + addr)
		if seen[key] {
			continue
		}
		seen[key] = true

		filed := r.OriginalIssueDate
		if len(filed) >= 10 {
			filed = filed[:10]
		}
		zip5 := r.Zip
		if len(zip5) > 5 {
			zip5 = zip5[:5]
		}

		licDesc := tabcLicenseDesc(r.LicenseType)
		cat, catLabel, highlight := classifyDevelopment(title, r.Owner, licDesc, r.LicenseType, SourceTABCActive)

		devs = append(devs, Development{
			ID:            "tabc-a-" + r.LicenseID,
			Source:        SourceTABCActive,
			SourceLabel:   "TABC Issued",
			Title:         title,
			Subtitle:      licDesc,
			Category:      cat,
			CategoryLabel: catLabel,
			IsHighlight:   highlight,
			Address:       addr,
			City:          strings.TrimSpace(r.City),
			County:        strings.TrimSpace(r.County),
			Zip:           zip5,
			FiledDate:     filed,
			Status:        "Active License",
			Owner:         strings.TrimSpace(r.Owner),
			LicenseType:   licDesc,
			ScopeOfWork:   fmt.Sprintf("Newly issued %s license (originally issued %s).", licDesc, filed),
			SourceURL:     "https://data.texas.gov/dataset/TABC-License-Information/7hf9-qc9f",
		})
	}

	return devs, nil
}
