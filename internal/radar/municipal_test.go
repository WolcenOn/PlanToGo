package radar

import (
	"context"
	"net/url"
	"os"
	"testing"
)

func TestCadizMunicipal(t *testing.T) {
	base, _ := url.Parse(cadizAgendaURL)
	listHTML := `<table><tr><td><div class="views-field-title"><a href="evento/orquesta">Orquesta</a></div><div class="views-field-field-horario">Horario: 20:30 h.</div></td></tr></table><a title="Ir a la página siguiente">siguiente</a>`
	list, more, err := parseCadizListings([]byte(listHTML), base)
	if err != nil || len(list) != 1 || !more || list[0].Schedule != "20:30 h." {
		t.Fatalf("unexpected listing: %+v %v %v", list, more, err)
	}
	detailHTML := `<article class="node-evento"><span property="dc:title" content="Orquesta invitada"></span><div class="field-name-field-categor-a"><div class="field-item">conciertos</div></div><div class="field-name-field-fecha-de-evento"><div class="field-item">05/03/2027 hasta 06/03/2027</div></div><div class="field-name-field-direccion"><div class="field-item">Gran Teatro Falla</div></div><div class="field-name-field-precio"><div class="field-item">15 €</div></div><div class="field-name-field-imagen"><img src="/sites/default/files/eventos/cartel.jpg"></div><a href="https://www.bacantix.com/aytocadiz">Entradas</a></article>`
	item, ok, err := parseCadizDetail([]byte(detailHTML), base, list[0])
	if err != nil || !ok || item.Title != "Orquesta invitada" || item.Category != "concierto" ||
		item.StartDate == nil || *item.StartDate != "2027-03-05" || *item.EndDate != "2027-03-06" ||
		item.Venue != "Gran Teatro Falla" || item.Price != "15 €" || item.Poster == "" || item.Ticket == "" ||
		item.Province != "Cádiz" || !item.DetailsKnown {
		t.Fatalf("unexpected municipal event: %+v %v %v", item, ok, err)
	}
}

func TestMadridMunicipal(t *testing.T) {
	input := `TITULO;FECHA;FECHA-FIN;NOMBRE-INSTALACION;CONTENT-URL;TIPO;GRATUITO;HORA;PRECIO;DIAS-SEMANA;DIAS-EXCLUIDOS
Concierto de prueba;2027-01-02 00:00:00;2027-01-02;Centro cultural;https://www.madrid.es/evento?a=1;Conciertos;1;20:00;;;
Sin recinto;2027-01-02;2027-01-02;;https://www.madrid.es/evento?a=2;Conciertos;1;20:00;;;
Curso administrativo;2027-01-02;2027-01-02;Centro cultural;https://www.madrid.es/evento?a=3;Cursos;1;20:00;;;
Concierto repetido;2027-01-02;2027-01-04;Centro cultural;https://www.madrid.es/evento?a=4;Conciertos;1;20:00;;Lunes;03/01/2027
`
	items, err := parseMadridCSV([]byte(input))
	if err != nil || len(items) != 1 || items[0].Category != "concierto" ||
		items[0].StartDate == nil || *items[0].StartDate != "2027-01-02" ||
		items[0].Price != "Entrada gratuita" || items[0].Province != "Madrid" ||
		items[0].Venue != "Centro cultural" || items[0].Schedule != "20:00" {
		t.Fatalf("unexpected Madrid items: %+v %v", items, err)
	}
}

func TestLiveMunicipalSources(t *testing.T) {
	if os.Getenv("RADAR_TEST_LIVE_AGENDA") != "1" {
		t.Skip("live official agenda check not requested")
	}
	client := newFeedClient()
	defer client.CloseIdleConnections()
	t.Run("Cadiz", func(t *testing.T) {
		base, _ := url.Parse(cadizAgendaURL)
		data, err := municipalFetch(context.Background(), client, cadizAgendaURL)
		if err != nil {
			t.Fatal(err)
		}
		list, _, err := parseCadizListings(data, base)
		if err != nil || len(list) == 0 {
			t.Fatalf("Cádiz listing: %d %v", len(list), err)
		}
		data, err = municipalFetch(context.Background(), client, list[0].URL)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = parseCadizDetail(data, base, list[0])
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("Cádiz listing: %d published links; first detail recognized", len(list))
	})
	t.Run("Madrid", func(t *testing.T) {
		result, err := fetchMadrid(context.Background(), client, Source{FeedURL: madridAgendaURL})
		if err != nil || len(result.items) == 0 {
			t.Fatalf("Madrid CSV: %d %v", len(result.items), err)
		}
		t.Logf("Madrid CSV: %d dated leisure records", len(result.items))
	})
}
