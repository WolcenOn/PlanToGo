package radar

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestCinemaDirectory(t *testing.T) {
	base, _ := url.Parse(cinemaDirectoryURL)
	list := []byte(`<main id="main-content"><a href="/aaiicc/agendaculturaldeandalucia/espacios/cines-victoria-rota"><span class="headline">Cines Victoria Rota</span></a><a href="https://example.com/espacios/no"><span class="headline">No</span></a><a href="?page=1">Cargar más</a></main>`)
	rows, next, err := cinemaDirectoryPage(list, base)
	if err != nil || len(rows) != 1 || !next {
		t.Fatalf("unexpected directory listing: %v %v %v", rows, next, err)
	}
	detail := []byte(`<main id="main-content"><a href="/aaiicc/agendaculturaldeandalucia/cadiz">Cádiz</a><a href="/aaiicc/agendaculturaldeandalucia/espacios/cines">Cines</a><a href="#"><span class="text_base text-accent">Avenida de la Marina, Rota, Cádiz</span></a><a href="https://example.org/programa">Consultar cartelera</a></main>`)
	item, ok, err := cinemaDetail(detail, rows[0])
	if err != nil || !ok || item.Category != "cine" || item.Kind != "actividad" || item.Province != "Cádiz" || item.Municipality != "Rota" || item.StartDate != nil || item.Website != "https://example.org/programa" {
		t.Fatalf("incorrect cinema detail: %+v %v %v", item, ok, err)
	}
	if _, _, err := cinemaDirectoryPage([]byte("<html></html>"), base); err == nil {
		t.Fatal("broken directory must not replace previous catalogue")
	}
}

func TestFilmAgendaPayload(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	var record filmRecord
	if err := json.Unmarshal([]byte(`{"film":{"id":12,"title":{"original":"Example","es":"Ejemplo"}},"screenings":[{"id":21,"film_id":12,"theater":{"id":"a","name":"Cine Local","region":"sevilla","address":"Calle Ejemplo"},"showtime_local":"2026-12-31T18:00:00","timezone":"Europe/Madrid","version":"vose","free":true,"screening_url":"https://www.filmagenda.es/s/21?destination=film"},{"id":22,"film_id":12,"theater":{"id":"a","name":"Cine Local","region":"sevilla"},"showtime_local":"2026-12-31T10:00:00","timezone":"Europe/Madrid","free":false,"screening_url":"https://www.filmagenda.es/s/22?destination=film"}]}`), &record); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	if err := json.NewEncoder(gz).Encode(record); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	var manifest filmManifest
	manifest.Datasets.Spain.RecordCount = 1
	manifest.Datasets.Spain.ScreeningCount = 2
	items, err := parseFilmAgendaPayload(b.Bytes(), manifest, now)
	if err != nil || len(items) != 1 {
		t.Fatalf("expected one future screening: %+v %v", items, err)
	}
	item := items[0]
	if item.Title != "Ejemplo" || item.Province != "Sevilla" || item.Municipality != "" || item.Schedule != "18:00" || item.Showtime == nil || !item.Showtime.Equal(time.Date(2026, 12, 31, 17, 0, 0, 0, time.UTC)) || item.Price != "Entrada gratuita" || !strings.Contains(item.URL, "destination=film") {
		t.Fatalf("bad screening: %+v", item)
	}
	manifest.Datasets.Spain.ScreeningCount++
	if _, err := parseFilmAgendaPayload(b.Bytes(), manifest, now); err == nil {
		t.Fatal("mismatched snapshot counts must fail")
	}
}

func TestLiveCinemaDirectory(t *testing.T) {
	if os.Getenv("RADAR_TEST_LIVE_AGENDA") != "1" {
		t.Skip("set RADAR_TEST_LIVE_AGENDA to check the public directory")
	}
	client := newFeedClient()
	defer client.CloseIdleConnections()
	result, err := fetchCinemaDirectory(context.Background(), client, Source{FeedURL: cinemaDirectoryURL})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.items) == 0 || !result.completeSnapshot {
		t.Fatal("directory produced no venues")
	}
	t.Logf("Cinema directory: %d venues", len(result.items))
	for _, item := range result.items {
		t.Logf("%s · %s · %s · website=%t", item.Title, item.Municipality, item.Province, item.Website != "")
	}
}
