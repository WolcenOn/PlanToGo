package radar

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const agendaPageLimit = 5
const agendaPath = "/aaiicc/agendaculturaldeandalucia/"

func hasClass(n *html.Node, class string) bool {
	for _, a := range n.Attr {
		if a.Key == "class" {
			for _, value := range strings.Fields(a.Val) {
				if value == class {
					return true
				}
			}
		}
	}
	return false
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func descendants(n *html.Node, match func(*html.Node) bool) []*html.Node {
	var nodes []*html.Node
	var visit func(*html.Node)
	visit = func(current *html.Node) {
		if match(current) {
			nodes = append(nodes, current)
		}
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(n)
	return nodes
}

func nodeText(n *html.Node) string {
	if n == nil {
		return ""
	}
	var parts []string
	for _, child := range descendants(n, func(c *html.Node) bool { return c.Type == html.TextNode }) {
		parts = append(parts, child.Data)
	}
	return strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
}

func firstClass(n *html.Node, class string) *html.Node {
	nodes := descendants(n, func(c *html.Node) bool { return hasClass(c, class) })
	if len(nodes) > 0 {
		return nodes[0]
	}
	return nil
}

var spanishMonths = map[string]int{
	"enero": 1, "febrero": 2, "marzo": 3, "abril": 4, "mayo": 5, "junio": 6,
	"julio": 7, "agosto": 8, "septiembre": 9, "octubre": 10, "noviembre": 11, "diciembre": 12,
}

func readAgendaDate(day *html.Node) string {
	if day.Parent == nil {
		return ""
	}
	d, err := strconv.Atoi(nodeText(day))
	y, yearErr := strconv.Atoi(nodeText(firstClass(day.Parent, "text-xs")))
	m := spanishMonths[strings.ToLower(nodeText(firstClass(day.Parent, "text-sm")))]
	if err != nil || yearErr != nil || m == 0 || y < 2000 || y > 2100 || d < 1 || d > 31 {
		return ""
	}
	date := fmt.Sprintf("%04d-%02d-%02d", y, m, d)
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return ""
	}
	return date
}

// The source topic provides a fallback for specific leisure categories. Subcategories
// are inferred conservatively from the event title and public poster label,
// never from the venue (a concert can take place in a theatre).
func agendaCategory(topic, label string) string {
	label = " " + strings.ToLower(label) + " "
	for _, rule := range []struct {
		category string
		terms    []string
	}{
		{"festival", []string{"festival", "fest ", " fest", "fest!"}},
		{"gastronomia", []string{"gastronóm", "gastronom", "ruta de tapas", "degustación", "cata de", "feria del queso", "feria del vino"}},
		{"mercado", []string{"mercadillo", "mercado navideño", "mercado artesanal", "mercado medieval"}},
		{"monologo", []string{"monólogo", "monologo", "stand-up", "stand up", "comedia", "humor"}},
	} {
		for _, term := range rule.terms {
			if strings.Contains(label, term) {
				return rule.category
			}
		}
	}
	if strings.HasPrefix(label, " feria ") || strings.HasPrefix(label, " ferias ") {
		return "feria"
	}
	if topic == "cine" || topic == "flamenco" || topic == "exposicion" {
		return topic
	}
	for _, rule := range []struct {
		category string
		terms    []string
	}{
		{"concierto", []string{"concierto", "recital", "sinfónic", "sinfonic", "orquesta", "música en directo", "tributo", "conciertos"}},
		{"flamenco", []string{"flamenco", "cante jondo"}},
		{"teatro", []string{"teatro", "obra teatral", "musical", "ballet", "danza", "ópera", "zarzuela", "función teatral"}},
		{"cine", []string{"cine", "proyección", "filmoteca"}},
		{"feria", []string{" feria ", " ferias "}},
		{"fiesta", []string{"cabalgata", "romería", "romeria", "carnaval", "fiesta popular", "fiestas patronales", "fiesta local", "verbena", "semana santa", "procesión", "procesion", "zambomba", "cruces de mayo", "san juan"}},
		{"exposicion", []string{"exposición", "exposicion", "exposiciones", "exhibición", "exhibicion", "muestra artística"}},
		{"familiar", []string{"infantil", "familiar", "cuentacuentos", "títeres", "titeres"}},
	} {
		for _, term := range rule.terms {
			if strings.Contains(label, term) {
				return rule.category
			}
		}
	}
	if topic == "fiesta" || topic == "familiar" || topic == "concierto" || topic == "festival" {
		return topic
	}
	return "espectaculo"
}

func musicTopic(topic string) bool {
	return topic == "concierto" || topic == "festival"
}

// Only use a province explicitly present at the end of the venue label.
func agendaProvince(venue string) string {
	for _, province := range []string{"Almería", "Cádiz", "Córdoba", "Granada", "Huelva", "Jaén", "Málaga", "Sevilla"} {
		v := strings.TrimSpace(venue)
		if strings.EqualFold(v, province) || strings.HasSuffix(strings.ToLower(v), " - "+strings.ToLower(province)) || strings.HasSuffix(strings.ToLower(v), " ("+strings.ToLower(province)+")") {
			return province
		}
	}
	return ""
}

// Reads listing facts only; does not copy editorial descriptions or images.
// Skip any card without a valid explicit date, an event link and a venue.
func parseAgenda(r io.Reader, base *url.URL, topic string) ([]Item, bool, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxFeedBytes+1))
	if err != nil {
		return nil, false, err
	}
	if len(data) > maxFeedBytes {
		return nil, false, errors.New("agenda exceeds size limit")
	}
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, false, err
	}
	items := make([]Item, 0)
	seen := make(map[string]bool)
	for _, headline := range descendants(doc, func(n *html.Node) bool { return hasClass(n, "headline") }) {
		links := descendants(headline, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "a" })
		if len(links) != 1 {
			continue
		}
		link := CanonicalURL(base, attr(links[0], "href"))
		eventURL, err := url.Parse(link)
		if err != nil || eventURL.Scheme != "https" || eventURL.Host != base.Host || !strings.HasPrefix(eventURL.Path, agendaPath+"evento/") {
			continue
		}
		if seen[link] {
			continue
		}
		card := headline.Parent
		for card != nil && !(hasClass(card, "border-2") && hasClass(card, "overflow-hidden")) {
			card = card.Parent
		}
		if card == nil {
			continue
		}
		dateBlock := firstClass(card, "border-y-2")
		if dateBlock == nil {
			continue
		}
		days := descendants(dateBlock, func(n *html.Node) bool { return hasClass(n, "text-4xl") })
		if len(days) < 1 || len(days) > 2 {
			continue
		}
		start := readAgendaDate(days[0])
		end := start
		if len(days) == 2 {
			end = readAgendaDate(days[1])
		}
		if start == "" || end == "" || end < start {
			continue
		}
		title := plainText(nodeText(links[0]), 400)
		var venue, schedule string
		for _, detail := range descendants(card, func(n *html.Node) bool { return hasClass(n, "text_base") }) {
			if hasClass(detail, "text-accent") {
				venue = plainText(nodeText(detail), 240)
			} else if schedule == "" {
				schedule = plainText(nodeText(detail), 240)
			}
		}
		if title == "" || venue == "" {
			continue
		}
		label := title
		for _, image := range descendants(card, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "img" }) {
			label += " " + attr(image, "alt")
		}
		if musicTopic(topic) && strings.HasPrefix(strings.ToLower(title), "programación de actividades") {
			continue
		}
		province := ""
		if musicTopic(topic) || topic == "cine" {
			province = agendaProvince(venue)
		}
		category := agendaCategory(topic, label)
		var showtime *time.Time
		if category == "cine" && (strings.Contains(strings.ToLower(venue), "filmoteca") ||
			strings.Contains(strings.ToLower(label), "proyección") || strings.Contains(strings.ToLower(label), "proyeccion") ||
			strings.Contains(strings.ToLower(label), "cineclub")) {
			showtime = agendaScreeningTime(start, end, schedule)
		}
		seen[link] = true
		items = append(items, Item{
			URL: link, Title: title, StartDate: &start, EndDate: &end,
			Category: category, Venue: venue, Schedule: schedule, Province: province, Showtime: showtime,
		})
	}
	if len(items) == 0 && !strings.Contains(" "+nodeText(doc)+" ", " 0 Actividades ") && !strings.Contains(nodeText(doc), "No hay resultados.") {
		return nil, false, errors.New("agenda returned no recognizable dated event cards")
	}
	next := false
	for _, link := range descendants(doc, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "a" }) {
		if strings.EqualFold(nodeText(link), "Cargar más") {
			next = true
			break
		}
	}
	return items, next, nil
}

func fetchAgenda(ctx context.Context, client *http.Client, source Source) (feedResult, error) {
	base, err := url.Parse(source.FeedURL)
	if err != nil || base.Scheme != "https" || base.User != nil || base.Hostname() != "www.juntadeandalucia.es" || (base.Path != agendaPath+"actividades" && !(source.EventTopic == "concierto" && base.Path == agendaPath+"actividades/conciertos") && !(source.EventTopic == "festival" && base.Path == agendaPath+"actividades/festivales-de-musica") && !(source.ID == "agenda-filmoteca" && source.EventTopic == "cine" && base.Path == agendaPath+"actividades/filmoteca-de-andalucia" && base.RawQuery == "")) {
		return feedResult{}, errors.New("invalid official agenda URL")
	}
	timeout := 20 * time.Second
	if musicTopic(source.EventTopic) || source.ID == "agenda-filmoteca" {
		timeout = 45 * time.Second
	} else if source.EventTopic == "fiesta" || source.EventTopic == "exposicion" {
		timeout = 35 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var result feedResult
	seen := make(map[string]bool)
	complete := true
	pageLimit := agendaPageLimit
	if source.ID == "agenda-filmoteca" {
		pageLimit = 8
	} else if musicTopic(source.EventTopic) {
		pageLimit = 12
	} else if source.EventTopic != "espectaculos" && source.EventTopic != "fiesta" && source.EventTopic != "exposicion" {
		pageLimit = 3
	}
	for page := 0; page < pageLimit; page++ {
		if page > 0 && (source.ID == "agenda-filmoteca" || musicTopic(source.EventTopic) || source.EventTopic == "fiesta" || source.EventTopic == "exposicion") {
			select {
			case <-ctx.Done():
				return feedResult{}, ctx.Err()
			case <-time.After(500 * time.Millisecond):
			}
		}
		u := *base
		query := u.Query()
		query.Set("page", strconv.Itoa(page))
		u.RawQuery = query.Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return feedResult{}, err
		}
		req.Header.Set("User-Agent", "PlanToGo-Radar/0.2 (+https://github.com/WolcenOn/PlanToGo)")
		req.Header.Set("Accept", "text/html")
		resp, err := client.Do(req)
		if err != nil {
			return feedResult{}, err
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return feedResult{}, fmt.Errorf("agenda returned HTTP %d", resp.StatusCode)
		}
		items, hasNext, parseErr := parseAgenda(resp.Body, base, source.EventTopic)
		resp.Body.Close()
		if parseErr != nil {
			return feedResult{}, parseErr
		}
		for _, item := range items {
			if source.ID == "agenda-filmoteca" && item.Province == "" {
				complete = false
				continue
			}
			if !seen[item.URL] {
				seen[item.URL] = true
				result.items = append(result.items, item)
			}
		}
		if !hasNext {
			if source.ID == "agenda-filmoteca" && len(result.items) > 0 && complete {
				result.completeSnapshot = true
			}
			break
		}
	}
	return result, nil
}
