package radar

import (
	"context"
	"net/http"
	"os"
	"testing"
)

func TestCatalunyaEvent(t *testing.T) {
	row := catalunyaRecord{
		Code: "202612310001", Title: "Concert de cap d'any", Topic: "agenda:categories/concerts",
		Start: "2027-01-03T00:00:00.000", End: "2027-01-03T00:00:00.000",
		Mode: "Presencial", Location: "agenda:ubicacions/girona/girones/girona",
		Town: "Girona", Venue: "Auditori", Schedule: "20 h", Price: "12 €",
		Ticket: "https://example.org/entrades",
	}
	item, ok := catalunyaItem(row, "2026-12-31")
	if !ok || item.Province != "Girona" || item.Category != "concierto" || item.Price != "12 €" || item.Ticket == "" || item.StartDate == nil || *item.StartDate != "2027-01-03" {
		t.Fatalf("unexpected event: %+v", item)
	}
	for _, change := range []func(*catalunyaRecord){
		func(r *catalunyaRecord) { r.End = "2026-12-01" },
		func(r *catalunyaRecord) { r.Title = "Concert cancel·lat" },
		func(r *catalunyaRecord) { r.Mode = "Virtual" },
		func(r *catalunyaRecord) { r.Location = "agenda:ubicacions/unknown/foo/bar" },
		func(r *catalunyaRecord) { r.HideDates = "true" },
		func(r *catalunyaRecord) { r.ApproxEnd = "true" },
	} {
		copy := row
		change(&copy)
		if _, ok := catalunyaItem(copy, "2026-12-31"); ok {
			t.Fatalf("unexpected accepted event: %+v", copy)
		}
	}
	row.Permanent, row.HidePerm = "Sí", "No"
	row.Start, row.End, row.Ticket, row.Price, row.Free = "", "", "javascript:alert(1)", "", "Sí"
	item, ok = catalunyaItem(row, "2026-12-31")
	if !ok || item.Kind != "actividad" || item.StartDate != nil || item.EndDate != nil || item.Ticket != "" || item.Price != "Entrada gratuita" {
		t.Fatalf("incorrect permanent activity: %+v", item)
	}
	row.HidePerm = "Sí"
	if _, ok := catalunyaItem(row, "2026-12-31"); ok {
		t.Fatal("hidden permanent activity must not be accepted")
	}
}

func TestKulturklikSnapshot(t *testing.T) {
	data := []byte(`[
		{"documentName":"Teatro de prueba","eventType":"Teatro","eventStartDate":"01/01/2027","eventEndDate":"01/01/2027","eventCountryName":"España","eventTerritoryName":"Bizkaia","eventTownName":"Bilbao","placename":"Teatro","eventOnLine":"No","eventTimeTable":"21:00","eventPrice":"18 €","physicalUrl":"https://www.kulturklik.euskadi.eus/webkklik00-detalle/es/contenidos/evento/123/es_def/index.shtml"},
		{"documentName":"Teatro cancelado","eventType":"Teatro","eventStartDate":"01/01/2027","eventEndDate":"01/01/2027","eventCountryName":"España","eventTerritoryName":"Bizkaia","eventTownName":"Bilbao","eventOnLine":"No","physicalUrl":"https://www.kulturklik.euskadi.eus/webkklik00-detalle/es/contenidos/evento/456/es_def/index.shtml"},
		{"documentName":"Concierto antiguo","eventType":"Concierto","eventStartDate":"01/01/2026","eventEndDate":"01/01/2026","eventCountryName":"España","eventTerritoryName":"Bizkaia","eventTownName":"Bilbao","eventOnLine":"No","physicalUrl":"https://www.kulturklik.euskadi.eus/webkklik00-detalle/es/contenidos/evento/789/es_def/index.shtml"}
	]`)
	result, err := parseKulturklik(data, "2026-12-31")
	if err != nil || !result.completeSnapshot || len(result.items) != 1 {
		t.Fatalf("invalid result: %+v, %v", result, err)
	}
	if item := result.items[0]; item.Category != "teatro" || item.Schedule != "21:00" || item.Price != "18 €" || item.Province != "Bizkaia" {
		t.Fatalf("unexpected parsed record: %+v", item)
	}
	for _, invalid := range []string{"null", "{}", "[{}]", "broken snapshot"} {
		if _, err := parseKulturklik([]byte(invalid), "2026-12-31"); err == nil {
			t.Fatalf("invalid snapshot accepted: %s", invalid)
		}
	}
}

func TestRegionalDistinctSessions(t *testing.T) {
	a := Item{Title: "Concierto", Province: "Girona", Municipality: "Girona", Venue: "Auditori", Schedule: "20:00"}
	b := a
	b.Price = "12 €"
	c := a
	c.Schedule = "22:00"
	got := regionalUnique([]Item{a, b, c})
	if len(got) != 2 || got[0].Price != "12 €" || got[1].Schedule != "22:00" {
		t.Fatalf("unexpected deduplication: %+v", got)
	}
}

func TestLiveRegionalSources(t *testing.T) {
	if os.Getenv("RADAR_TEST_LIVE_AGENDA") != "1" {
		t.Skip("live sources smoke test disabled")
	}
	client := newFeedClient()
	defer client.CloseIdleConnections()
	for _, check := range []struct {
		name  string
		url   string
		fetch func(context.Context, *http.Client, Source) (feedResult, error)
	}{
		{"Catalunya", catalunyaURL, fetchCatalunya},
		{"Kulturklik", kulturklikURL, fetchKulturklik},
	} {
		t.Run(check.name, func(t *testing.T) {
			result, err := check.fetch(context.Background(), client, Source{FeedURL: check.url})
			if err != nil {
				t.Fatal(err)
			}
			if !result.completeSnapshot || len(result.items) == 0 {
				t.Fatalf("no accepted records: %+v", result)
			}
			t.Logf("%d accepted records", len(result.items))
		})
	}
}
