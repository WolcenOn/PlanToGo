package radar

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const cinemaDirectoryURL = "https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/espacios/cines"

type cinemaListing struct {
	URL   string
	Title string
}

func cinemaMain(doc *html.Node) *html.Node {
	nodes := descendants(doc, func(n *html.Node) bool { return attr(n, "id") == "main-content" })
	if len(nodes) == 1 {
		return nodes[0]
	}
	return nil
}

func cinemaDirectoryPage(data []byte, base *url.URL) ([]cinemaListing, bool, error) {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, false, err
	}
	main := cinemaMain(doc)
	if main == nil {
		return nil, false, errors.New("cinema directory has no main content")
	}
	var records []cinemaListing
	next := false
	seen := map[string]bool{}
	for _, link := range descendants(main, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "a" }) {
		if strings.EqualFold(nodeText(link), "Cargar más") {
			next = true
		}
		headline := firstClass(link, "headline")
		if headline == nil {
			continue
		}
		target := CanonicalURL(base, attr(link, "href"))
		u, err := url.Parse(target)
		prefix := agendaPath + "espacios/"
		if err != nil || u.Scheme != "https" || u.Hostname() != base.Hostname() || !strings.HasPrefix(u.Path, prefix) || strings.Contains(strings.TrimPrefix(u.Path, prefix), "/") || u.Path == prefix+"cines" {
			continue
		}
		title := plainText(nodeText(headline), 400)
		if title == "" || seen[target] {
			continue
		}
		seen[target] = true
		records = append(records, cinemaListing{URL: target, Title: title})
	}
	if len(records) == 0 && !strings.Contains(nodeText(main), "No hay resultados.") {
		return nil, false, errors.New("cinema directory returned no recognizable venues")
	}
	return records, next, nil
}

var cinemaProvincePaths = map[string]string{
	"almeria": "Almería", "cadiz": "Cádiz", "cordoba": "Córdoba", "granada": "Granada",
	"huelva": "Huelva", "jaen": "Jaén", "malaga": "Málaga", "sevilla": "Sevilla",
}

func cinemaDetail(data []byte, listing cinemaListing) (Item, bool, error) {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return Item{}, false, err
	}
	main := cinemaMain(doc)
	if main == nil {
		return Item{}, false, errors.New("cinema detail has no main content")
	}
	base, _ := url.Parse(listing.URL)
	var province, town, address, website, programme string
	isCinema := false
	for _, link := range descendants(main, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "a" }) {
		raw := attr(link, "href")
		u, err := url.Parse(raw)
		if err != nil {
			continue
		}
		u = base.ResolveReference(u)
		if u.Hostname() == base.Hostname() && strings.HasPrefix(u.Path, agendaPath) {
			if p := cinemaProvincePaths[strings.TrimPrefix(u.Path, agendaPath)]; p != "" && strings.EqualFold(nodeText(link), p) {
				province = p
			}
			if u.Path == agendaPath+"espacios/cines" && strings.EqualFold(nodeText(link), "Cines") {
				isCinema = true
			}
		}
		if raw == "#" && address == "" {
			if detail := firstClass(link, "text_base"); detail != nil && hasClass(detail, "text-accent") {
				address = plainText(nodeText(detail), 300)
			}
		}
		if u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Hostname() == base.Hostname() || strings.HasSuffix(u.Hostname(), "facebook.com") {
			continue
		}
		switch strings.ToLower(nodeText(link)) {
		case "consultar cartelera":
			programme = u.String()
		case "visitar la pagina web", "visitar la página web":
			website = u.String()
		}
	}
	if !isCinema || province == "" {
		return Item{}, false, nil
	}
	// The official address link ends in ", municipio, provincia". Do not
	// guess municipality from the venue's title or from the postal code.
	parts := strings.Split(address, ",")
	if len(parts) >= 3 && strings.EqualFold(strings.TrimSpace(parts[len(parts)-1]), province) {
		town = plainText(parts[len(parts)-2], 120)
		address = strings.TrimSpace(strings.Join(parts[:len(parts)-2], ","))
	}
	if address == "" {
		address = listing.Title
	}
	if programme != "" {
		website = programme
	}
	// Verified direct operator links supplement incomplete directory entries.
	// Match the exact official listing, not a fuzzy name or a guessed URL.
	switch base.Path {
	case agendaPath + "espacios/cine-al-andalus-punta-umbria":
		if website == "" {
			website = "https://cineapolis.es/Cine/8/puntaumbria"
		}
	case agendaPath + "espacios/cinevip-lepe-0":
		if website == "" || website == "https://cinevip.es/" {
			website = "https://cinevip.es/cartelera"
		}
	}
	return Item{
		Kind: "actividad", URL: listing.URL, Title: listing.Title, Province: province,
		Municipality: town, Venue: address, Category: "cine", Website: website, DetailsKnown: true,
	}, true, nil
}

func fetchCinemaDirectory(ctx context.Context, client *http.Client, source Source) (feedResult, error) {
	if source.FeedURL != cinemaDirectoryURL {
		return feedResult{}, errors.New("invalid cinema directory URL")
	}
	ctx, cancel := context.WithTimeout(ctx, 150*time.Second)
	defer cancel()
	base, _ := url.Parse(cinemaDirectoryURL)
	var listings []cinemaListing
	seen := map[string]bool{}
	for page := 0; page < 8; page++ {
		u := *base
		u.RawQuery = url.Values{"page": {strconv.Itoa(page)}}.Encode()
		data, err := municipalFetch(ctx, client, u.String())
		if err != nil {
			return feedResult{}, err
		}
		rows, next, err := cinemaDirectoryPage(data, base)
		if err != nil {
			return feedResult{}, err
		}
		for _, row := range rows {
			if !seen[row.URL] {
				seen[row.URL] = true
				listings = append(listings, row)
			}
		}
		if !next {
			break
		}
		if page == 7 {
			return feedResult{}, errors.New("cinema directory page limit exceeded")
		}
	}
	if len(listings) > 80 {
		return feedResult{}, errors.New("cinema directory venue limit exceeded")
	}
	result := feedResult{completeSnapshot: true}
	for _, listing := range listings {
		select {
		case <-ctx.Done():
			return feedResult{}, ctx.Err()
		case <-time.After(750 * time.Millisecond):
		}
		data, err := municipalFetch(ctx, client, listing.URL)
		if err != nil {
			return feedResult{}, fmt.Errorf("cinema detail: %w", err)
		}
		item, ok, err := cinemaDetail(data, listing)
		if err != nil {
			return feedResult{}, err
		}
		if ok {
			result.items = append(result.items, item)
		}
	}
	if len(listings) > 0 && len(result.items) == 0 {
		return feedResult{}, errors.New("cinema detail format not recognized; previous snapshot retained")
	}
	return result, nil
}

// A small, manually verified catalogue of direct public links. We do not
// fetch or reproduce the cinema operator's website or claim session data.
func cinemaOfficialLinks() feedResult {
	items := []Item{
		{Title: "Cineápolis Utrera", Province: "Sevilla", Municipality: "Utrera", Venue: "Cineápolis Utrera", URL: "https://www.cineapolis.es/Cine/19/utrera"},
		{Title: "Cineápolis Dos Hermanas", Province: "Sevilla", Municipality: "Dos Hermanas", Venue: "Cineápolis Dos Hermanas", URL: "https://www.cineapolis.es/Cine/49/doshermanas"},
		{Title: "Cineápolis WAY", Province: "Sevilla", Municipality: "Dos Hermanas", Venue: "Cineápolis WAY", URL: "https://www.cineapolis.es/Cine/1/cineapolisway"},
		{Title: "Cines Jerez", Province: "Cádiz", Municipality: "Jerez de la Frontera", Venue: "Centro Comercial Carrefour Sur", URL: "https://www.compraentradas.com/Cine/210/cines-jerez"},
		{Title: "Al-Andalus Sanlúcar", Province: "Cádiz", Municipality: "Sanlúcar de Barrameda", Venue: "Nao Victoria, s/n", URL: "https://www.compraentradas.com/Cine/16/al-andalus-sanlucar"},
		{Title: "Multicines Las Salinas", Province: "Cádiz", Municipality: "Chiclana de la Frontera", Venue: "Polígono El Torno", URL: "https://www.compraentradas.com/Cine/42/multicines-las-salinas"},
		{Title: "Cines Las Vías", Province: "Ciudad Real", Municipality: "Ciudad Real", Venue: "Calle Eras del Cerrillo, 1", URL: "https://www.compraentradas.com/Cine/132/cines-las-vias"},
		{Title: "Guadalquivir Cinemas 10", Province: "Córdoba", Municipality: "Córdoba", Venue: "Polígono Guadalquivir", URL: "https://www.compraentradas.com/Cine/40/guadalquivir-cinemas-10"},
		{Title: "Multicines Rosaleda", Province: "Málaga", Municipality: "Málaga", Venue: "Centro Comercial Rosaleda", URL: "https://www.compraentradas.com/Cine/56/multicines-rosaleda"},
		{Title: "Metromar Cinemas", Province: "Sevilla", Municipality: "Mairena del Aljarafe", Venue: "Centro Comercial Metromar", URL: "https://www.compraentradas.com/Cine/10/metromar-cinemas"},
		{Title: "Multicines Los Arcos", Province: "Sevilla", Municipality: "Sevilla", Venue: "Centro Comercial Los Arcos", URL: "https://www.compraentradas.com/Cine/39/multicines-los-arcos"},
		{Title: "Artesiete Holea", Province: "Huelva", Municipality: "Huelva", Venue: "Centro Comercial Holea", URL: "https://ssm.artesiete.es/Cine/2/Artesiete-Holea"},
		{Title: "Cines La Dehesa Islantilla", Province: "Huelva", Municipality: "Islantilla", Venue: "Centro Comercial Islantilla · Carretera Isla Cristina - La Antilla", URL: "https://www.cinesladehesa.com/islantilla/"},
		{Title: "Cortegana Cinema", Province: "Huelva", Municipality: "Cortegana", Venue: "Cortegana Cinema", URL: "https://proyecfilmcines.com/cortegana-cinema/"},
		{Title: "Cinemes Amposta 11 Sales", Province: "Tarragona", Municipality: "Amposta", Venue: "Polígono Les Tosses", URL: "https://www.compraentradas.com/Cine/55/cinemes-amposta-11-sales"},
	}
	for i := range items {
		items[i].Kind = "actividad"
		items[i].Category = "cine"
		items[i].Website = items[i].URL
		items[i].DetailsKnown = true
		items[i].Summary = "Enlace directo al cine. Comprueba películas, horarios y precios en su web oficial."
	}
	verified := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	return feedResult{items: items, completeSnapshot: true, sourceUpdatedAt: &verified}
}
