package radar

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"
)

const agendaFixture = `<html><body>
<div class="w-full border-2 overflow-hidden">
  <div class="relative">
    <a href="/aaiicc/agendaculturaldeandalucia/evento/concierto-verificado"><img alt="Concierto sinfónico"></a>
    <div class="border-y-2 border-primary">
      <div class="flex items-center"><div class="text-4xl">30</div><div><div class="text-sm">Diciembre</div><div class="text-xs">2026</div></div></div>
      <div> al </div>
      <div class="flex items-center"><div class="text-4xl">03</div><div><div class="text-sm">Enero</div><div class="text-xs">2027</div></div></div>
    </div>
  </div>
  <div class="p-4 flex-1"><div class="headline"><a href="/aaiicc/agendaculturaldeandalucia/evento/concierto-verificado">Concierto &amp; amigos</a></div>
    <div class="text-accent text_base"><a href="/aaiicc/agendaculturaldeandalucia/espacios/teatro">Teatro Municipal - Sevilla</a></div>
    <div class="text_base"><p>19:00 horas</p></div>
  </div>
</div>
<div class="w-full border-2 overflow-hidden">
  <div class="headline"><a href="/aaiicc/agendaculturaldeandalucia/evento/sin-fecha">Sin fecha</a></div>
  <div class="text-accent text_base">Teatro</div>
</div>
<a href="?page=1">Cargar más</a>
</body></html>`

func TestParseAgenda(t *testing.T) {
	base, _ := url.Parse("https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades")
	items, more, err := parseAgenda(strings.NewReader(agendaFixture), base, "espectaculos")
	if err != nil || len(items) != 1 || !more {
		t.Fatalf("unexpected agenda: %v, %v, %v", items, more, err)
	}
	got := items[0]
	if got.Title != "Concierto & amigos" || got.StartDate == nil || *got.StartDate != "2026-12-30" ||
		got.EndDate == nil || *got.EndDate != "2027-01-03" || got.Category != "concierto" ||
		got.Venue != "Teatro Municipal - Sevilla" || got.Schedule != "19:00 horas" || got.PublishedAt != nil {
		t.Fatalf("unexpected event: %+v", got)
	}
	if _, _, err := parseAgenda(strings.NewReader("<html>interstitial</html>"), base, "cine"); err == nil {
		t.Fatal("unrecognized agenda must fail")
	}
	if category := agendaCategory("cine", "Un título desconocido"); category != "cine" {
		t.Fatalf("source topic should classify cinema: %s", category)
	}
}

func TestLiveOfficialAgenda(t *testing.T) {
	if os.Getenv("RADAR_TEST_LIVE_AGENDA") != "1" {
		t.Skip("live official agenda check not requested")
	}
	source := Source{
		FeedURL:    "https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades?province=1445&topic=1429",
		EventTopic: "espectaculos",
	}
	client := newFeedClient()
	defer client.CloseIdleConnections()
	result, err := fetchAgenda(context.Background(), client, source)
	if err != nil || len(result.items) == 0 {
		t.Fatalf("live official agenda returned %d events: %v", len(result.items), err)
	}
	t.Logf("official agenda: %d dated cards; example %s (%s)", len(result.items), result.items[0].Title, *result.items[0].StartDate)
}

func TestLeisureCategories(t *testing.T) {
	for _, tc := range []struct {
		topic string
		title string
		want  string
	}{
		{"fiesta", "Cabalgata de Reyes", "fiesta"},
		{"fiesta", "Feria del Caballo", "feria"},
		{"fiesta", "Romería de San Sebastián", "fiesta"},
		{"fiesta", "Concierto en la feria", "concierto"},
		{"fiesta", "Feria del vino", "gastronomia"},
		{"", "Exposiciones de pintura", "exposicion"},
		{"familiar", "Taller infantil", "familiar"},
		{"exposicion", "Arte contemporáneo", "exposicion"},
		{"fiesta", "Ruta de tapas", "gastronomia"},
		{"fiesta", "Mercadillo artesanal", "mercado"},
	} {
		if got := agendaCategory(tc.topic, tc.title); got != tc.want {
			t.Errorf("%s: got %s want %s", tc.title, got, tc.want)
		}
	}
}
