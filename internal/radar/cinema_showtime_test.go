package radar

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAgendaCinemaShowtime(t *testing.T) {
	for _, tc := range []struct {
		start, end, schedule string
		want                 string
	}{
		{"2027-01-19", "2027-01-19", "19:30 horas", "19:30"},
		{"2027-01-19", "2027-01-19", "18:30 horas conversación 19:30 horas Proyección", "19:30"},
		{"2027-01-19", "2027-01-20", "19:30", ""},
		{"2027-01-19", "2027-01-19", "19:00 y 21:00", ""},
		{"2027-01-19", "2027-01-19", "19:00 Proyección y 21:00 Proyección", ""},
		{"2027-01-19", "2027-01-19", "19:00-21:00", ""},
		{"2027-01-19", "2027-01-19", "19:30 presentación", ""},
		{"2027-03-28", "2027-03-28", "02:30", ""},
		{"2027-10-31", "2027-10-31", "02:30", ""},
	} {
		got := agendaScreeningTime(tc.start, tc.end, tc.schedule)
		if tc.want == "" {
			if got != nil {
				t.Errorf("unexpected showtime for %+v: %v", tc, got)
			}
		} else if got == nil || got.Format("15:04") != tc.want {
			t.Errorf("incorrect showtime for %+v: %v", tc, got)
		}
	}
	// The production listing format supplies a venue, one day and a screening hour.
	base, _ := url.Parse("https://www.juntadeandalucia.es" + agendaPath + "actividades/filmoteca-de-andalucia")
	fixture := `<div class="border-2 overflow-hidden"><div class="border-y-2"><div><div class="text-4xl">19</div><div class="text-sm">Enero</div><div class="text-xs">2027</div></div></div><div class="headline"><a href="/aaiicc/agendaculturaldeandalucia/evento/ejemplo">Película de prueba</a></div><div class="text-accent text_base">Filmoteca de Andalucía - Sevilla</div><div class="text_base">19:30 horas</div></div>`
	items, _, err := parseAgenda(strings.NewReader(fixture), base, "cine")
	if err != nil || len(items) != 1 || items[0].Showtime == nil || items[0].Province != "Sevilla" || items[0].Category != "cine" {
		t.Fatalf("invalid projection: %+v %v", items, err)
	}
}

func TestHuelvaTheatreCards(t *testing.T) {
	base, _ := url.Parse(huelvaTheatresURL)
	fixture := `<html><body>
	<div class="card"><span>date_range 13 Febrero 2027</span><span>cine</span><p>Lugar: Gran Teatro de Huelva</p><h2>Película A</h2><p><strong>Fecha:</strong> 13 de febrero de 2027</p><p><strong>Hora:</strong> 20:00</p><p>Precio: 5€</p><a href="/es/productos/descripcion/pelicula-a">+ INFO</a></div>
	<div><span>date_range 14 Febrero 2027</span><span>teatro</span><p>Lugar: Casa Colón</p><h2>Obra A</h2><p>FECHA: domingo, 14 de febrero de 2027.</p><p>HORA: 20:00 h.</p><p>Precio: Desde 12€</p><a href="/es/productos/descripcion/obra-a">+ INFO</a></div>
	<div><span>cine</span><p>Lugar: Sala de prueba</p><h2>Película B</h2><p>Fecha: 15 de febrero de 2027</p><p>Hora: 19:00 y 21:00</p><a href="/es/productos/descripcion/pelicula-b">+ INFO</a></div>
	<div><span>cine</span><p>Lugar: Sala de prueba</p><h2>Película C</h2><p>Fecha: 15 de febrero de 2027</p><p>Hora: 20:00</p><a href="https://evil.example/es/productos/descripcion/pelicula-c">+ INFO</a></div>
	<div><span>date_range 17 Febrero 2027</span><span>cine</span><p>Lugar: Sala de prueba</p><h2>Película D</h2><p>Fecha: 18 de febrero de 2027</p><p>Hora: 20:00</p><a href="/es/productos/descripcion/pelicula-d">+ INFO</a></div>
	</body></html>`
	items, err := parseHuelvaTheatres([]byte(fixture), base)
	if err != nil || len(items) != 3 {
		t.Fatalf("unexpected Huelva cards: %+v %v", items, err)
	}
	if a := items[0]; a.Category != "cine" || a.Municipality != "Huelva" || a.Showtime == nil || a.Showtime.Format("2006-01-02 15:04") != "2027-02-13 20:00" || a.Price != "5€" || a.Ticket != "" {
		t.Fatalf("unexpected screening: %+v", a)
	}
	if items[1].Category != "teatro" || items[1].Showtime != nil || items[1].Price != "Desde 12€" || items[2].Showtime != nil {
		t.Fatalf("incorrect theatre/schedule parsing: %+v", items)
	}
	if _, err := parseHuelvaTheatres([]byte("<html>interstitial</html>"), base); err == nil {
		t.Fatal("unrecognized listing must fail")
	}
}

func TestFilmAgendaExtraFacts(t *testing.T) {
	var record filmRecord
	if err := json.Unmarshal([]byte(`{"film":{"id":1,"title":{"display":"Película de prueba"},"year":2026,"runtime_minutes":95,"film_type":"documentary"},"screenings":[{"id":2,"film_id":1,"theater":{"id":"a","name":"Cine de prueba","region":"sevilla"},"showtime_local":"2027-02-13T20:00:00","timezone":"Europe/Madrid","version":"vose","free":false,"screening_url":"https://www.filmagenda.es/screenings/2","annotations":[{"label_es":"Coloquio"}]}]}`), &record); err != nil {
		t.Fatal(err)
	}
	zone, _ := time.LoadLocation("Europe/Madrid")
	item, ok := filmScreeningItem(record, record.Screenings[0], time.Date(2027, 1, 1, 0, 0, 0, 0, zone), zone)
	if !ok || !strings.Contains(item.Summary, "95 min") || !strings.Contains(item.Summary, "2026") || !strings.Contains(item.Summary, "Documental") || !strings.Contains(item.Summary, "Coloquio") || item.Price != "" || item.Ticket != "" {
		t.Fatalf("unexpected metadata: %+v", item)
	}
}

func TestLiveCinemaPublicProgrammes(t *testing.T) {
	if os.Getenv("RADAR_TEST_LIVE_CINEMA_PUBLIC") != "1" {
		t.Skip("live cinema programme check not requested")
	}
	client := newFeedClient()
	defer client.CloseIdleConnections()
	t.Run("Filmoteca", func(t *testing.T) {
		source := Source{ID: "agenda-filmoteca", FeedURL: "https://www.juntadeandalucia.es" + agendaPath + "actividades/filmoteca-de-andalucia", EventTopic: "cine"}
		result, err := fetchAgenda(context.Background(), client, source)
		if err != nil {
			t.Fatal(err)
		}
		sessions := 0
		for _, item := range result.items {
			if item.Showtime != nil {
				sessions++
			}
		}
		t.Logf("Filmoteca: %d dated events; %d precise screening times", len(result.items), sessions)
	})
	t.Run("Huelva", func(t *testing.T) {
		result, err := fetchHuelvaTheatres(context.Background(), client, Source{ID: "huelva-teatros", FeedURL: huelvaTheatresURL})
		if err != nil {
			t.Fatal(err)
		}
		sessions := 0
		for _, item := range result.items {
			if item.Showtime != nil {
				sessions++
			}
		}
		t.Logf("Huelva municipal programme: %d events; %d precise screening times", len(result.items), sessions)
	})
}
