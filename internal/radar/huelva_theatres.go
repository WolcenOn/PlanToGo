package radar

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const huelvaTheatresURL = "https://entradas.huelva.es/"

var huelvaDate = regexp.MustCompile(`(?i)(?:^|\s)(\d{1,2})\s+(?:de\s+)?(enero|febrero|marzo|abril|mayo|junio|julio|agosto|septiembre|octubre|noviembre|diciembre)\s+(?:de\s+)?(20\d{2})(?:\s|[.,]|$)`)
var huelvaPrice = regexp.MustCompile(`(?i)^(?:desde\s+)?\d+(?:[.,]\d{1,2})?\s*(?:€|euros?)$|^(?:entrada\s+)?(?:gratuita|gratuito|gratis)$`)

func huelvaDay(value string) string {
	matches := huelvaDate.FindAllStringSubmatch(strings.Join(strings.Fields(value), " "), 3)
	if len(matches) != 1 {
		return ""
	}
	day, _ := strconv.Atoi(matches[0][1])
	year, _ := strconv.Atoi(matches[0][3])
	date := fmt.Sprintf("%04d-%02d-%02d", year, spanishMonths[strings.ToLower(matches[0][2])], day)
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return ""
	}
	return date
}

func huelvaProductLink(base *url.URL, raw string) string {
	target := CanonicalURL(base, raw)
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "https" || u.Host != base.Host || u.User != nil ||
		!strings.HasPrefix(u.Path, "/es/productos/descripcion/") || len(strings.TrimPrefix(u.Path, "/es/productos/descripcion/")) == 0 {
		return ""
	}
	return target
}

// Locate explicit card labels, including markup with a nested bold label.
// Prefer the smallest matching field; never extract a value from a whole card.
func huelvaCardField(card *html.Node, label string) string {
	var values []string
	for _, n := range descendants(card, func(n *html.Node) bool {
		return n.Type == html.ElementNode && (n.Data == "p" || n.Data == "div" || n.Data == "li" || n.Data == "span" || n.Data == "strong" || n.Data == "b")
	}) {
		value := nodeText(n)
		before, after, ok := strings.Cut(value, ":")
		if !ok || strings.ToLower(strings.TrimSpace(before)) != label || strings.TrimSpace(after) == "" || len(after) > 400 {
			continue
		}
		values = append(values, strings.TrimSpace(after))
	}
	if len(values) == 0 {
		return ""
	}
	shortest := values[0]
	for _, value := range values[1:] {
		if len(value) < len(shortest) {
			shortest = value
		}
	}
	for _, value := range values {
		if value != shortest && !strings.HasPrefix(value, shortest+" ") {
			return ""
		}
	}
	return plainText(shortest, 240)
}

func huelvaCategory(card *html.Node) string {
	// Exact category tags, not film titles or editorial text.
	for _, n := range descendants(card, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data != "h2" }) {
		switch strings.ToLower(nodeText(n)) {
		case "cine":
			return "cine"
		case "música", "musica", "concierto", "musical":
			return "concierto"
		case "teatro", "danza":
			return "teatro"
		case "humor", "monólogo", "monologo":
			return "monologo"
		case "flamenco":
			return "flamenco"
		case "festival":
			return "festival"
		case "infantil", "familiar":
			return "familiar"
		}
	}
	return "espectaculo"
}

func parseHuelvaTheatres(data []byte, base *url.URL) ([]Item, error) {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var items []Item
	seen := map[string]bool{}
	for _, heading := range descendants(doc, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "h2" }) {
		title := plainText(nodeText(heading), 400)
		if title == "" {
			continue
		}
		for card := heading.Parent; card != nil && card.Data != "body"; card = card.Parent {
			if len(descendants(card, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "h2" })) != 1 {
				break
			}
			targets := map[string]bool{}
			for _, link := range descendants(card, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "a" }) {
				if link := huelvaProductLink(base, attr(link, "href")); link != "" {
					targets[link] = true
				}
			}
			if len(targets) != 1 {
				continue
			}
			var target string
			for link := range targets {
				target = link
			}
			venue := huelvaCardField(card, "lugar")
			// A heading may be inside the body of the card, while the metadata
			// header is a sibling. Continue upwards until both are present.
			if venue == "" {
				continue
			}
			dateText := huelvaCardField(card, "fecha")
			day := huelvaDay(dateText)
			if dateText == "" {
				day = huelvaDay(nodeText(card))
			}
			if day == "" {
				continue
			}
			// If multiple dates are printed on a card, accept only agreement
			// between the labeled date and the displayed date header.
			invalidDate := false
			for _, m := range huelvaDate.FindAllStringSubmatch(nodeText(card), 10) {
				if other := huelvaDay(strings.TrimSpace(m[0])); other != "" && other != day {
					invalidDate = true
				}
			}
			if invalidDate {
				continue
			}
			if seen[target] {
				break
			}
			schedule := huelvaCardField(card, "hora")
			price := huelvaCardField(card, "precio")
			if !huelvaPrice.MatchString(price) {
				price = ""
			}
			category := huelvaCategory(card)
			item := Item{URL: target, Title: title, Venue: venue, Province: "Huelva", Municipality: "Huelva",
				Category: category, StartDate: &day, EndDate: &day, Schedule: schedule, Price: price, DetailsKnown: true}
			if category == "cine" {
				item.Showtime = agendaScreeningTime(day, day, schedule)
			}
			// Link to the public information page, not an inferred ticket
			// purchase URL. Price is only a published tariff, not availability.
			items = append(items, item)
			seen[target] = true
			break
		}
	}
	if len(items) == 0 || len(items) > 100 {
		return nil, errors.New("Huelva theatre listing not recognized or over limit")
	}
	return items, nil
}

func fetchHuelvaTheatres(ctx context.Context, client *http.Client, source Source) (feedResult, error) {
	if source.ID != "huelva-teatros" || source.FeedURL != huelvaTheatresURL {
		return feedResult{}, errors.New("invalid Huelva theatre source")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	data, err := municipalFetch(ctx, client, huelvaTheatresURL)
	if err != nil {
		return feedResult{}, err
	}
	base, _ := url.Parse(huelvaTheatresURL)
	items, err := parseHuelvaTheatres(data, base)
	if err != nil {
		return feedResult{}, err
	}
	// The municipal listing may be paginated: never withdraw unseen events
	// solely because a partial listing has changed.
	return feedResult{items: items, attribution: "Origen de los datos: Ayuntamiento de Huelva · programación publicada en entradas.huelva.es"}, nil
}
