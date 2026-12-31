package radar

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"
)

const cadizAgendaURL = "https://institucional.cadiz.es/programacion_cultural"
const madridAgendaURL = "https://datos.madrid.es/dataset/206974-0-agenda-eventos-culturales-100/resource/206974-4-agenda-eventos-culturales-100-csv/download/206974-4-agenda-eventos-culturales-100-csv.csv"

func municipalFetch(ctx context.Context, client *http.Client, target string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "PlanToGo-Radar/0.4 (+https://github.com/WolcenOn/PlanToGo)")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("municipal source returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2*maxFeedBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 2*maxFeedBytes {
		return nil, errors.New("municipal source exceeds size limit")
	}
	return data, nil
}

func municipalCategory(title, topic string) string {
	label := strings.ToLower(title + " " + topic)
	if strings.Contains(label, "con niños") || strings.Contains(label, "infantil") || strings.Contains(label, "títeres") {
		return "familiar"
	}
	category := agendaCategory("", strings.ReplaceAll(label, "-", " "))
	if category != "espectaculo" {
		return category
	}
	switch {
	case strings.Contains(label, "exposiciones"):
		return "exposicion"
	case strings.Contains(label, "mercado") && (strings.Contains(label, "navidad") || strings.Contains(label, "navideñ")):
		return "mercado"
	case strings.Contains(label, "música") || strings.Contains(label, "musica") || strings.Contains(label, "jazz"):
		return "concierto"
	case strings.Contains(label, "navidad") || strings.Contains(label, "navideñ"):
		return "fiesta"
	case strings.Contains(label, "espectáculo") || strings.Contains(label, "espectaculo") || strings.Contains(label, "artes escénicas"):
		return "espectaculo"
	default:
		return ""
	}
}

var spanishDateRE = regexp.MustCompile(`\b\d{2}/\d{2}/\d{4}\b`)

func municipalDate(value string) string {
	value = strings.TrimSpace(value)
	if len(value) >= 10 {
		for _, layout := range []string{"2006-01-02", "02/01/2006"} {
			if parsed, err := time.Parse(layout, value[:10]); err == nil {
				return parsed.Format("2006-01-02")
			}
		}
	}
	return ""
}

type cadizListing struct {
	URL, Schedule string
}

func parseCadizListings(data []byte, base *url.URL) ([]cadizListing, bool, error) {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, false, err
	}
	var items []cadizListing
	seen := map[string]bool{}
	for _, node := range descendants(doc, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "td" }) {
		title := firstClass(node, "views-field-title")
		if title == nil {
			continue
		}
		links := descendants(title, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "a" })
		if len(links) == 0 {
			continue
		}
		link := CanonicalURL(base, attr(links[0], "href"))
		u, err := url.Parse(link)
		if err != nil || u.Host != base.Host || u.Scheme != "https" || !strings.HasPrefix(u.Path, "/evento/") || seen[link] {
			continue
		}
		seen[link] = true
		schedule := strings.TrimSpace(strings.TrimPrefix(nodeText(firstClass(node, "views-field-field-horario")), "Horario:"))
		items = append(items, cadizListing{URL: link, Schedule: schedule})
	}
	next := false
	for _, a := range descendants(doc, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "a" }) {
		if attr(a, "title") == "Ir a la página siguiente" {
			next = true
			break
		}
	}
	if len(items) == 0 && !strings.Contains(nodeText(doc), "No hay resultados") {
		return nil, false, errors.New("Cádiz agenda listing not recognized")
	}
	return items, next, nil
}

func parseCadizDetail(data []byte, base *url.URL, listing cadizListing) (Item, bool, error) {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return Item{}, false, err
	}
	articles := descendants(doc, func(n *html.Node) bool { return hasClass(n, "node-evento") })
	if len(articles) == 0 {
		return Item{}, false, errors.New("Cádiz event detail not recognized")
	}
	article := articles[0]
	field := func(class string) string {
		n := firstClass(article, class)
		if n == nil {
			return ""
		}
		return nodeText(firstClass(n, "field-item"))
	}
	title := ""
	for _, n := range descendants(article, func(n *html.Node) bool { return attr(n, "property") == "dc:title" }) {
		title = plainText(attr(n, "content"), 400)
		if title != "" {
			break
		}
	}
	venue := plainText(field("field-name-field-direccion"), 240)
	dates := spanishDateRE.FindAllString(field("field-name-field-fecha-de-evento"), 3)
	if title == "" || venue == "" || len(dates) < 1 || len(dates) > 2 {
		return Item{}, false, nil
	}
	start, end := municipalDate(dates[0]), municipalDate(dates[len(dates)-1])
	if start == "" || end == "" || end < start {
		return Item{}, false, nil
	}
	category := municipalCategory(title, field("field-name-field-categor-a"))
	if category == "" || strings.HasPrefix(strings.ToLower(title), "programación ") {
		return Item{}, false, nil
	}
	schedule := plainText(field("field-name-field-horario"), 240)
	if schedule == "" {
		schedule = plainText(listing.Schedule, 240)
	}
	item := Item{
		URL: listing.URL, Title: title, Venue: venue, Province: "Cádiz", Municipality: "Cádiz", Category: category,
		StartDate: &start, EndDate: &end, Schedule: schedule,
		Price: plainText(field("field-name-field-precio"), 240), DetailsKnown: true,
	}
	if poster := firstClass(article, "field-name-field-imagen"); poster != nil {
		for _, img := range descendants(poster, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "img" }) {
			raw := CanonicalURL(base, attr(img, "src"))
			u, err := url.Parse(raw)
			if err == nil && u.Scheme == "https" && u.Host == base.Host && strings.HasPrefix(u.Path, "/sites/default/files/") {
				item.Poster = raw
				break
			}
		}
	}
	// Only explicit links to ticket sales; generic taquilla text is not an event price.
	for _, a := range descendants(article, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "a" }) {
		label := strings.ToLower(nodeText(a))
		raw := CanonicalURL(base, attr(a, "href"))
		u, err := url.Parse(raw)
		if err == nil && u.Scheme == "https" && (strings.Contains(label, "comprar entradas") || strings.Contains(label, "venta de entradas") || (u.Hostname() == "www.bacantix.com" && strings.HasPrefix(u.Path, "/aytocadiz"))) {
			item.Ticket = raw
			break
		}
	}
	return item, true, nil
}

func fetchCadiz(ctx context.Context, client *http.Client, source Source) (feedResult, error) {
	if source.FeedURL != cadizAgendaURL {
		return feedResult{}, errors.New("invalid Cádiz agenda URL")
	}
	ctx, cancel := context.WithTimeout(ctx, 110*time.Second)
	defer cancel()
	base, _ := url.Parse(cadizAgendaURL)
	var result feedResult
	seen := map[string]bool{}
	var requestsFailed bool
	for page := 0; page < 4; page++ {
		u := *base
		if page > 0 {
			u.RawQuery = fmt.Sprintf("page=%d", page)
		}
		data, err := municipalFetch(ctx, client, u.String())
		if err != nil {
			return result, err
		}
		list, more, err := parseCadizListings(data, base)
		if err != nil {
			return result, err
		}
		for _, listing := range list {
			if seen[listing.URL] {
				continue
			}
			seen[listing.URL] = true
			select {
			case <-ctx.Done():
				return result, ctx.Err()
			case <-time.After(800 * time.Millisecond):
			}
			data, err := municipalFetch(ctx, client, listing.URL)
			if err != nil {
				requestsFailed = true
				continue
			}
			item, ok, err := parseCadizDetail(data, base, listing)
			if err != nil {
				requestsFailed = true
			}
			if ok {
				result.items = append(result.items, item)
			}
		}
		if !more {
			break
		}
	}
	if requestsFailed && len(result.items) == 0 {
		return result, errors.New("Cádiz event details unavailable")
	}
	return result, nil
}

func parseMadridCSV(data []byte) ([]Item, error) {
	// The official CSV dictionary uses upper-case Spanish field names.
	if !utf8.Valid(data) {
		var decoded strings.Builder
		for _, b := range data {
			decoded.WriteRune(rune(b))
		}
		data = []byte(decoded.String())
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	reader := csv.NewReader(bytes.NewReader(data))
	if first := bytes.SplitN(data, []byte{'\n'}, 2)[0]; bytes.Count(first, []byte{';'}) > bytes.Count(first, []byte{','}) {
		reader.Comma = ';'
	}
	reader.FieldsPerRecord = -1
	header, err := reader.Read()
	if err != nil {
		return nil, err
	}
	columns := make(map[string]int)
	for i, col := range header {
		columns[strings.ToUpper(strings.TrimSpace(col))] = i
	}
	for _, name := range []string{"TITULO", "FECHA", "FECHA-FIN", "NOMBRE-INSTALACION", "CONTENT-URL", "TIPO"} {
		if _, ok := columns[name]; !ok {
			return nil, fmt.Errorf("Madrid CSV missing column %s", name)
		}
	}
	base, _ := url.Parse("https://www.madrid.es/")
	var items []Item
	seen := map[string]bool{}
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		get := func(name string) string {
			if i, ok := columns[name]; ok && i < len(row) {
				return strings.TrimSpace(row[i])
			}
			return ""
		}
		title := plainText(get("TITULO"), 400)
		venue := plainText(get("NOMBRE-INSTALACION"), 240)
		start, end := municipalDate(get("FECHA")), municipalDate(get("FECHA-FIN"))
		if end == "" && get("FECHA-FIN") == "" {
			end = start
		}
		category := municipalCategory(title, get("TIPO"))
		link := CanonicalURL(base, get("CONTENT-URL"))
		u, err := url.Parse(link)
		if err != nil || u.Hostname() == "" || !(u.Hostname() == "madrid.es" || strings.HasSuffix(u.Hostname(), ".madrid.es")) || seen[link] || title == "" || venue == "" || start == "" || end < start || category == "" {
			continue
		}
		// A repeated series with exclusions is not a continuous daily event.
		// Do not invent dates between the advertised range endpoints.
		if end != start && (get("DIAS-EXCLUIDOS") != "" || get("DIAS-SEMANA") != "") {
			continue
		}
		price := plainText(get("PRECIO"), 240)
		if price == "" {
			switch strings.ToLower(get("GRATUITO")) {
			case "1", "sí", "si", "true":
				price = "Entrada gratuita"
			}
		}
		seen[link] = true
		items = append(items, Item{
			URL: link, Title: title, Venue: venue, Province: "Madrid", Municipality: "Madrid", Category: category,
			StartDate: &start, EndDate: &end, Schedule: plainText(get("HORA"), 240),
			Price: price, DetailsKnown: true,
		})
	}
	return items, nil
}

func fetchMadrid(ctx context.Context, client *http.Client, source Source) (feedResult, error) {
	if source.FeedURL != madridAgendaURL {
		return feedResult{}, errors.New("invalid Madrid agenda URL")
	}
	data, err := municipalFetch(ctx, client, source.FeedURL)
	if err != nil {
		return feedResult{}, err
	}
	items, err := parseMadridCSV(data)
	return feedResult{items: items}, err
}
