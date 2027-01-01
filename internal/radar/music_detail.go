package radar

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/net/html"
)

type musicDetail struct {
	Category, Price, Poster, Ticket, Lineup string
}

func nextElement(n *html.Node) *html.Node {
	for n = n.NextSibling; n != nil; n = n.NextSibling {
		if n.Type == html.ElementNode {
			return n
		}
	}
	return nil
}

func detailLabel(s string) string {
	return strings.TrimSpace(strings.TrimSuffix(strings.ToLower(s), ":"))
}

func lineupLabel(s string) bool {
	switch detailLabel(s) {
	case "cartel", "artistas", "artistas confirmados", "artistas anunciados", "intérpretes", "interpretes", "line-up", "lineup", "line up":
		return true
	}
	return false
}

// Only extract fields explicitly published in the event article. A poster URL
// is a link to the original source, not a local copy. Never infer prices or artists.
func parseMusicDetail(r io.Reader, base *url.URL) (musicDetail, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxFeedBytes+1))
	if err != nil {
		return musicDetail{}, err
	}
	if len(data) > maxFeedBytes {
		return musicDetail{}, errors.New("event detail exceeds size limit")
	}
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return musicDetail{}, err
	}
	content := descendants(doc, func(n *html.Node) bool { return attr(n, "id") == "block-wingsuit-content" })
	if len(content) == 0 {
		return musicDetail{}, errors.New("event detail not recognized")
	}
	articles := descendants(content[0], func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "article" })
	if len(articles) == 0 {
		return musicDetail{}, errors.New("event article not found")
	}
	article := articles[0]
	var result musicDetail
	for _, a := range descendants(article, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "a" }) {
		u, err := url.Parse(CanonicalURL(base, attr(a, "href")))
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			continue
		}
		label := detailLabel(nodeText(a))
		if u.Host == base.Host {
			switch strings.TrimSuffix(u.Path, "/") {
			case agendaPath + "actividades/festivales-de-musica":
				result.Category = "festival"
			case agendaPath + "actividades/conciertos":
				if result.Category != "festival" {
					result.Category = "concierto"
				}
			}
		}
		if result.Ticket == "" && (label == "entradas" || strings.Contains(label, "comprar entradas") || label == "venta de entradas" || strings.Contains(label, "reservar su entrada") || strings.Contains(label, "reservar entrada")) {
			result.Ticket = u.String()
		}
	}
	for _, img := range descendants(article, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "img" }) {
		u, err := url.Parse(CanonicalURL(base, attr(img, "src")))
		if err == nil && u.Scheme == "https" && u.Host == base.Host && strings.HasPrefix(u.Path, agendaPath+"sites/default/files/") && strings.Contains(u.Path, "/header_activity") {
			result.Poster = u.String()
			break
		}
	}
	for _, n := range descendants(article, func(n *html.Node) bool {
		return n.Type == html.ElementNode && (n.Data == "p" || n.Data == "h2" || n.Data == "h3" || n.Data == "h4" || n.Data == "strong" || n.Data == "b")
	}) {
		value := nodeText(n)
		label := detailLabel(value)
		if result.Category == "concierto" && n.Data == "p" &&
			(strings.HasPrefix(label, "el festival ") || strings.HasPrefix(label, "este festival ") || strings.HasPrefix(label, "festival de música ")) {
			result.Category = "festival"
		}
		if result.Price == "" {
			if label == "precio" {
				sibling := nextElement(n)
				if sibling == nil && n.Parent != nil && (n.Data == "strong" || n.Data == "b") {
					sibling = nextElement(n.Parent)
				}
				if sibling != nil && (sibling.Data == "p" || sibling.Data == "span" || sibling.Data == "div") {
					result.Price = plainText(nodeText(sibling), 240)
				}
			} else if label == "gratuita" || label == "gratuito" || label == "entrada gratuita" || label == "acceso gratuito" {
				result.Price = value
			} else if before, after, ok := strings.Cut(value, ":"); ok && detailLabel(before) == "precio" {
				result.Price = plainText(after, 240)
			}
		}
		if result.Lineup != "" {
			continue
		}
		if before, after, ok := strings.Cut(value, ":"); ok && lineupLabel(before) && strings.TrimSpace(after) != "" {
			result.Lineup = plainText(after, 800)
		} else if lineupLabel(value) {
			sibling := nextElement(n)
			if sibling == nil && n.Parent != nil && (n.Data == "strong" || n.Data == "b") {
				sibling = nextElement(n.Parent)
			}
			if sibling != nil && (sibling.Data == "ul" || sibling.Data == "ol") {
				var names []string
				for _, li := range descendants(sibling, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "li" }) {
					if name := plainText(nodeText(li), 100); name != "" {
						names = append(names, name)
					}
					if len(names) == 20 {
						break
					}
				}
				result.Lineup = plainText(strings.Join(names, " · "), 800)
			}
		}
	}
	// Avoid presenting announcements about a future lineup as artist names.
	for _, phrase := range []string{"próximamente", "muy pronto", "por confirmar", "por anunciar", "pendiente", "se anunciar"} {
		if strings.Contains(strings.ToLower(result.Lineup), phrase) {
			result.Lineup = ""
		}
	}
	return result, nil
}

func fetchMusicDetail(ctx context.Context, client *http.Client, raw string) (musicDetail, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != "www.juntadeandalucia.es" || u.User != nil || !strings.HasPrefix(u.Path, agendaPath+"evento/") {
		return musicDetail{}, errors.New("invalid official event URL")
	}
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return musicDetail{}, err
	}
	req.Header.Set("User-Agent", "PlanToGo-Radar/0.3 (+https://github.com/WolcenOn/PlanToGo)")
	req.Header.Set("Accept", "text/html")
	resp, err := client.Do(req)
	if err != nil {
		return musicDetail{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return musicDetail{}, fmt.Errorf("event detail returned HTTP %d", resp.StatusCode)
	}
	return parseMusicDetail(resp.Body, u)
}

// Bounded, incremental enrichment under the refresh lock, even on ticks
// with no due listing sources. Failed details retain their previous facts.
func enrichMusic(ctx context.Context, conn *pgxpool.Conn, client *http.Client, logger *slog.Logger) error {
	rows, err := conn.Query(ctx, `SELECT i.url FROM radar_items i JOIN radar_sources s ON s.id=i.source_id
		WHERE s.enabled AND s.adapter='agenda' AND i.kind='evento'
		AND i.url LIKE 'https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/evento/%'
		AND i.category IN ('concierto','festival','flamenco','espectaculo','teatro','cine')
		AND i.title NOT ILIKE 'programación de actividades%'
		AND COALESCE(i.event_end,i.event_start) >= (now() AT TIME ZONE 'Europe/Madrid')::date
		AND i.last_seen_at >= now()-INTERVAL '7 days'
		AND (i.details_attempted_at IS NULL OR i.details_attempted_at < now()-INTERVAL '2 hours')
		AND (i.details_checked_at IS NULL OR i.details_checked_at < now()-INTERVAL '24 hours')
		ORDER BY i.details_attempted_at NULLS FIRST, CASE i.category WHEN 'cine' THEN 0 WHEN 'festival' THEN 1 WHEN 'concierto' THEN 2 ELSE 3 END, i.event_start LIMIT 12`)
	if err != nil {
		return err
	}
	var urls []string
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			rows.Close()
			return err
		}
		urls = append(urls, u)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	budget, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	for _, u := range urls {
		if budget.Err() != nil {
			break
		}
		if _, err := conn.Exec(ctx, "UPDATE radar_items SET details_attempted_at=now() WHERE url=$1", u); err != nil {
			return err
		}
		detail, err := fetchMusicDetail(budget, client, u)
		if err != nil {
			logger.Warn("radar event detail failed", "url", u, "error", err)
		} else {
			if _, err := conn.Exec(ctx, `UPDATE radar_items SET
				category=CASE WHEN $2='' OR category='cine' OR (category='festival' AND $2='concierto') THEN category ELSE $2 END,
				price_text=$3, poster_url=$4, ticket_url=$5, lineup_text=$6, details_checked_at=now() WHERE url=$1`, u, detail.Category, detail.Price, detail.Poster, detail.Ticket, detail.Lineup); err != nil {
				return err
			}
		}
		select {
		case <-budget.Done():
			return nil
		case <-time.After(500 * time.Millisecond):
		}
	}
	return nil
}
