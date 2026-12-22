package main

type Category string

const (
	CategoryFoodDrink       Category = "food_drink"
	CategoryRetail          Category = "retail"
	CategoryEntertainment   Category = "entertainment"
	CategoryFitnessMedical  Category = "fitness_medical"
	CategoryMixedUse        Category = "mixed_use"
	CategoryOfficeInd       Category = "office_industrial"
	CategoryCivicOther      Category = "civic_other"
)

type Source string

const (
	SourceTDLR        Source = "tdlr"
	SourceTABCPending Source = "tabc_pending"
	SourceTABCActive  Source = "tabc_active"
	SourceComptroller Source = "comptroller"
	SourceCityGIS     Source = "city_gis"
)

type LocationSuggestion struct {
	Label  string  `json:"label"`
	Name   string  `json:"name"`
	City   string  `json:"city"`
	County string  `json:"county"`
	State  string  `json:"state"`
	Zip    string  `json:"zip,omitempty"`
	Lat    float64 `json:"lat"`
	Lng    float64 `json:"lng"`
}

type Development struct {
	ID                  string   `json:"id"`
	Source              Source   `json:"source"`
	SourceLabel         string   `json:"sourceLabel"`
	Title               string   `json:"title"`
	Subtitle            string   `json:"subtitle,omitempty"`
	Category            Category `json:"category"`
	CategoryLabel       string   `json:"categoryLabel"`
	IsHighlight         bool     `json:"isHighlight"`
	Address             string   `json:"address"`
	City                string   `json:"city"`
	County              string   `json:"county,omitempty"`
	Zip                 string   `json:"zip,omitempty"`
	Lat                 float64  `json:"lat"`
	Lng                 float64  `json:"lng"`
	ApproximateLocation bool     `json:"approximateLocation"`
	DistanceMiles       float64  `json:"distanceMiles"`
	FiledDate           string   `json:"filedDate"`
	StartDate           string   `json:"startDate,omitempty"`
	CompletionDate      string   `json:"completionDate,omitempty"`
	EstimatedCost       float64  `json:"estimatedCost,omitempty"`
	SquareFootage       string   `json:"squareFootage,omitempty"`
	WorkType            string   `json:"workType,omitempty"`
	Status              string   `json:"status,omitempty"`
	ScopeOfWork         string   `json:"scopeOfWork,omitempty"`
	Owner               string   `json:"owner,omitempty"`
	Tenant              string   `json:"tenant,omitempty"`
	DesignFirm          string   `json:"designFirm,omitempty"`
	LicenseType         string   `json:"licenseType,omitempty"`
	BrochureURL         string   `json:"brochureUrl,omitempty"`
	SourceURL           string   `json:"sourceUrl"`
}

type NewsArticle struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Source      string `json:"source"`
	PublishedAt string `json:"publishedAt"`
	URL         string `json:"url"`
	Metro       string `json:"metro"`
}

type SearchMeta struct {
	QueryAddress   string  `json:"queryAddress"`
	ResolvedLabel  string  `json:"resolvedLabel"`
	City           string  `json:"city"`
	County         string  `json:"county"`
	Lat            float64 `json:"lat"`
	Lng            float64 `json:"lng"`
	RadiusMiles    float64 `json:"radiusMiles"`
	Days           int     `json:"days"`
	TotalFound     int     `json:"totalFound"`
	TDLRCount      int     `json:"tdlrCount"`
	TABCCount      int     `json:"tabcCount"`
	Cached         bool    `json:"cached"`
	FetchMillis    int64   `json:"fetchMillis"`
	GeneratedAt    string  `json:"generatedAt"`
	Warnings       []string `json:"warnings,omitempty"`
}

type DevelopmentsResponse struct {
	Meta  SearchMeta    `json:"meta"`
	Items []Development `json:"items"`
}
