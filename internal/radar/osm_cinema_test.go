package radar

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestOSMCinemaParser(t *testing.T) {
	now := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	data := []byte(`{"osm3s":{"timestamp_osm_base":"2027-01-01T09:00:00Z"},"elements":[{"type":"node","id":123,"tags":{"amenity":"cinema","name":"Cine Ejemplo","addr:city":"Lepe","addr:street":"Calle Mayor","addr:housenumber":"1","website":"https://example.org/cine"}},{"type":"node","id":123,"tags":{"amenity":"cinema","name":"Duplicado"}},{"type":"way","id":234,"tags":{"amenity":"cinema","name":"Cine Cerrado","disused":"yes"}},{"type":"node","id":345,"tags":{"amenity":"restaurant","name":"Otro"}},{"type":"way","id":456,"tags":{"amenity":"cinema","name":"Cine sin municipio","website":"javascript:alert(1)"}}]}`)
	result, err := parseOSMCinemas(data, "Huelva", now)
	if err != nil || len(result.items) != 2 || !result.completeSnapshot || !strings.Contains(result.attribution, "ODbL") {
		t.Fatalf("unexpected result: %+v %v", result, err)
	}
	first := result.items[0]
	if first.Kind != "actividad" || first.Category != "cine" || first.Province != "Huelva" || first.Municipality != "Lepe" || first.Website != "https://example.org/cine" || first.URL != "https://www.openstreetmap.org/node/123" || first.Showtime != nil || first.StartDate != nil || first.DetailsKnown {
		t.Fatalf("invalid OSM candidate: %+v", first)
	}
	if result.items[1].Municipality != "" || result.items[1].Website != "" {
		t.Fatal("must not invent locality or accept unsafe website")
	}
	for _, invalid := range []string{
		`{"osm3s":{"timestamp_osm_base":"2027-01-01T09:00:00Z"},"elements":[]}`,
		`{"remark":"runtime error","osm3s":{"timestamp_osm_base":"2027-01-01T09:00:00Z"},"elements":[{"type":"node","id":123,"tags":{"amenity":"cinema","name":"Cine"}}]}`,
		`{"osm3s":{"timestamp_osm_base":"2026-12-01T09:00:00Z"},"elements":[{"type":"node","id":123,"tags":{"amenity":"cinema","name":"Cine"}}]}`,
	} {
		if _, err := parseOSMCinemas([]byte(invalid), "Huelva", now); err == nil {
			t.Fatal("empty, partial or stale feed must fail")
		}
	}
}

func TestOSMSourceMigration(t *testing.T) {
	data, err := os.ReadFile("../../migrations/000019_radar_osm_cinemas.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"osm-cines-huelva", "osm-cines-sevilla"} {
		_, code, ok := osmCinemaProvince(id)
		if !ok || !strings.Contains(string(data), osmCinemaURL(code)) {
			t.Fatalf("migration URL does not match allowlist for %s", id)
		}
	}
	if _, _, ok := osmCinemaProvince("unconfigured"); ok {
		t.Fatal("unknown source must not be allowed")
	}
}

func TestLiveOSMCinemas(t *testing.T) {
	if os.Getenv("RADAR_TEST_LIVE_AGENDA") != "1" {
		t.Skip("set RADAR_TEST_LIVE_AGENDA to check the public Overpass instance")
	}
	client := newFeedClient()
	defer client.CloseIdleConnections()
	result, err := fetchOSMCinemas(context.Background(), client, Source{ID: "osm-cines-huelva", FeedURL: osmCinemaURL("ES-H")})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Huelva OSM cinema candidates: %d", len(result.items))
}
