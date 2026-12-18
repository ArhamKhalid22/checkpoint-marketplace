package market

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

type product struct {
	Slug        string  `json:"slug"`
	Title       string  `json:"title"`
	Platform    string  `json:"platform"`
	Genre       string  `json:"genre"`
	Edition     string  `json:"edition"`
	Description string  `json:"description"`
	Image       string  `json:"image"`
	Retail      int     `json:"retailCents"`
	Price       *int    `json:"priceCents"`
	PriceRegion *string `json:"priceRegion,omitempty"`
	Discount    int     `json:"discount"`
	popularity  int
	score       int
	trigram     float64
}

type offer struct {
	ID          string `json:"id"`
	ProductSlug string `json:"productSlug"`
	Title       string `json:"title"`
	Platform    string `json:"platform"`
	Image       string `json:"image"`
	Seller      string `json:"seller"`
	Rating      int    `json:"rating"`
	Sales       int    `json:"sales"`
	Region      string `json:"region"`
	Base        int    `json:"baseCents"`
	Fee         int    `json:"feeCents"`
	Total       int    `json:"totalCents"`
	Stock       int    `json:"stock"`
}

type catalogFilter struct {
	query, platform, region, sort string
	maxPrice                      int
	deals                         bool
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

const productFields = "p.slug,p.title,p.platform,p.genre,p.edition,p.description,p.image,p.retail_cents,p.popularity"
const offerFields = `
	SELECT o.id,p.slug,p.title,p.platform,p.image,s.name,s.rating,s.sales,o.region,
	o.base_cents,o.fee_cents,o.base_cents+o.fee_cents,
	(SELECT COUNT(*) FROM inventory_keys k WHERE k.offer_id=o.id AND k.order_id IS NULL)
	FROM offers o JOIN products p ON p.slug=o.product_slug JOIN sellers s ON s.id=o.seller_id
`

func listOffers(ctx context.Context, db queryer, clause string, args ...any) ([]offer, error) {
	rows, err := db.QueryContext(ctx, offerFields+clause+" ORDER BY o.base_cents+o.fee_cents,s.rating DESC,o.id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]offer, 0)
	for rows.Next() {
		var o offer
		if err := rows.Scan(&o.ID, &o.ProductSlug, &o.Title, &o.Platform, &o.Image, &o.Seller, &o.Rating, &o.Sales,
			&o.Region, &o.Base, &o.Fee, &o.Total, &o.Stock); err != nil {
			return nil, err
		}
		result = append(result, o)
	}
	return result, rows.Err()
}

func catalog(ctx context.Context, db queryer, filter catalogFilter) ([]product, error) {
	query := normalize(filter.query)
	result, err := catalogMatches(ctx, db, filter, query, false)
	if err != nil {
		return nil, err
	}
	if query != "" && len(result) == 0 {
		result, err = catalogMatches(ctx, db, filter, query, true)
		if err != nil {
			return nil, err
		}
	}
	slices.SortFunc(result, func(a, b product) int {
		switch filter.sort {
		case "price-asc", "price-desc":
			if a.Price == nil && b.Price != nil {
				return 1
			}
			if a.Price != nil && b.Price == nil {
				return -1
			}
			if a.Price != nil && *a.Price != *b.Price {
				if filter.sort == "price-desc" {
					return *b.Price - *a.Price
				}
				return *a.Price - *b.Price
			}
		case "discount":
			if a.Discount != b.Discount {
				return b.Discount - a.Discount
			}
		case "name":
			if order := strings.Compare(a.Title, b.Title); order != 0 {
				return order
			}
		default:
			if a.score != b.score {
				return b.score - a.score
			}
			if a.trigram != b.trigram {
				return cmp.Compare(b.trigram, a.trigram)
			}
		}
		if a.popularity != b.popularity {
			return b.popularity - a.popularity
		}
		return strings.Compare(a.Slug, b.Slug)
	})
	return result, nil
}

func catalogMatches(ctx context.Context, db queryer, filter catalogFilter, query string, fallback bool) ([]product, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT `+productFields+`, best.total, best.region,
		       p.search_title, CASE WHEN $3='' THEN 0 ELSE public.word_similarity($3,p.search_title) END
		FROM products p
		LEFT JOIN LATERAL (
			SELECT o.base_cents + o.fee_cents AS total, o.region
			FROM offers o
			WHERE o.product_slug=p.slug AND ($1='' OR o.region='GLOBAL' OR o.region=$1)
			  AND EXISTS (SELECT 1 FROM inventory_keys k WHERE k.offer_id=o.id AND k.order_id IS NULL)
			ORDER BY total, (o.region='GLOBAL') DESC, o.id
			LIMIT 1
		) best ON true
		WHERE ($2='' OR p.platform=$2)
		AND ($3='' OR $4 OR p.search_title LIKE '%' || $3 || '%' OR p.search_title % $3 OR p.search_title %> $3)
		ORDER BY p.popularity DESC, p.slug
		LIMIT CASE WHEN $4 THEN 128 ELSE NULL END
	`, filter.region, filter.platform, query, fallback)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]product, 0)
	for rows.Next() {
		var p product
		var searchTitle string
		if err := rows.Scan(&p.Slug, &p.Title, &p.Platform, &p.Genre, &p.Edition, &p.Description, &p.Image,
			&p.Retail, &p.popularity, &p.Price, &p.PriceRegion, &searchTitle, &p.trigram); err != nil {
			return nil, err
		}
		if p.Price != nil && *p.Price < p.Retail {
			p.Discount = (p.Retail - *p.Price) * 100 / p.Retail
		}
		if filter.region != "" && p.Price == nil || filter.maxPrice != 0 && (p.Price == nil || *p.Price > filter.maxPrice) ||
			filter.deals && p.Discount == 0 {
			continue
		}
		p.score = searchScore(searchTitle, query)
		if query != "" && p.score == 0 {
			continue
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

func parseCatalog(q map[string][]string) (catalogFilter, error) {
	get := func(key string) string {
		values := q[key]
		if len(values) > 0 {
			return strings.TrimSpace(values[0])
		}
		return ""
	}
	f := catalogFilter{query: get("q"), platform: get("platform"), region: get("region"), sort: get("sort"), deals: get("deals") == "1"}
	if len([]rune(f.query)) > 80 {
		return f, fmt.Errorf("search is limited to 80 characters")
	}
	if !slices.Contains([]string{"", "Steam", "Xbox", "PlayStation"}, f.platform) {
		return f, fmt.Errorf("unknown platform")
	}
	if f.region != "" && !activationRegion(f.region) {
		return f, fmt.Errorf("unknown activation region")
	}
	if !slices.Contains([]string{"", "popular", "price-asc", "price-desc", "discount", "name"}, f.sort) {
		return f, fmt.Errorf("unknown sort order")
	}
	if raw := get("max"); raw != "" {
		price, err := strconv.Atoi(raw)
		if err != nil || price < 1 || price > 100000 {
			return f, fmt.Errorf("invalid maximum price")
		}
		f.maxPrice = price
	}
	return f, nil
}

func activationRegion(value string) bool { return value == "EU" || value == "NA" || value == "UK" }
func compatible(offerRegion, buyerRegion string) bool {
	return offerRegion == "GLOBAL" || offerRegion == buyerRegion
}

func normalize(s string) string {
	var result strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			result.WriteRune(r)
		} else {
			result.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(result.String()), " ")
}

func searchScore(title, query string) int {
	if query == "" {
		return 1
	}
	if title == query {
		return 1000
	}
	if strings.HasPrefix(title, query) {
		return 900
	}
	if strings.Contains(title, query) {
		return 800
	}
	score := 0
	titleTokens := strings.Fields(title)
	queryTokens := strings.Fields(query)
	for _, token := range queryTokens {
		best := 0
		for _, word := range titleTokens {
			match := 0
			switch {
			case word == token:
				match = 45
			case strings.HasPrefix(word, token):
				match = 40
			case strings.Contains(word, token) && len([]rune(token)) >= 3:
				match = 34
			default:
				typed, target := []rune(token), []rune(word)
				length := len(typed)
				limit := 1
				if length >= 7 || len(queryTokens) >= 2 && length >= 4 && len(target) >= 6 && typed[0] == target[0] {
					limit = 2
				}
				if length >= 3 {
					distance := editDistance(typed, target)
					// A mistyped prefix can be a better match than the full word.
					if length >= 4 && len(target) > length && typed[0] == target[0] {
						distance = min(distance, 1+editDistance(typed, target[:length]))
					}
					if distance <= limit {
						match = 27 - distance*5
					}
				}
			}
			best = max(best, match)
		}
		if best == 0 {
			return 0
		}
		score += best
	}
	return min(750, score)
}

// Optimal string alignment counts adjacent transposition as one edit.
func editDistance(a, b []rune) int {
	prev2, prev, curr := make([]int, len(b)+1), make([]int, len(b)+1), make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i, x := range a {
		curr[0] = i + 1
		for j, y := range b {
			cost := 1
			if x == y {
				cost = 0
			}
			curr[j+1] = min(curr[j]+1, prev[j+1]+1, prev[j]+cost)
			if i > 0 && j > 0 && x == b[j-1] && a[i-1] == y {
				curr[j+1] = min(curr[j+1], prev2[j-1]+1)
			}
		}
		prev2, prev, curr = prev, curr, prev2
	}
	return prev[len(b)]
}
