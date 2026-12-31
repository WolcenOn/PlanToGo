package radar

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const clmHost = "agendacultural.castillalamancha.es"

var clmProvinces = map[string]string{
	"/Albacete": "Albacete", "/ciudadreal": "Ciudad Real", "/cuenca": "Cuenca",
	"/guadalajara": "Guadalajara", "/toledo": "Toledo",
}

func clmCategory(title, topic, kind string) string {
	name := strings.ToLower(title + " " + topic)
	for _, rule := range []struct {
		category string
		terms    []string
	}{
		{"senderismo", []string{"senderismo", "ruta de senderismo", "ruta senderista"}},
		{"paintball", []string{"paintball"}},
		{"escape", []string{"escape room", "scape room", "escape game"}},
		{"realidadvirtual", []string{"realidad virtual", "virtual reality"}},
		{"turismoactivo", []string{"turismo activo", "ecoturismo", "multiaventura"}},
	} {
		for _, term := range rule.terms {
			if strings.Contains(name, term) {
				return rule.category
			}
		}
	}
	if kind == "actividad" {
		return "visita"
	}
	if category := municipalCategory(title, topic); category != "" {
		return category
	}
	return "espectaculo"
}

func clmDateBlock(n *html.Node) (string, *string, *string, bool) {
	if n == nil {
		return "", nil, nil, false
	}
	values := map[string]bool{}
	for _, item := range descendants(n, func(c *html.Node) bool { return hasClass(c, "field__item") }) {
		values[nodeText(item)] = true
	}
	if len(values) != 1 {
		return "", nil, nil, false
	}
	for value := range values {
		if strings.EqualFold(value, "Actividad permanente") {
			return "actividad", nil, nil, true
		}
		parts := strings.Split(value, " a ")
		if len(parts) > 2 {
			return "", nil, nil, false
		}
		start, err := time.Parse("02-01-2006", strings.TrimSpace(parts[0]))
		if err != nil {
			return "", nil, nil, false
		}
		end := start
		if len(parts) == 2 {
			end, err = time.Parse("02-01-2006", strings.TrimSpace(parts[1]))
		}
		if err != nil || end.Before(start) {
			return "", nil, nil, false
		}
		from, to := start.Format("2006-01-02"), end.Format("2006-01-02")
		return "evento", &from, &to, true
	}
	return "", nil, nil, false
}

func parseCLMListing(data []byte, base *url.URL, province string) ([]Item, bool, error) {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, false, err
	}
	cards := descendants(doc, func(n *html.Node) bool { return n.Data == "a" && hasClass(n, "article__link") })
	if len(cards) == 0 {
		return nil, false, errors.New("CLM agenda has no recognizable cards")
	}
	items := []Item{}
	seen := map[string]bool{}
	for _, card := range cards {
		link := CanonicalURL(base, attr(card, "href"))
		u, err := url.Parse(link)
		if err != nil || u.Scheme != "https" || u.Host != clmHost || u.Path == "/" || u.RawQuery != "" || seen[link] {
			continue
		}
		kind, from, to, ok := clmDateBlock(firstClass(card, "field--name-field-fecha-actividad"))
		title := plainText(nodeText(firstClass(card, "activity__title")), 400)
		municipality := plainText(nodeText(firstClass(card, "field--name-field-localidad-actividad")), 160)
		venue := plainText(nodeText(firstClass(card, "field--name-field-lugar-actividad")), 240)
		if !ok || title == "" || municipality == "" {
			continue
		}
		seen[link] = true
		items = append(items, Item{Kind: kind, URL: link, Title: title, Municipality: municipality, Venue: venue,
			Province: province, StartDate: from, EndDate: to, Category: clmCategory(title, "", kind)})
	}
	if len(items) == 0 {
		return nil, false, errors.New("CLM agenda cards lack usable facts")
	}
	next := len(descendants(doc, func(n *html.Node) bool { return n.Data == "a" && attr(n, "rel") == "next" })) > 0
	return items, next, nil
}

func enrichCLMItem(data []byte, item *Item) error {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return err
	}
	main := descendants(doc, func(n *html.Node) bool { return n.Data == "main" })
	if len(main) != 1 {
		return errors.New("CLM detail lacks main content")
	}
	root := main[0]
	titles := descendants(root, func(n *html.Node) bool { return n.Data == "h1" })
	if len(titles) != 1 || nodeText(titles[0]) == "" {
		return errors.New("CLM detail lacks title")
	}
	item.Title = plainText(nodeText(titles[0]), 400)
	topic := nodeText(firstClass(root, "field--name-field-tipo-actividad"))
	item.Category = clmCategory(item.Title, topic, item.Kind)
	// Preserve factual opening hours including seasonal/closure notes; never infer slots.
	item.Schedule = plainText(nodeText(firstClass(root, "field--name-field-horario2-actividad")), 1600)
	if price := firstClass(root, "field--name-field-precio2-actividad"); price != nil {
		item.Price = plainText(nodeText(firstClass(price, "field__item")), 240)
	}
	item.DetailsKnown = true
	return nil
}

// The province comes from the official province page, not from guessed municipality names.
func fetchCLMAgenda(ctx context.Context, client *http.Client, source Source) (feedResult, error) {
	base, err := url.Parse(source.FeedURL)
	if err != nil || base.Scheme != "https" || base.Host != clmHost || base.User != nil || base.RawQuery != "" || clmProvinces[base.Path] == "" {
		return feedResult{}, errors.New("invalid CLM agenda URL")
	}
	ctx, cancel := context.WithTimeout(ctx, 55*time.Second)
	defer cancel()
	var result feedResult
	seen := map[string]bool{}
	for page := 0; page < 3; page++ {
		u := *base
		if page > 0 {
			query := u.Query()
			query.Set("page", strconv.Itoa(page))
			u.RawQuery = query.Encode()
		}
		body, err := municipalFetch(ctx, client, u.String())
		if err != nil {
			return feedResult{}, err
		}
		items, more, err := parseCLMListing(body, base, clmProvinces[base.Path])
		if err != nil {
			return feedResult{}, err
		}
		for _, item := range items {
			if !seen[item.URL] {
				seen[item.URL] = true
				result.items = append(result.items, item)
			}
		}
		if !more {
			break
		}
	}
	// Prioritize flexible activity details, where hours matter most, then dated events.
	// Limit requests per run; any missing facts remain unknown.
	checked := 0
	for _, kind := range []string{"actividad", "evento"} {
		for i := range result.items {
			item := &result.items[i]
			if item.Kind != kind || checked >= 12 {
				continue
			}
			select {
			case <-ctx.Done():
				return result, nil
			case <-time.After(500 * time.Millisecond):
			}
			checked++
			body, err := municipalFetch(ctx, client, item.URL)
			if err != nil {
				// Stop detail requests after a failure rather than retrying or bypassing.
				return result, nil
			}
			_ = enrichCLMItem(body, item)
		}
	}
	return result, nil
}
