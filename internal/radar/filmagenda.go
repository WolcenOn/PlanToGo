package radar

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
	_ "time/tzdata" // Embed IANA time zones for the minimal production container.
)

const filmAgendaURL = "https://data.filmagenda.es/v1/current.json"
const filmAgendaFilename = "spain-upcoming-films.ndjson.gz"

func FilmAgendaConfigured() bool {
	return strings.TrimSpace(os.Getenv("MFC_PARTNER_API_KEY")) != ""
}

type filmPointer struct {
	APIVersion      string    `json:"api_version"`
	SnapshotVersion string    `json:"snapshot_version"`
	PublishedAt     time.Time `json:"published_at"`
	ManifestURL     string    `json:"manifest_url"`
	ManifestSHA256  string    `json:"manifest_sha256"`
}

type filmPayload struct {
	Path        string `json:"path"`
	Format      string `json:"format"`
	Compression string `json:"compression"`
	Bytes       int64  `json:"bytes"`
	SHA256      string `json:"sha256"`
}

type filmManifest struct {
	APIVersion      string `json:"api_version"`
	SnapshotVersion string `json:"snapshot_version"`
	License         struct {
		URL         string `json:"url"`
		Attribution string `json:"attribution"`
	} `json:"license"`
	Datasets struct {
		Spain struct {
			RecordCount    int `json:"record_count"`
			ScreeningCount int `json:"screening_count"`
		} `json:"spain_upcoming_films"`
	} `json:"datasets"`
	Files []filmPayload `json:"files"`
}

type filmScreening struct {
	ID      int64 `json:"id"`
	FilmID  int64 `json:"film_id"`
	Theater struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Region  string `json:"region"`
		Address string `json:"address"`
	} `json:"theater"`
	Showtime    string `json:"showtime_local"`
	Timezone    string `json:"timezone"`
	Version     string `json:"version"`
	Free        *bool  `json:"free"`
	URL         string `json:"screening_url"`
	Annotations []struct {
		Label string `json:"label_es"`
	} `json:"annotations"`
}

type filmRecord struct {
	Film struct {
		ID       int64  `json:"id"`
		Year     int    `json:"year"`
		Runtime  int    `json:"runtime_minutes"`
		FilmType string `json:"film_type"`
		Title    struct {
			Original string `json:"original"`
			Display  string `json:"display"`
			Spanish  string `json:"es"`
		} `json:"title"`
	} `json:"film"`
	Screenings []filmScreening `json:"screenings"`
}

// Only the already-supported provinces are advertised in this release. A
// FilmAgenda region may span several municipalities: never invent the town.
var filmAgendaProvinces = map[string]string{
	"madrid": "Madrid", "barcelona": "Barcelona", "sevilla": "Sevilla", "malaga": "Málaga",
	"granada": "Granada", "bilbao": "Bizkaia", "donostia": "Gipuzkoa",
}

// FilmAgendaProvinces is the configured geographic coverage, not a claim
// that every cinema or every date within each province has sessions.
func FilmAgendaProvinces() []string {
	provinces := make([]string, 0, len(filmAgendaProvinces))
	for _, province := range filmAgendaProvinces {
		provinces = append(provinces, province)
	}
	sort.Strings(provinces)
	return provinces
}

func filmScreeningItem(record filmRecord, row filmScreening, now time.Time, zone *time.Location) (Item, bool) {
	province := filmAgendaProvinces[row.Theater.Region]
	if province == "" || row.ID <= 0 || record.Film.ID <= 0 || row.FilmID != record.Film.ID || row.Theater.ID == "" || row.Timezone != "Europe/Madrid" {
		return Item{}, false
	}
	showtime, err := time.ParseInLocation("2006-01-02T15:04:05", row.Showtime, zone)
	if err != nil || showtime.Format("2006-01-02T15:04:05") != row.Showtime || !showtime.After(now) ||
		showtime.Add(time.Hour).Format("2006-01-02T15:04:05") == row.Showtime || showtime.Add(-time.Hour).Format("2006-01-02T15:04:05") == row.Showtime {
		return Item{}, false
	}
	u, err := url.Parse(row.URL)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return Item{}, false
	}
	switch u.Hostname() {
	case "www.filmagenda.es", "filmagenda.es", "www.madridfilmcalendar.com", "madridfilmcalendar.com":
	default:
		return Item{}, false
	}
	title := ""
	for _, label := range []string{record.Film.Title.Display, record.Film.Title.Spanish, record.Film.Title.Original} {
		if title = plainText(label, 400); title != "" {
			break
		}
	}
	venue := plainText(row.Theater.Name, 240)
	if title == "" || venue == "" {
		return Item{}, false
	}
	if address := plainText(row.Theater.Address, 240); address != "" {
		venue = plainText(venue+" · "+address, 400)
	}
	var facts []string
	price := ""
	switch row.Version {
	case "vose":
		facts = append(facts, "Audio original o sin doblar; subtítulos no confirmados.")
	case "dubbed":
		facts = append(facts, "Versión doblada; idioma no especificado.")
	}
	if record.Film.Year >= 1888 && record.Film.Year <= now.Year()+2 {
		facts = append(facts, fmt.Sprintf("Año: %d", record.Film.Year))
	}
	if record.Film.Runtime > 0 && record.Film.Runtime <= 600 {
		facts = append(facts, fmt.Sprintf("Duración de referencia: %d min", record.Film.Runtime))
	}
	switch record.Film.FilmType {
	case "feature":
		facts = append(facts, "Largometraje")
	case "short":
		facts = append(facts, "Cortometraje")
	case "documentary":
		facts = append(facts, "Documental")
	}
	annotationCount := 0
	seenLabels := map[string]bool{}
	for _, note := range row.Annotations {
		label := plainText(note.Label, 100)
		if label != "" && !seenLabels[label] && annotationCount < 3 {
			facts = append(facts, label)
			seenLabels[label] = true
			annotationCount++
		}
	}
	summary := plainText(strings.Join(facts, " · "), 500)
	if row.Free != nil && *row.Free {
		price = "Entrada gratuita"
	}
	day := showtime.Format("2006-01-02")
	return Item{
		Kind: "evento", URL: row.URL, Title: title, Summary: summary, Category: "cine",
		Province: province, Venue: venue, Schedule: showtime.Format("15:04"),
		StartDate: &day, EndDate: &day, Showtime: &showtime, Price: price, DetailsKnown: true,
	}, true
}

func parseFilmAgendaPayload(compressed []byte, manifest filmManifest, now time.Time) ([]Item, error) {
	zone, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		return nil, err
	}
	gz, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, errors.New("invalid FilmAgenda gzip")
	}
	defer gz.Close()
	const decodedLimit = 128 << 20
	limited := &io.LimitedReader{R: gz, N: decodedLimit + 1}
	scanner := bufio.NewScanner(limited)
	scanner.Buffer(make([]byte, 64<<10), 8<<20)
	seen := map[string]bool{}
	result := []Item{}
	records, screenings := 0, 0
	for scanner.Scan() {
		var record filmRecord
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil || record.Film.ID <= 0 || len(record.Screenings) == 0 {
			return nil, errors.New("invalid FilmAgenda record")
		}
		records++
		screenings += len(record.Screenings)
		for _, row := range record.Screenings {
			if item, ok := filmScreeningItem(record, row, now, zone); ok && !seen[item.URL] {
				seen[item.URL] = true
				result = append(result, item)
			}
		}
		if len(result) > 25000 {
			return nil, errors.New("FilmAgenda accepted record limit exceeded")
		}
	}
	if scanner.Err() != nil || limited.N <= 0 {
		return nil, errors.New("invalid or oversized FilmAgenda payload")
	}
	if records != manifest.Datasets.Spain.RecordCount || screenings != manifest.Datasets.Spain.ScreeningCount {
		return nil, errors.New("FilmAgenda manifest counts do not match payload")
	}
	return result, nil
}

func matchesSHA(data []byte, expected string) bool {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:]) == expected
}

var filmSnapshotVersion = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9_.-]{0,127}$`)

func filmGatewayURL(raw, path string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() == "data.filmagenda.es" && u.Port() == "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && u.Path == path
}

// No response bodies or signed download URLs are logged: errors may contain
// secrets. A dedicated client never follows an authenticated redirect.
func filmRequest(ctx context.Context, client *http.Client, target, key string, max int64) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, "", errors.New("invalid FilmAgenda request")
	}
	req.Header.Set("User-Agent", "PlanToGo-Radar/0.6 (+https://github.com/WolcenOn/PlanToGo)")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", errors.New("FilmAgenda network request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTemporaryRedirect {
		return nil, resp.Header.Get("Location"), nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("FilmAgenda returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil || int64(len(data)) > max {
		return nil, "", errors.New("invalid or oversized FilmAgenda response")
	}
	return data, "", nil
}

func fetchFilmAgenda(ctx context.Context, _ *http.Client, source Source) (feedResult, error) {
	key := strings.TrimSpace(os.Getenv("MFC_PARTNER_API_KEY"))
	if key == "" || source.FeedURL != filmAgendaURL {
		return feedResult{}, errors.New("FilmAgenda is not configured")
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 45 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	pointerData, redirect, err := filmRequest(ctx, client, filmAgendaURL, key, 64<<10)
	if err != nil {
		return feedResult{}, fmt.Errorf("FilmAgenda pointer: %w", err)
	}
	if redirect != "" {
		return feedResult{}, errors.New("unexpected FilmAgenda pointer redirect")
	}
	var pointer filmPointer
	if err := json.Unmarshal(pointerData, &pointer); err != nil || pointer.APIVersion != "v1" || !filmSnapshotVersion.MatchString(pointer.SnapshotVersion) || pointer.PublishedAt.IsZero() || pointer.PublishedAt.After(time.Now().Add(time.Hour)) {
		return feedResult{}, errors.New("invalid FilmAgenda current pointer")
	}
	path := "/v1/snapshots/" + pointer.SnapshotVersion + "/"
	if !filmGatewayURL(pointer.ManifestURL, path+"manifest.json") {
		return feedResult{}, errors.New("invalid FilmAgenda manifest URL")
	}
	if source.ETag == pointer.SnapshotVersion {
		return feedResult{unchanged: true}, nil
	}
	manifestData, redirect, err := filmRequest(ctx, client, pointer.ManifestURL, key, 1<<20)
	if err != nil {
		return feedResult{}, fmt.Errorf("FilmAgenda manifest: %w", err)
	}
	if redirect != "" || !matchesSHA(manifestData, pointer.ManifestSHA256) {
		return feedResult{}, errors.New("FilmAgenda manifest checksum or redirect invalid")
	}
	var manifest filmManifest
	if err := json.Unmarshal(manifestData, &manifest); err != nil || manifest.APIVersion != "v1" || manifest.SnapshotVersion != pointer.SnapshotVersion ||
		strings.TrimRight(manifest.License.URL, "/") != "https://creativecommons.org/licenses/by/4.0" || strings.TrimSpace(manifest.License.Attribution) == "" || len(manifest.License.Attribution) > 1000 {
		return feedResult{}, errors.New("invalid FilmAgenda manifest or attribution")
	}
	var file filmPayload
	for _, candidate := range manifest.Files {
		if candidate.Path == filmAgendaFilename {
			file = candidate
			break
		}
	}
	if file.Path == "" || file.Format != "ndjson" || file.Compression != "gzip" || file.Bytes <= 0 || file.Bytes > 32<<20 || manifest.Datasets.Spain.RecordCount <= 0 || manifest.Datasets.Spain.ScreeningCount <= 0 {
		return feedResult{}, errors.New("FilmAgenda all-cities payload missing or invalid")
	}
	_, signed, err := filmRequest(ctx, client, "https://data.filmagenda.es"+path+filmAgendaFilename, key, 64<<10)
	if err != nil {
		return feedResult{}, err
	}
	u, err := url.Parse(signed)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || !strings.HasSuffix(u.Hostname(), ".r2.cloudflarestorage.com") || u.RawQuery == "" {
		return feedResult{}, errors.New("invalid FilmAgenda signed download destination")
	}
	compressed, redirect, err := filmRequest(ctx, client, signed, "", file.Bytes)
	if err != nil {
		return feedResult{}, fmt.Errorf("FilmAgenda payload download: %w", err)
	}
	if redirect != "" || int64(len(compressed)) != file.Bytes || !matchesSHA(compressed, file.SHA256) {
		return feedResult{}, errors.New("FilmAgenda payload checksum, size or redirect invalid")
	}
	items, err := parseFilmAgendaPayload(compressed, manifest, time.Now())
	if err != nil {
		return feedResult{}, err
	}
	return feedResult{items: items, completeSnapshot: true, etag: pointer.SnapshotVersion, sourceUpdatedAt: &pointer.PublishedAt, attribution: manifest.License.Attribution}, nil
}
