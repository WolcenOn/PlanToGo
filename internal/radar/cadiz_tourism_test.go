package radar

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"
)

const tourFixture = `<html><h1>Feria de muestra</h1><div id="out-features" class="event-features">
<div class="feature"><img src="/templates/calendar-event.svg"><p class="feature-txt">24.04.27 - 01.05.27</p></div>
<div class="feature"><img src="/templates/ferias.svg"><p class="feature-txt">ferias</p></div>
<div class="feature"><img src="/templates/location.svg"><p class="feature-txt">Sanlúcar de Barrameda</p><a href="/mapa">Ver mapa</a></div>
</div></html>`

func TestCadizTourismFacts(t *testing.T) {
	base, _ := url.Parse(cadizTourismURL)
	list := `<a class="see-event" href="/es/eventos/feria">Ver evento</a>
<a class="see-event" href="/es/eventos/feria">Ver evento</a>
<a class="see-event" href="https://another.example/es/eventos/feria">Ver evento</a>
<a href="/es/agenda">Ver evento</a>`
	links, err := parseCadizTourismLinks([]byte(list), base)
	if err != nil || len(links) != 1 {
		t.Fatalf("unexpected links: %v %v", links, err)
	}
	item, ok, err := parseCadizTourismDetail([]byte(tourFixture), links[0])
	if err != nil || !ok || item.Title != "Feria de muestra" || item.Category != "feria" ||
		item.Municipality != "Sanlúcar de Barrameda" || item.Province != "Cádiz" || item.Venue != "" ||
		item.StartDate == nil || *item.StartDate != "2027-04-24" || *item.EndDate != "2027-05-01" ||
		item.Price != "" || item.Poster != "" || item.Schedule != "" {
		t.Fatalf("unexpected published facts: %+v %v %v", item, ok, err)
	}
	for _, date := range []string{"24 ABR - 01 MAY", "31.02.27", "01.05.27 - 24.04.27", "24.04.27 - mayo"} {
		bad := strings.Replace(tourFixture, "24.04.27 - 01.05.27", date, 1)
		if _, ok, _ := parseCadizTourismDetail([]byte(bad), links[0]); ok {
			t.Fatalf("accepted uncertain or invalid date %s", date)
		}
	}
	for _, tc := range []struct {
		title, topic, want string
	}{
		{"Romería de San Sebastián", "romerías", "fiesta"},
		{"Carnaval de Cádiz", "carnaval", "fiesta"},
		{"Miradas al agua", "exposiciones", "exposicion"},
		{"Feria del queso", "ferias", "gastronomia"},
		{"Feria del Caballo", "ferias", "feria"},
		{"Festival de Jerez", "flamenco", "festival"},
		{"Visita cultural", "cultura", "espectaculo"},
		{"Carrera de prueba", "deporte", ""},
	} {
		if got := tourCategory(tc.title, tc.topic); got != tc.want {
			t.Errorf("%s: got %q want %q", tc.title, got, tc.want)
		}
	}
}

func TestLiveCadizTourism(t *testing.T) {
	if os.Getenv("RADAR_TEST_CADIZ_TOURISM") != "1" {
		t.Skip("optional provincial agenda check; obtain access approval first")
	}
	client := newFeedClient()
	defer client.CloseIdleConnections()
	result, err := fetchCadizTourism(context.Background(), client, Source{FeedURL: cadizTourismURL})
	if err != nil || len(result.items) == 0 {
		t.Fatalf("live Cádiz tourism: %d %v", len(result.items), err)
	}
	towns := map[string]bool{}
	categories := map[string]int{}
	for _, item := range result.items {
		towns[item.Municipality] = true
		categories[item.Category]++
	}
	t.Logf("Cádiz turismo: %d dated leisure records in %d municipalities, categories %v", len(result.items), len(towns), categories)
}
