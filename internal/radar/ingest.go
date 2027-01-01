package radar

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Source struct {
	ID                    string
	Name                  string
	FeedURL               string
	Kind                  string
	RequiresCulturalMatch bool
	ETag                  string
	LastModified          string
	Adapter               string
	EventTopic            string
}

type feedResult struct {
	items            []Item
	etag             string
	lastModified     string
	unchanged        bool
	completeSnapshot bool
	sourceUpdatedAt  *time.Time
	attribution      string
}

func fetchFeed(ctx context.Context, client *http.Client, source Source) (feedResult, error) {
	u, err := url.Parse(source.FeedURL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return feedResult{}, errors.New("invalid or non-HTTPS feed URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source.FeedURL, nil)
	if err != nil {
		return feedResult{}, err
	}
	req.Header.Set("User-Agent", "PlanToGo-Radar/0.1 (+https://github.com/WolcenOn/PlanToGo)")
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml, text/xml;q=0.9, */*;q=0.1")
	if source.ETag != "" {
		req.Header.Set("If-None-Match", source.ETag)
	}
	if source.LastModified != "" {
		req.Header.Set("If-Modified-Since", source.LastModified)
	}
	resp, err := client.Do(req)
	if err != nil {
		return feedResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		return feedResult{unchanged: true}, nil
	}
	if resp.StatusCode != http.StatusOK {
		return feedResult{}, fmt.Errorf("feed returned HTTP %d", resp.StatusCode)
	}
	items, err := parseFeed(resp.Body, resp.Request.URL)
	if err != nil {
		return feedResult{}, err
	}
	return feedResult{
		items:        items,
		etag:         resp.Header.Get("ETag"),
		lastModified: resp.Header.Get("Last-Modified"),
	}, nil
}

// Run executes one bounded refresh. A database advisory lock prevents overlapping runs.
// Only administrator-configured feeds are read; end users cannot supply arbitrary URLs.
func Run(ctx context.Context, db *pgxpool.Pool, logger *slog.Logger) error {
	return run(ctx, db, logger, 0, "")
}

// RunSource forces a single enabled, administrator-configured source to refresh.
// This shares the scheduler lock, bypasses the normal interval and avoids unrelated feeds.
func RunSource(ctx context.Context, db *pgxpool.Pool, logger *slog.Logger, sourceID string) error {
	sourceID = strings.TrimSpace(sourceID)
	if sourceID == "" {
		return errors.New("radar source ID is required")
	}
	return run(ctx, db, logger, 0, sourceID)
}

// RefreshDue refreshes only enabled sources that have not been attempted recently.
// The due check takes place under the same advisory lock as manual refreshes.
func RefreshDue(ctx context.Context, db *pgxpool.Pool, logger *slog.Logger, interval time.Duration) error {
	if interval < time.Hour {
		return errors.New("radar refresh interval must be at least one hour")
	}
	return run(ctx, db, logger, interval, "")
}

func run(ctx context.Context, db *pgxpool.Pool, logger *slog.Logger, interval time.Duration, sourceID string) error {
	conn, err := db.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	var locked bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(738291, 1)").Scan(&locked); err != nil {
		return err
	}
	if !locked {
		if sourceID != "" {
			return errors.New("radar refresh already running; retry after it finishes")
		}
		logger.Info("radar refresh already running")
		return nil
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var released bool
		if err := conn.QueryRow(unlockCtx, "SELECT pg_advisory_unlock(738291, 1)").Scan(&released); err != nil || !released {
			_ = conn.Conn().Close(unlockCtx)
		}
	}()

	client := newFeedClient()
	defer client.CloseIdleConnections()
	if sourceID == "" {
		if err := enrichMusic(ctx, conn, client, logger); err != nil {
			logger.Warn("radar music details refresh failed", "error", err)
		}
	}

	rows, err := conn.Query(ctx, `SELECT id, name, feed_url, kind, requires_cultural_match, etag, last_modified, adapter, event_topic
		FROM radar_sources WHERE enabled AND kind='evento' AND ($3::text='' OR id=$3) AND (adapter<>'filmagenda' OR $2::boolean) AND ($1::double precision = 0 OR last_attempt_at IS NULL
		OR last_attempt_at <= now() - GREATEST($1::double precision * INTERVAL '1 second', CASE WHEN adapter='osmcinema' THEN INTERVAL '72 hours' WHEN adapter IN ('cadiztourism','cinemadirectory','cinemalinks','huelvateatros') THEN INTERVAL '24 hours' WHEN id='agenda-filmoteca' THEN INTERVAL '12 hours' WHEN adapter IN ('clm','catalunya','kulturklik') THEN INTERVAL '12 hours' ELSE INTERVAL '0 seconds' END))
		ORDER BY last_attempt_at NULLS FIRST, CASE WHEN adapter IN ('cadiz','madrid','cadiztourism','clm','catalunya','kulturklik','cinemadirectory','cinemalinks','filmagenda') THEN 0 WHEN event_topic IN ('festival','concierto') THEN 1 WHEN event_topic IN ('espectaculos','fiesta','exposicion') THEN 2 WHEN event_topic='cine' THEN 3 ELSE 4 END, id`, interval.Seconds(), FilmAgendaConfigured(), sourceID)
	if err != nil {
		return err
	}
	var sources []Source
	for rows.Next() {
		var s Source
		if err := rows.Scan(&s.ID, &s.Name, &s.FeedURL, &s.Kind, &s.RequiresCulturalMatch, &s.ETag, &s.LastModified, &s.Adapter, &s.EventTopic); err != nil {
			rows.Close()
			return err
		}
		sources = append(sources, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(sources) == 0 {
		if sourceID != "" {
			return errors.New("requested radar source is missing, disabled or not configured")
		}
		if interval > 0 {
			return nil
		}
		return errors.New("no enabled radar sources")
	}
	failures := 0
	for _, source := range sources {
		if err := ctx.Err(); err != nil {
			return err
		}
		num, err := syncSource(ctx, conn, client, source)
		if err != nil {
			failures++
			logger.Warn("radar source failed", "source", source.ID, "error", err)
			_, markErr := conn.Exec(ctx, "UPDATE radar_sources SET last_attempt_at=now(), last_error=$2 WHERE id=$1", source.ID, plainText(err.Error(), 500))
			if markErr != nil {
				logger.Error("could not save source failure", "error", markErr)
			}
			continue
		}
		logger.Info("radar source refreshed", "source", source.ID, "accepted", num)
	}
	logger.Info("radar refresh finished", "sources", len(sources), "failures", failures)
	if failures > 0 {
		return fmt.Errorf("%d of %d radar sources failed; successful sources were saved", failures, len(sources))
	}
	return nil
}

func syncSource(ctx context.Context, conn *pgxpool.Conn, client *http.Client, source Source) (int, error) {
	var result feedResult
	var err error
	switch source.Adapter {
	case "agenda":
		result, err = fetchAgenda(ctx, client, source)
	case "cadiz":
		result, err = fetchCadiz(ctx, client, source)
	case "madrid":
		result, err = fetchMadrid(ctx, client, source)
	case "cadiztourism":
		result, err = fetchCadizTourism(ctx, client, source)
	case "clm":
		result, err = fetchCLMAgenda(ctx, client, source)
	case "catalunya":
		result, err = fetchCatalunya(ctx, client, source)
	case "kulturklik":
		result, err = fetchKulturklik(ctx, client, source)
	case "cinemadirectory":
		result, err = fetchCinemaDirectory(ctx, client, source)
	case "cinemalinks":
		result = cinemaOfficialLinks()
	case "osmcinema":
		result, err = fetchOSMCinemas(ctx, client, source)
	case "huelvateatros":
		result, err = fetchHuelvaTheatres(ctx, client, source)
	case "filmagenda":
		result, err = fetchFilmAgenda(ctx, client, source)
	default:
		result, err = fetchFeed(ctx, client, source)
	}
	if err != nil {
		return 0, err
	}
	if result.unchanged {
		if source.Adapter == "filmagenda" {
			if _, err := conn.Exec(ctx, "UPDATE radar_items SET last_seen_at=now() WHERE source_id=$1 AND NOT withdrawn AND event_showtime>now()", source.ID); err != nil {
				return 0, err
			}
		}
		_, err := conn.Exec(ctx, "UPDATE radar_sources SET last_attempt_at=now(), last_success_at=now(), last_error=NULL WHERE id=$1", source.ID)
		return 0, err
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if result.completeSnapshot {
		if _, err := tx.Exec(ctx, "UPDATE radar_items SET withdrawn=true WHERE source_id=$1 AND NOT withdrawn", source.ID); err != nil {
			return 0, err
		}
	}
	count := 0
	for _, item := range result.items {
		if source.RequiresCulturalMatch && !culturalMatch(item.Title) {
			continue
		}
		kind := source.Kind
		if (source.Adapter == "clm" || source.Adapter == "catalunya" || source.Adapter == "cinemadirectory" || source.Adapter == "cinemalinks" || source.Adapter == "osmcinema") && item.Kind == "actividad" {
			kind = "actividad"
		}
		if kind == "normativa" && (strings.Contains(strings.ToLower(item.Title), "subvenciones") || strings.Contains(strings.ToLower(item.Title), "convocatoria")) {
			kind = "convocatoria"
		}
		tag, err := tx.Exec(ctx, `INSERT INTO radar_items (source_id, url, title, summary, kind, published_at, event_start, event_end, category, venue, schedule, event_province, price_text, poster_url, ticket_url, lineup_text, details_checked_at, event_municipality, website_url, event_showtime)
			VALUES ($1,$2,$3,$4,$5,$6,$7::text::date,$8::text::date,$9,$10,$11,$12,$13,$14,$15,$16,CASE WHEN $17::boolean THEN now() END,$18,$19,$20)
			ON CONFLICT (url) DO UPDATE SET
				withdrawn=false, source_id=CASE WHEN EXCLUDED.source_id='agenda-filmoteca' AND radar_items.source_id LIKE 'agenda-%' THEN EXCLUDED.source_id
					WHEN EXCLUDED.source_id LIKE 'agenda-cine-%' AND radar_items.source_id LIKE 'agenda-%' AND (radar_items.source_id<>'agenda-filmoteca' OR radar_items.withdrawn) AND EXCLUDED.event_showtime IS NOT NULL THEN EXCLUDED.source_id
					ELSE radar_items.source_id END, title=CASE WHEN EXCLUDED.source_id LIKE 'clm-%' AND EXCLUDED.details_checked_at IS NULL AND radar_items.details_checked_at IS NOT NULL AND radar_items.kind=EXCLUDED.kind THEN radar_items.title ELSE EXCLUDED.title END, summary=EXCLUDED.summary, kind=EXCLUDED.kind,
				published_at=COALESCE(EXCLUDED.published_at, radar_items.published_at), last_seen_at=now(),
				event_start=EXCLUDED.event_start, event_end=EXCLUDED.event_end,
				category=CASE WHEN EXCLUDED.event_showtime IS NOT NULL AND EXCLUDED.category='cine' THEN 'cine'
					WHEN EXCLUDED.details_checked_at IS NOT NULL THEN EXCLUDED.category
					WHEN EXCLUDED.source_id LIKE 'clm-%' AND radar_items.details_checked_at IS NOT NULL AND radar_items.kind=EXCLUDED.kind THEN radar_items.category
					WHEN radar_items.details_checked_at IS NOT NULL AND radar_items.category IN ('concierto','festival') THEN radar_items.category
					WHEN radar_items.category='festival' AND EXCLUDED.category='concierto' THEN radar_items.category
					WHEN radar_items.category IN ('concierto','festival') AND EXCLUDED.category='espectaculo' THEN radar_items.category ELSE EXCLUDED.category END,
				event_province=COALESCE(NULLIF(EXCLUDED.event_province,''), NULLIF(radar_items.event_province,''), (SELECT province FROM radar_sources WHERE id=EXCLUDED.source_id), ''),
				venue=EXCLUDED.venue, schedule=CASE WHEN EXCLUDED.source_id LIKE 'clm-%' AND EXCLUDED.details_checked_at IS NULL AND radar_items.details_checked_at IS NOT NULL AND radar_items.kind=EXCLUDED.kind THEN radar_items.schedule ELSE EXCLUDED.schedule END,
				event_municipality=COALESCE(NULLIF(EXCLUDED.event_municipality,''),radar_items.event_municipality),
				price_text=CASE WHEN EXCLUDED.details_checked_at IS NOT NULL THEN EXCLUDED.price_text ELSE radar_items.price_text END,
				poster_url=CASE WHEN EXCLUDED.details_checked_at IS NOT NULL THEN EXCLUDED.poster_url ELSE radar_items.poster_url END,
				ticket_url=CASE WHEN EXCLUDED.details_checked_at IS NOT NULL THEN EXCLUDED.ticket_url ELSE radar_items.ticket_url END,
				website_url=EXCLUDED.website_url, event_showtime=EXCLUDED.event_showtime,
				lineup_text=CASE WHEN EXCLUDED.details_checked_at IS NOT NULL THEN EXCLUDED.lineup_text ELSE radar_items.lineup_text END,
				details_checked_at=CASE WHEN radar_items.kind<>EXCLUDED.kind THEN EXCLUDED.details_checked_at ELSE COALESCE(EXCLUDED.details_checked_at,radar_items.details_checked_at) END
			WHERE radar_items.source_id=EXCLUDED.source_id OR EXCLUDED.source_id IN ('agenda-musica-conciertos','agenda-musica-festivales')
				OR (radar_items.source_id IN ('agenda-musica-conciertos','agenda-musica-festivales') AND radar_items.event_province='')
				OR (EXCLUDED.source_id='agenda-filmoteca' AND radar_items.source_id LIKE 'agenda-%')
				OR (EXCLUDED.source_id LIKE 'agenda-cine-%' AND EXCLUDED.event_showtime IS NOT NULL AND radar_items.source_id LIKE 'agenda-%' AND (radar_items.source_id<>'agenda-filmoteca' OR radar_items.withdrawn))`, source.ID, item.URL, item.Title, item.Summary, kind, item.PublishedAt, item.StartDate, item.EndDate, item.Category, item.Venue, item.Schedule, item.Province, item.Price, item.Poster, item.Ticket, item.Lineup, item.DetailsKnown, item.Municipality, item.Website, item.Showtime)
		if err != nil {
			return 0, err
		}
		count += int(tag.RowsAffected())
	}
	_, err = tx.Exec(ctx, `UPDATE radar_sources SET etag=$2, last_modified=$3,
		last_attempt_at=now(), last_success_at=now(), last_error=NULL, source_updated_at=COALESCE($4,source_updated_at), source_attribution=CASE WHEN $5::text<>'' THEN $5 ELSE source_attribution END WHERE id=$1`,
		source.ID, result.etag, result.lastModified, result.sourceUpdatedAt, result.attribution)
	if err != nil {
		return 0, err
	}
	return count, tx.Commit(ctx)
}
