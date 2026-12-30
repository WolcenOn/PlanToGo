package radar

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestRSSAndDeduplication(t *testing.T) {
	base, _ := url.Parse("https://example.org/feed")
	feed := `<rss version="2.0"><channel>
		<item><title>Música &amp; cine</title><link>https://EXAMPLE.org/event?utm_source=feed&amp;id=7#top</link><description><![CDATA[<p>Una actividad cultural.</p>]]></description><pubDate>Mon, 28 Dec 2026 10:00:00 +0100</pubDate></item>
		<item><title>Duplicado</title><link>https://example.org/event?id=7</link></item>
		<item><title>URL insegura</title><link>javascript:alert(1)</link></item>
	</channel></rss>`
	items, err := parseFeed(strings.NewReader(feed), base)
	if err != nil || len(items) != 1 {
		t.Fatalf("want one valid item, got %v, %v", items, err)
	}
	got := items[0]
	if got.URL != "https://example.org/event?id=7" || got.Title != "Música & cine" || got.Summary != "Una actividad cultural." {
		t.Fatalf("unexpected normalized item: %+v", got)
	}
	if got.PublishedAt == nil || !got.PublishedAt.Equal(time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected publication date: %v", got.PublishedAt)
	}
}

func TestAtomDoesNotInventDate(t *testing.T) {
	base, _ := url.Parse("https://example.org/feed")
	feed := `<feed xmlns="http://www.w3.org/2005/Atom"><entry>
		<title>Exposición</title><link rel="self" href="/entry"/><link rel="alternate" href="/exposicion"/>
		<summary type="html">&lt;b&gt;Arte&lt;/b&gt;</summary><updated>2026-12-29T10:00:00Z</updated>
	</entry></feed>`
	items, err := parseFeed(strings.NewReader(feed), base)
	if err != nil || len(items) != 1 || items[0].URL != "https://example.org/exposicion" || items[0].Summary != "Arte" || items[0].PublishedAt != nil {
		t.Fatalf("unexpected Atom result: %+v, %v", items, err)
	}
}

func TestRejectInvalidAndOversizedFeed(t *testing.T) {
	base, _ := url.Parse("https://example.org/feed")
	for _, feed := range []string{"<html/>", "<rss>", strings.Repeat("x", maxFeedBytes+1)} {
		if _, err := parseFeed(strings.NewReader(feed), base); err == nil {
			t.Fatal("expected invalid feed to fail")
		}
	}
}

func TestCulturalMatch(t *testing.T) {
	if !culturalMatch("Becas para artes escénicas") || !culturalMatch("Premios de música") {
		t.Fatal("culture title should match")
	}
	if culturalMatch("Obras en carreteras y hospitales") || culturalMatch("Resolución de la Consejería de Agricultura sobre infraestructuras del agua") {
		t.Fatal("unrelated title must not match")
	}
}

func TestLatin1RSS(t *testing.T) {
	base, _ := url.Parse("https://example.org/feed")
	feed := "<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><rss><channel><item><title>M\xfasica</title><link>https://example.org/1</link></item></channel></rss>"
	items, err := parseFeed(strings.NewReader(feed), base)
	if err != nil || len(items) != 1 || items[0].Title != "Música" {
		t.Fatalf("unexpected Latin-1 result: %+v, %v", items, err)
	}
}
