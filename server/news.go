package main

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

type NewsClient struct {
	httpClient *http.Client
}

func NewNewsClient() *NewsClient {
	return &NewsClient{
		httpClient: &http.Client{Timeout: 14 * time.Second},
	}
}

type rssDocument struct {
	Channel struct {
		Items []struct {
			Title   string `xml:"title"`
			Link    string `xml:"link"`
			PubDate string `xml:"pubDate"`
			Source  string `xml:"source"`
		} `xml:"item"`
	} `xml:"channel"`
}

func metroForLocation(city, county string) string {
	c := strings.ToLower(strings.TrimSpace(city))
	co := strings.ToLower(strings.TrimSpace(county))
	switch {
	case co == "williamson" || co == "travis" || co == "hays" || c == "leander" || c == "cedar park" || c == "austin" || c == "round rock" || c == "georgetown" || c == "kyle" || c == "san marcos":
		return "austin"
	case co == "collin" || co == "dallas" || co == "denton" || co == "tarrant" || c == "plano" || c == "frisco" || c == "mckinney" || c == "dallas" || c == "fort worth" || c == "denton":
		return "dfw"
	case co == "harris" || co == "fort bend" || co == "montgomery" || c == "houston" || c == "katy" || c == "sugar land" || c == "the woodlands":
		return "houston"
	case co == "bexar" || c == "san antonio":
		return "san_antonio"
	default:
		return "austin"
	}
}

func metroNewsConfig(metro string) (query string, matchTerms []string) {
	switch metro {
	case "dfw":
		return `("Dallas" OR "Plano" OR "Frisco" OR "McKinney" OR "Fort Worth") ("new restaurant" OR "coming soon" OR "opening" OR "retail" OR "mixed-use" OR "development") (site:communityimpact.com OR site:dallas.eater.com OR site:dallas.culturemap.com OR site:bizjournals.com)`,
			[]string{"dallas", "plano", "frisco", "mckinney", "fort worth", "denton", "allen", "irving", "richardson", "dfw", "north texas"}
	case "houston":
		return `("Houston" OR "Katy" OR "Woodlands" OR "Heights" OR "Sugar Land") ("new restaurant" OR "coming soon" OR "opening" OR "retail" OR "mixed-use" OR "development") (site:communityimpact.com OR site:houston.eater.com OR site:houston.culturemap.com OR site:bizjournals.com)`,
			[]string{"houston", "katy", "woodlands", "heights", "sugar land", "cypress", "tomball", "pearland", "spring"}
	case "san_antonio":
		return `("San Antonio" OR "New Braunfels" OR "Boerne") ("new restaurant" OR "coming soon" OR "opening" OR "retail" OR "mixed-use" OR "development") (site:communityimpact.com OR site:sanantonio.culturemap.com OR site:bizjournals.com)`,
			[]string{"san antonio", "new braunfels", "boerne", "pearl", "alamo"}
	default:
		return `("Leander" OR "Northline" OR "Cedar Park" OR "Round Rock" OR "Austin") ("new restaurant" OR "coming soon" OR "opening" OR "retail" OR "mixed-use" OR "development") (site:communityimpact.com OR site:austin.eater.com OR site:austin.culturemap.com OR site:bizjournals.com)`,
			[]string{"leander", "northline", "cedar park", "round rock", "georgetown", "austin", "liberty hill", "pflugerville", "kyle", "buda", "dripping springs"}
	}
}

var newsDevKeywords = []string{
	"open", "opening", "coming", "new ", "restaurant", "cafe", "coffee", "bar", "brewery",
	"retail", "shop", "store", "market", "grocery", "h-e-b", "heb", "sprouts", "plaza",
	"center", "development", "mixed-use", "northline", "bakery", "taco", "sushi", "pizza",
	"grill", "kitchen", "eatery", "dining", "gym", "fitness", "hotel", "apartments",
	"project", "construction", "breaks ground", "groundbreaking", "lease", "tenant", "impacts",
}

var newsNoiseKeywords = []string{
	"crash", "killed", "dead", "shooting", "indicted", "arrested", "police chief",
	"homicide", "murder", "hemp ban", "cedar fever", "allergy", "weather", "freeze",
	"election", "senate", "governor", "ice ", "doj ", "lawsuit",
}

func (c *NewsClient) FetchMetroNews(ctx context.Context, metro string, limit int) ([]NewsArticle, error) {
	if limit <= 0 || limit > 40 {
		limit = 24
	}
	query, matchTerms := metroNewsConfig(metro)

	params := url.Values{}
	params.Set("q", query)
	params.Set("hl", "en-US")
	params.Set("gl", "US")
	params.Set("ceid", "US:en")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://news.google.com/rss/search?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; TexasNewThings/1.0)")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var doc rssDocument
	if err := xml.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	articles := make([]NewsArticle, 0, limit)

	for i, it := range doc.Channel.Items {
		title := strings.TrimSpace(it.Title)
		if title == "" {
			continue
		}
		// Strip trailing " - Source Name" from Google News titles
		if it.Source != "" {
			title = strings.TrimSuffix(title, " - "+it.Source)
		}
		lower := strings.ToLower(title)

		if containsAny(lower, newsNoiseKeywords...) {
			continue
		}
		if !containsAny(lower, matchTerms...) {
			continue
		}
		if !containsAny(lower, newsDevKeywords...) {
			continue
		}

		key := lower
		if seen[key] {
			continue
		}
		seen[key] = true

		pubISO := ""
		if t, err := time.Parse(time.RFC1123Z, it.PubDate); err == nil {
			pubISO = t.UTC().Format("2006-01-02")
		} else if t, err := time.Parse(time.RFC1123, it.PubDate); err == nil {
			pubISO = t.UTC().Format("2006-01-02")
		}

		src := strings.TrimSpace(it.Source)
		if src == "" {
			src = "Local News"
		}

		articles = append(articles, NewsArticle{
			ID:          fmt.Sprintf("news-%s-%d", metro, i),
			Title:       title,
			Source:      src,
			PublishedAt: pubISO,
			URL:         strings.TrimSpace(it.Link),
			Metro:       metro,
		})
	}

	// Prioritize Leander/Northline stories if in Austin metro, then newest first
	sort.Slice(articles, func(i, j int) bool {
		if articles[i].PublishedAt != articles[j].PublishedAt {
			return articles[i].PublishedAt > articles[j].PublishedAt
		}
		return articles[i].Title < articles[j].Title
	})

	if len(articles) > limit {
		articles = articles[:limit]
	}
	return articles, nil
}
