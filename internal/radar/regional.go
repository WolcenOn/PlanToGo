package radar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const catalunyaURL = "https://analisi.transparenciacatalunya.cat/resource/rhpv-yr4f.json"
const catalunyaMetadataURL = "https://analisi.transparenciacatalunya.cat/api/views/rhpv-yr4f.json"
const kulturklikURL = "https://opendata.euskadi.eus/contenidos/ds_eventos/agenda_cultura_euskadi/es_kultura/adjuntos/kulturklik.json"

func regionalToday() string {
	zone, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		return time.Now().UTC().Format("2006-01-02")
	}
	return time.Now().In(zone).Format("2006-01-02")
}

func regionalDate(raw, layout string) string {
	d, err := time.Parse(layout, raw)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 {
		return ""
	}
	return d.Format("2006-01-02")
}

func catalogueDate(raw string) string {
	if len(raw) >= 10 && (len(raw) == 10 || raw[10] == 'T') {
		return regionalDate(raw[:10], "2006-01-02")
	}
	return ""
}

func withdrawnTitle(title string) bool {
	title = strings.ToLower(title)
	for _, term := range []string{"cancelado", "cancelada", "cancel·lat", "cancel·lada", "anulado", "anulada", "anul·lat", "anul·lada", "suspendido", "suspendida", "suspès", "pospuesto", "aplazado", "ajornat", "ajornada"} {
		if strings.Contains(title, term) {
			return true
		}
	}
	for _, prefix := range []string{"convocatoria ", "convocatòria ", "inscripciones ", "inscripcions ", "abono ", "abonament "} {
		if strings.HasPrefix(strings.TrimSpace(title), prefix) {
			return true
		}
	}
	return false
}

func regionalCategory(title, topic string) string {
	label := strings.ToLower(title)
	topic = strings.ToLower(topic)
	switch {
	case strings.Contains(label, "monòleg") || strings.Contains(label, "monólogo") || strings.Contains(label, "stand-up"):
		return "monologo"
	case strings.Contains(label, "flamenc"):
		return "flamenco"
	case strings.Contains(topic, "festival") || strings.Contains(label, "festival"):
		return "festival"
	case strings.Contains(topic, "concert"):
		return "concierto"
	case strings.Contains(topic, "expos"):
		return "exposicion"
	case strings.Contains(topic, "cinema") || strings.Contains(topic, "audiovisual") || strings.Contains(topic, "cine"):
		return "cine"
	case strings.Contains(topic, "teatr") || strings.Contains(topic, "danza") || strings.Contains(topic, "dansa"):
		return "teatro"
	case strings.Contains(topic, "fira") || strings.Contains(topic, "feria"):
		return "feria"
	case strings.Contains(topic, "festes") || strings.Contains(topic, "fiesta"):
		return "fiesta"
	case strings.Contains(topic, "infantil") || strings.Contains(topic, "familiar"):
		return "familiar"
	default:
		return municipalCategory(title, topic)
	}
}

// Use stable source URLs and remove exact duplicates within a snapshot. Do not
// merge unrelated performances merely because they share an artist or title.
func regionalUnique(items []Item) []Item {
	seen := make(map[string]int)
	out := make([]Item, 0, len(items))
	for _, item := range items {
		start, end := "", ""
		if item.StartDate != nil {
			start = *item.StartDate
		}
		if item.EndDate != nil {
			end = *item.EndDate
		}
		key := strings.ToLower(strings.Join([]string{item.Title, item.Province, item.Municipality, item.Venue, start, end, item.Schedule}, "|"))
		if index, ok := seen[key]; ok {
			if out[index].Price == "" && item.Price != "" {
				out[index].Price = item.Price
			}
			continue
		}
		seen[key] = len(out)
		out = append(out, item)
	}
	return out
}

type catalunyaRecord struct {
	Code         string `json:"codi"`
	Start        string `json:"data_inici"`
	End          string `json:"data_fi"`
	ApproxEnd    string `json:"data_fi_aproximada"`
	Title        string `json:"denominaci"`
	Topic        string `json:"tags_categor_es"`
	Price        string `json:"entrades"`
	Schedule     string `json:"horari"`
	Free         string `json:"gratuita"`
	Permanent    string `json:"permanent"`
	HidePerm     string `json:"ocultarpermanent"`
	Mode         string `json:"modalitat"`
	Ticket       string `json:"linkbotoentrades"`
	Location     string `json:"comarca_i_municipi"`
	Municipality string `json:"municipi"`
	Town         string `json:"localitat"`
	Venue        string `json:"espai"`
	HideDates    string `json:"amagar_dates"`
}

var validCatalunyaCode = regexp.MustCompile(`^[0-9]{5,20}$`)

func catalunyaPlace(raw string) (string, string) {
	parts := strings.Split(raw, "/")
	if len(parts) != 4 || parts[0] != "agenda:ubicacions" || parts[3] == "" {
		return "", ""
	}
	provinces := map[string]string{"barcelona": "Barcelona", "girona": "Girona", "lleida": "Lleida", "tarragona": "Tarragona"}
	town := strings.ReplaceAll(parts[3], "-", " ")
	return provinces[parts[1]], town
}

func catalunyaItem(row catalunyaRecord, today string) (Item, bool) {
	title := plainText(row.Title, 400)
	if title == "" || withdrawnTitle(title) || row.Mode != "Presencial" || !validCatalunyaCode.MatchString(row.Code) {
		return Item{}, false
	}
	province, town := catalunyaPlace(row.Location)
	if province == "" {
		province, town = catalunyaPlace(row.Municipality)
	}
	if province == "" {
		return Item{}, false
	}
	if place := plainText(row.Town, 240); place != "" {
		town = place
	}
	venue := plainText(row.Venue, 240)
	if town == "" && venue == "" {
		return Item{}, false
	}
	base, _ := url.Parse(catalunyaURL)
	q := url.Values{"codi": {row.Code}}
	if row.Municipality != "" {
		q.Set("municipi", row.Municipality)
	} else if row.Location != "" {
		q.Set("comarca_i_municipi", row.Location)
	}
	if row.Venue != "" {
		q.Set("espai", row.Venue)
	}
	base.RawQuery = q.Encode()
	item := Item{
		Kind: "evento", URL: base.String(), Title: title, Province: province,
		Municipality: town, Venue: venue, Category: regionalCategory(title, row.Topic),
		Schedule: plainText(row.Schedule, 240), Price: plainText(row.Price, 240), DetailsKnown: true,
	}
	if item.Price == "" && row.Free == "Sí" {
		item.Price = "Entrada gratuita"
	}
	if ticket, err := url.Parse(strings.TrimSpace(row.Ticket)); err == nil && ticket.Scheme == "https" && ticket.Hostname() != "" && ticket.User == nil {
		item.Ticket = CanonicalURL(base, row.Ticket)
	}
	if row.Permanent == "Sí" {
		if row.HidePerm != "No" {
			return Item{}, false
		}
		item.Kind = "actividad"
		if item.Category == "espectaculo" {
			item.Category = "visita"
		}
		return item, true
	}
	if row.HideDates == "true" || row.ApproxEnd == "true" {
		return Item{}, false
	}
	start, end := catalogueDate(row.Start), catalogueDate(row.End)
	if start == "" || end == "" || end < start || end < today {
		return Item{}, false
	}
	item.StartDate, item.EndDate = &start, &end
	return item, true
}

func fetchCatalunya(ctx context.Context, client *http.Client, source Source) (feedResult, error) {
	if source.FeedURL != catalunyaURL {
		return feedResult{}, errors.New("invalid Catalunya dataset URL")
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	today := regionalToday()
	metadata, err := municipalFetch(ctx, client, catalunyaMetadataURL)
	if err != nil {
		return feedResult{}, err
	}
	var info struct {
		RowsUpdatedAt int64 `json:"rowsUpdatedAt"`
	}
	if err := json.Unmarshal(metadata, &info); err != nil || info.RowsUpdatedAt <= 0 {
		return feedResult{}, errors.New("Catalunya dataset update metadata missing")
	}
	updated := time.Unix(info.RowsUpdatedAt, 0).UTC()
	if updated.Year() < 2000 || updated.After(time.Now().Add(24*time.Hour)) {
		return feedResult{}, errors.New("invalid Catalunya dataset update timestamp")
	}
	const pageSize = 500
	result := feedResult{sourceUpdatedAt: &updated}
	seen := make(map[string]bool)
	for page := 0; page < 16; page++ {
		u, _ := url.Parse(catalunyaURL)
		q := u.Query()
		q.Set("$select", "codi,data_inici,data_fi,data_fi_aproximada,denominaci,tags_categor_es,entrades,horari,gratuita,permanent,ocultarpermanent,modalitat,linkbotoentrades,comarca_i_municipi,espai,localitat,municipi,amagar_dates")
		q.Set("$where", "(data_fi >= '"+today+"T00:00:00' OR permanent = 'Sí') AND modalitat = 'Presencial'")
		q.Set("$order", ":id ASC")
		q.Set("$limit", strconv.Itoa(pageSize))
		q.Set("$offset", strconv.Itoa(page*pageSize))
		u.RawQuery = q.Encode()
		data, err := municipalFetch(ctx, client, u.String())
		if err != nil {
			return feedResult{}, err
		}
		var rows []catalunyaRecord
		if err := json.Unmarshal(data, &rows); err != nil || rows == nil {
			return feedResult{}, errors.New("invalid Catalunya dataset")
		}
		if len(rows) > 0 && (rows[0].Code == "" || rows[0].Title == "" || rows[0].Mode == "") {
			return feedResult{}, errors.New("unrecognized Catalunya dataset schema")
		}
		for _, row := range rows {
			if item, ok := catalunyaItem(row, today); ok && !seen[item.URL] {
				seen[item.URL] = true
				result.items = append(result.items, item)
			}
		}
		if len(rows) < pageSize {
			if page*pageSize+len(rows) > 50 && len(result.items) == 0 {
				return feedResult{}, errors.New("Catalunya dataset yielded no recognizable records; previous snapshot retained")
			}
			result.items = regionalUnique(result.items)
			result.completeSnapshot = true
			return result, nil
		}
		select {
		case <-ctx.Done():
			return feedResult{}, ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
	return feedResult{}, errors.New("Catalunya dataset exceeded page limit; previous snapshot retained")
}

type kulturklikRecord struct {
	Title    string `json:"documentName"`
	Topic    string `json:"eventType"`
	Start    string `json:"eventStartDate"`
	End      string `json:"eventEndDate"`
	Country  string `json:"eventCountryName"`
	Province string `json:"eventTerritoryName"`
	Town     string `json:"eventTownName"`
	Venue    string `json:"placename"`
	Online   string `json:"eventOnLine"`
	Schedule string `json:"eventTimeTable"`
	Price    string `json:"eventPrice"`
	Status   string `json:"eventStatus"`
	URL      string `json:"physicalUrl"`
}

func kulturklikItem(row kulturklikRecord, today string) (Item, bool) {
	if row.Country != "España" || row.Online != "No" || withdrawnTitle(row.Title+" "+row.Status) {
		return Item{}, false
	}
	switch row.Province {
	case "Álava", "Bizkaia", "Gipuzkoa":
	default:
		return Item{}, false
	}
	topic := strings.ToLower(strings.TrimSpace(row.Topic))
	switch topic {
	case "", "concurso", "conferencia", "jornada":
		return Item{}, false
	}
	start, end := regionalDate(row.Start, "02/01/2006"), regionalDate(row.End, "02/01/2006")
	if start == "" || end == "" || end < start || end < today {
		return Item{}, false
	}
	u, err := url.Parse(row.URL)
	if err != nil || u.Scheme != "https" || u.Hostname() != "www.kulturklik.euskadi.eus" || u.User != nil || !strings.Contains(u.Path, "/contenidos/evento/") {
		return Item{}, false
	}
	title, town, venue := plainText(row.Title, 400), plainText(row.Town, 240), plainText(row.Venue, 240)
	if title == "" || (town == "" && venue == "") {
		return Item{}, false
	}
	price := plainText(row.Price, 240)
	// The export sometimes substitutes '?' for the currency. Preserve the
	// published availability notice but do not guess the missing currency.
	if strings.Contains(price, "?") {
		price = ""
		if strings.Contains(strings.ToLower(row.Price), "agotad") {
			price = "Entradas agotadas"
		} else if strings.ContainsAny(row.Price, "0123456789") {
			price = strings.TrimSpace(strings.ReplaceAll(plainText(row.Price, 200), "?", "")) + " (moneda no indicada)"
		}
	}
	return Item{
		Kind: "evento", URL: CanonicalURL(u, row.URL), Title: title, Province: row.Province,
		Municipality: town, Venue: venue, Category: regionalCategory(title, row.Topic),
		StartDate: &start, EndDate: &end, Schedule: plainText(row.Schedule, 240),
		Price: price, DetailsKnown: true,
	}, true
}

func parseKulturklik(data []byte, today string) (feedResult, error) {
	var rows []kulturklikRecord
	if err := json.Unmarshal(data, &rows); err != nil || rows == nil {
		return feedResult{}, errors.New("invalid Kulturklik dataset")
	}
	if len(rows) > 0 && (rows[0].Title == "" || rows[0].URL == "" || rows[0].Start == "") {
		return feedResult{}, errors.New("unrecognized Kulturklik dataset schema")
	}
	result := feedResult{completeSnapshot: true}
	seen := make(map[string]bool)
	for _, row := range rows {
		if item, ok := kulturklikItem(row, today); ok && !seen[item.URL] {
			seen[item.URL] = true
			result.items = append(result.items, item)
		}
	}
	if len(rows) > 50 && len(result.items) == 0 {
		return feedResult{}, errors.New("Kulturklik dataset yielded no recognizable records; previous snapshot retained")
	}
	result.items = regionalUnique(result.items)
	return result, nil
}

func fetchKulturklik(ctx context.Context, client *http.Client, source Source) (feedResult, error) {
	if source.FeedURL != kulturklikURL {
		return feedResult{}, errors.New("invalid Kulturklik dataset URL")
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, kulturklikURL, nil)
	if err != nil {
		return feedResult{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "PlanToGo-Radar/0.5 (+https://github.com/WolcenOn/PlanToGo)")
	resp, err := client.Do(req)
	if err != nil {
		return feedResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return feedResult{}, fmt.Errorf("Kulturklik returned HTTP %d", resp.StatusCode)
	}
	const limit = 16 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return feedResult{}, err
	}
	if len(data) > limit {
		return feedResult{}, errors.New("Kulturklik dataset exceeded size limit")
	}
	return parseKulturklik(data, regionalToday())
}
