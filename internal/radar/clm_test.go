package radar

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"
)

func TestCLMListing(t *testing.T) {
	base, _ := url.Parse("https://agendacultural.castillalamancha.es/Albacete")
	fixture := []byte(`<a class="article__link" href="/actividad/visita">
	<div class="field--name-field-localidad-actividad">Albacete</div><h2 class="activity__title">Museo de prueba</h2>
	<div class="field--name-field-fecha-actividad"><div class="field__item">Actividad permanente</div></div>
	<div class="field--name-field-lugar-actividad">Museo</div></a>
	<a class="article__link" href="/actividad/concierto"><div class="field--name-field-localidad-actividad">Albacete</div>
	<h2 class="activity__title">Concierto de prueba</h2><div class="field--name-field-fecha-actividad">
	<div class="field__item">09-12-2026 a 11-01-2027</div><div class="field__item">09-12-2026 a 11-01-2027</div></div></a>
	<a class="article__link" href="https://example.org/fake"><h2 class="activity__title">Fuera de fuente</h2></a>
	<a rel="next" href="?page=1">Siguiente</a>`)
	items, next, err := parseCLMListing(fixture, base, "Albacete")
	if err != nil || len(items) != 2 || !next {
		t.Fatalf("unexpected listing: %v %v %v", items, next, err)
	}
	if items[0].Kind != "actividad" || items[0].StartDate != nil || items[0].EndDate != nil || items[0].Category != "visita" {
		t.Fatalf("permanent activity has incorrect dates/category: %+v", items[0])
	}
	if items[1].Kind != "evento" || items[1].StartDate == nil || *items[1].StartDate != "2026-12-09" ||
		items[1].EndDate == nil || *items[1].EndDate != "2027-01-11" || items[1].Category != "concierto" {
		t.Fatalf("date range not parsed: %+v", items[1])
	}
	detail := []byte(`<main><h1>Museo de prueba</h1><div class="field--name-field-tipo-actividad">Museo</div>
	<div class="field--name-field-horario2-actividad">Martes a sábado: 10:00 a 14:00</div>
	<div class="field--name-field-precio2-actividad"><div class="field__item">Gratuito</div></div></main>`)
	if err := enrichCLMItem(detail, &items[0]); err != nil || items[0].Schedule != "Martes a sábado: 10:00 a 14:00" || items[0].Price != "Gratuito" || !items[0].DetailsKnown {
		t.Fatalf("detail not parsed: %+v %v", items[0], err)
	}
	if clmCategory("Escape room de prueba", "", "actividad") != "escape" || clmCategory("Senderismo de prueba", "", "actividad") != "senderismo" {
		t.Fatal("flexible categories were not recognized")
	}
}

func TestLiveCLM(t *testing.T) {
	if os.Getenv("RADAR_TEST_LIVE_AGENDA") == "" {
		t.Skip("live agenda check not requested")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 15 * time.Second}
	for path, province := range clmProvinces {
		t.Run(province, func(t *testing.T) {
			base, _ := url.Parse("https://" + clmHost + path)
			body, err := municipalFetch(ctx, client, base.String())
			if err != nil {
				t.Fatal(err)
			}
			items, _, err := parseCLMListing(body, base, province)
			if err != nil || len(items) == 0 {
				t.Fatalf("no usable plans: %v", err)
			}
			t.Logf("%s: %d recognizable plans on first page", province, len(items))
			for _, item := range items {
				if item.Kind != "actividad" {
					continue
				}
				body, err := municipalFetch(ctx, client, item.URL)
				if err != nil {
					t.Fatal(err)
				}
				if err := enrichCLMItem(body, &item); err != nil {
					t.Fatal(err)
				}
				t.Logf("permanent detail checked: schedule=%t price=%t", item.Schedule != "", item.Price != "")
				break
			}
		})
	}
}
