package main

import "strings"

func categoryLabel(c Category) string {
	switch c {
	case CategoryFoodDrink:
		return "Food & Drink"
	case CategoryRetail:
		return "Retail & Shops"
	case CategoryEntertainment:
		return "Entertainment"
	case CategoryFitnessMedical:
		return "Fitness & Medical"
	case CategoryMixedUse:
		return "Mixed-Use & Dev"
	case CategoryOfficeInd:
		return "Office & Industrial"
	default:
		return "Civic & Other"
	}
}

func isHighlightCategory(c Category) bool {
	switch c {
	case CategoryFoodDrink, CategoryRetail, CategoryEntertainment, CategoryFitnessMedical, CategoryMixedUse:
		return true
	default:
		return false
	}
}

func classifyDevelopment(title, subtitle, scope, licenseType string, source Source) (Category, string, bool) {
	// TABC license types are strong signals
	if source == SourceTABCPending || source == SourceTABCActive {
		lt := strings.ToUpper(strings.TrimSpace(licenseType))
		text := strings.ToLower(title + " " + subtitle)
		if containsAny(text, "padel", "pickleball", "playscape", "bowling", "arcade", "cinema", "theater", "theatre", "golf", "arts", "film", "club", "entertainment", "park") {
			return CategoryEntertainment, categoryLabel(CategoryEntertainment), true
		}
		if containsAny(text, "liquor", "spirits", "wine & spirits", "convenience", "mart", "market", "grocery", "h-e-b", "heb", "target", "walmart", "fast break", "fuel", "gas", "7-eleven", "circle k", "shell", "chevron", "exxon", "valero", "total wine", "spec's", "twin liquors") || lt == "P" || lt == "BQ" || lt == "BF" {
			return CategoryRetail, categoryLabel(CategoryRetail), true
		}
		return CategoryFoodDrink, categoryLabel(CategoryFoodDrink), true
	}

	text := strings.ToLower(strings.Join([]string{title, subtitle, scope}, " "))

	// Check civic / schools / utilities first so school cafeterias don't get marked as restaurants
	if containsAny(text, "school", "academy", "isd", "elementary", "middle school", "high school", "university", "college", "church", "fire station", "police", "water treatment", "wastewater", "lift station", "substation", "public right of way", "drainage", "roadway", "municipal", "city hall", "library", "courthouse", "post office") {
		return CategoryCivicOther, categoryLabel(CategoryCivicOther), false
	}

	// Food & Drink
	if containsAny(text, "restaurant", "sushi", "thai", "grill", "cafe", "coffee", "starbucks", "dutch bros", "bakery", "pizza", "taco", "burger", "wings", "bbq", "barbecue", "ramen", "noodle", "boba", "tea", "brewery", "tavern", "pub", "bar ", " bar", "steakhouse", "bistro", "kitchen", "eatery", "food", "dining", "chuy", "chipotle", "chick-fil-a", "whataburger", "mcdonald", "wendy", "sonic", "panera", "torchy", "cava", "sweetgreen", "ice cream", "gelato", "donut", "dough", "deli", "sandwich", "seafood", "cantina", "pizzeria", "patisserie", "juice", "smoothie", "diner") {
		return CategoryFoodDrink, categoryLabel(CategoryFoodDrink), true
	}

	// Entertainment & Recreation
	if containsAny(text, "padel", "pickleball", "playscape", "bowling", "arcade", "cinema", "theater", "theatre", "golf", "topgolf", "museum", "gallery", "amusement", "trampoline", "pickle", "stadium", "arena", "concert", "park ", "parkway trail", "recreation", "community center", "clubhouse", "amenity center", "pool", "aquatic") {
		return CategoryEntertainment, categoryLabel(CategoryEntertainment), true
	}

	// Fitness & Medical
	if containsAny(text, "fitness", "gym", "pilates", "yoga", "crossfit", "health club", "athletic", "spa", "salon", "barber", "nail", "dental", "dentist", "orthodont", "medical", "clinic", "hospital", "urgent care", "emergency", "baylor scott", "st. david", "ascension", "seton", "doctor", "physician", "therapy", "chiropract", "optometr", "eye care", "veterinar", "vet ", "animal hospital", "pediatric", "dermatolog", "surgery", "imaging", "pharmacy", "cvs", "walgreens") {
		return CategoryFitnessMedical, categoryLabel(CategoryFitnessMedical), true
	}

	// Retail & Shops
	if containsAny(text, "retail", "store", "shop", "boutique", "grocery", "supermarket", "h-e-b", "heb ", "whole foods", "trader joe", "costco", "target", "walmart", "home depot", "lowe's", "auto parts", "autozone", "o'reilly", "tire", "car wash", "dealership", "petco", "petsmart", "bank", "credit union", "chase", "wells fargo", "hotel", "inn ", "suites", "marriott", "hilton", "hyatt", "convenience", "gas station", "fuel", "shell building", "strip center", "plaza", "marketplace", "shopping") {
		return CategoryRetail, categoryLabel(CategoryRetail), true
	}

	// Mixed-Use / Master-Planned / Multi-Family
	if containsAny(text, "mixed-use", "mixed use", "northline", "town square", "town center", "apartments", "multifamily", "multi-family", "residences", "living", "senior living", "village", "crossing", "commons", "block ", "phase ", "pad site", "development") {
		return CategoryMixedUse, categoryLabel(CategoryMixedUse), true
	}

	// Office & Industrial
	if containsAny(text, "office", "warehouse", "industrial", "distribution", "logistics", "manufacturing", "flex space", "business park", "tech center", "data center", "storage", "self-storage", "self storage", "freehill", "corporate", "headquarters") {
		return CategoryOfficeInd, categoryLabel(CategoryOfficeInd), false
	}

	return CategoryMixedUse, categoryLabel(CategoryMixedUse), true
}

func containsAny(s string, terms ...string) bool {
	for _, t := range terms {
		if strings.Contains(s, t) {
			return true
		}
	}
	return false
}
