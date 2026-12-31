package radar

import (
	"net/url"
	"strings"
	"testing"
)

func TestParseMusicDetail(t *testing.T) {
	base, _ := url.Parse("https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/evento/prueba")
	doc := `<main><div id="block-wingsuit-content"><article>
<a href="/aaiicc/agendaculturaldeandalucia/actividades/festivales-de-musica">Festivales</a>
<img src="/aaiicc/agendaculturaldeandalucia/sites/default/files/styles/header_activity_ext_2xl/public/cartel.jpg.webp?itok=a">
<div><p>Precio</p><p>Desde 27,57 €</p></div>
<a href="https://entradas.example.org/festival">Enlace para comprar entradas</a>
<p><strong>Artistas confirmados</strong></p><ul><li>Artista A</li><li>Artista B</li></ul>
</article></div></main>`
	got, err := parseMusicDetail(strings.NewReader(doc), base)
	if err != nil || got.Category != "festival" || got.Price != "Desde 27,57 €" ||
		got.Lineup != "Artista A · Artista B" || got.Ticket != "https://entradas.example.org/festival" ||
		got.Poster != "https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/sites/default/files/styles/header_activity_ext_2xl/public/cartel.jpg.webp?itok=a" {
		t.Fatalf("unexpected details: %+v, %v", got, err)
	}
}

func TestParseMusicDetailMissing(t *testing.T) {
	base, _ := url.Parse("https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/evento/prueba")
	doc := `<main><div id="block-wingsuit-content"><article>
<p>Precio aún no anunciado. Cartel en breve.</p><p>Cartel: Muy pronto</p>
<img src="https://example.org/other.jpg"><a href="javascript:alert(1)">Comprar entradas</a>
</article></div></main>`
	got, err := parseMusicDetail(strings.NewReader(doc), base)
	if err != nil || got.Price != "" || got.Lineup != "" || got.Poster != "" || got.Ticket != "" {
		t.Fatalf("missing facts must not be invented: %+v, %v", got, err)
	}
	if _, err := parseMusicDetail(strings.NewReader("<html>error</html>"), base); err == nil {
		t.Fatal("invalid detail should fail")
	}
}

func TestMusicAgendaTopic(t *testing.T) {
	base, _ := url.Parse("https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades/conciertos")
	fixture := strings.ReplaceAll(agendaFixture, "Concierto &amp; amigos", "Artista A")
	fixture = strings.ReplaceAll(fixture, "Concierto sinfónico", "Artista A")
	items, _, err := parseAgenda(strings.NewReader(fixture), base, "concierto")
	if err != nil || len(items) != 1 || items[0].Category != "concierto" || items[0].Province != "Sevilla" {
		t.Fatalf("unexpected music catalogue: %+v, %v", items, err)
	}
	if items, _, err := parseAgenda(strings.NewReader("<html>No hay resultados.</html>"), base, "festival"); err != nil || len(items) != 0 {
		t.Fatalf("valid empty listing: %v, %v", items, err)
	}
}
