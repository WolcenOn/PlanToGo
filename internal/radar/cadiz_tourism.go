package radar

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const cadizTourismURL = "https://www.cadizturismo.com/es/todos-los-eventos"
const cadizTourismDetailLimit = 45

func parseCadizTourismLinks(data []byte, base *url.URL) ([]string, error) {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var links []string
	seen := map[string]bool{}
	for _, a := range descendants(doc, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "a" }) {
		if !hasClass(a, "see-event") && !strings.EqualFold(nodeText(a), "Ver evento") {
			continue
		}
		raw := CanonicalURL(base, attr(a, "href"))
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Hostname() != base.Hostname() ||
			!strings.HasPrefix(u.Path, "/es/eventos/") || len(strings.TrimPrefix(u.Path, "/es/eventos/")) == 0 || seen[raw] {
			continue
		}
		seen[raw] = true
		links = append(links, raw)
	}
	if len(links) == 0 {
		return nil, errors.New("Cádiz tourism listing has no recognizable event links")
	}
	return links, nil
}

var cadizTourismDates = regexp.MustCompile(`^\s*(\d{2}\.\d{2}\.(?:\d{4}|\d{2}))(?:\s*[-–]\s*(\d{2}\.\d{2}\.(?:\d{4}|\d{2})))?\s*$`)

func tourDate(value string) string {
	for _, format := range []string{"02.01.2006", "02.01.06"} {
		if d, err := time.Parse(format, value); err == nil && d.Year() >= 2000 && d.Year() < 2100 {
			return d.Format("2006-01-02")
		}
	}
	return ""
}

func tourCategory(title, topic string) string {
	topic = strings.ToLower(strings.TrimSpace(topic))
	// These are the portal's explicit leisure categories, not inferred dates or venues.
	switch topic {
	case "deporte", "deportes":
		return ""
	case "ferias", "feria":
		if category := agendaCategory("", title); category == "gastronomia" || category == "mercado" {
			return category
		}
		return "feria"
	case "carnaval", "romerías", "romerias", "semana santa":
		return "fiesta"
	}
	if category := municipalCategory(title, topic); category != "" {
		return category
	}
	switch topic {
	case "navidad", "fiestas":
		return "fiesta"
	case "gastronomía", "gastronomia":
		return "gastronomia"
	case "ocio", "cultura", "ruta", "rutas":
		return "espectaculo"
	default:
		return ""
	}
}

// Read only published facts from the individual event page, rather than
// deriving a year from the abbreviated dates in the listing.
func parseCadizTourismDetail(data []byte, link string) (Item, bool, error) {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return Item{}, false, err
	}
	features := descendants(doc, func(n *html.Node) bool { return attr(n, "id") == "out-features" })
	headings := descendants(doc, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "h1" })
	if len(features) != 1 || len(headings) != 1 {
		return Item{}, false, errors.New("Cádiz tourism event detail not recognized")
	}
	var dateText, municipality, topic string
	for _, feature := range descendants(features[0], func(n *html.Node) bool { return hasClass(n, "feature") }) {
		value := plainText(nodeText(firstClass(feature, "feature-txt")), 240)
		if value == "" {
			continue
		}
		images := descendants(feature, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "img" })
		if len(images) != 1 {
			continue
		}
		switch path.Base(attr(images[0], "src")) {
		case "calendar-event.svg":
			dateText = value
		case "location.svg", "loc-events.svg":
			municipality = value
		default:
			if topic == "" {
				topic = value
			}
		}
	}
	title := plainText(nodeText(headings[0]), 400)
	match := cadizTourismDates.FindStringSubmatch(dateText)
	if title == "" || municipality == "" || len(match) != 3 || topic == "" {
		return Item{}, false, nil
	}
	start := tourDate(match[1])
	end := start
	if match[2] != "" {
		end = tourDate(match[2])
	}
	category := tourCategory(title, topic)
	if start == "" || end == "" || end < start || category == "" {
		return Item{}, false, nil
	}
	// The source identifies a municipality; it does not necessarily name a
	// venue (e.g. town-wide fairs). Don't invent a venue, price or schedule.
	return Item{
		URL: link, Title: title, Province: "Cádiz", Municipality: municipality,
		Category: category, StartDate: &start, EndDate: &end,
	}, true, nil
}

func fetchCadizTourism(ctx context.Context, client *http.Client, source Source) (feedResult, error) {
	if source.FeedURL != cadizTourismURL {
		return feedResult{}, errors.New("invalid Cádiz tourism URL")
	}
	ctx, cancel := context.WithTimeout(ctx, 110*time.Second)
	defer cancel()
	base, _ := url.Parse(cadizTourismURL)
	data, err := municipalFetch(ctx, client, source.FeedURL)
	if err != nil {
		return feedResult{}, err
	}
	links, err := parseCadizTourismLinks(data, base)
	if err != nil {
		return feedResult{}, err
	}
	var result feedResult
	failures := 0
	recognized := 0
	for i, link := range links {
		if i >= cadizTourismDetailLimit {
			break
		}
		select {
		case <-ctx.Done():
			failures++
		case <-time.After(750 * time.Millisecond):
		}
		if ctx.Err() != nil {
			break
		}
		data, err := municipalFetch(ctx, client, link)
		if err != nil {
			failures++
			continue
		}
		item, ok, err := parseCadizTourismDetail(data, link)
		if err != nil {
			failures++
			continue
		}
		recognized++
		if ok {
			result.items = append(result.items, item)
		}
	}
	if recognized == 0 || (failures > 0 && len(result.items) == 0) {
		return feedResult{}, errors.New("Cádiz tourism event details unavailable")
	}
	return result, nil
}
