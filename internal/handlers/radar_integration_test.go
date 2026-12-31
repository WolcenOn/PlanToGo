package handlers

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/WolcenOn/PlanToGo/internal/database"
	"github.com/WolcenOn/PlanToGo/internal/radar"
)

func TestRadarExcludesArticlesIntegration(t *testing.T) {
	dsn := os.Getenv("RADAR_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("RADAR_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	db, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, "../../migrations"); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `INSERT INTO radar_items (source_id, url, title, summary, kind, published_at) VALUES
		('cadiz-arte','https://example.org/radar-ci-test','Exposición de pintura','Una muestra artística','noticia',now())
		ON CONFLICT (url) DO NOTHING`)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Exec(ctx, "DELETE FROM radar_items WHERE url='https://example.org/radar-ci-test'")
	router := NewRadarRouter(db, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/radar/items?q=pintura&region=Andaluc%C3%ADa&kind=noticia", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("search status %d: %s", rec.Code, rec.Body.String())
	}
	var response struct {
		Items   []radarItemResponse `json:"items"`
		Version int                 `json:"catalogue_version"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || len(response.Items) != 0 || response.Version != 3 {
		t.Fatalf("articles must not appear in the leisure catalogue: %v, %s", err, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/radar/items?q=pintura", nil))
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &response) != nil || len(response.Items) != 0 {
		t.Fatalf("default catalogue must exclude articles: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/radar/sources", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("sources status %d: %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/radar/items?limit=1000", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid limit status %d", rec.Code)
	}
}

func TestRadarRefreshDueIntegration(t *testing.T) {
	dsn := os.Getenv("RADAR_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("RADAR_TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, "../../migrations"); err != nil {
		t.Fatal(err)
	}
	// The integration DB is disposable. Mark existing sources recently attempted
	// so the test never contacts public feeds.
	if _, err := db.Exec(ctx, "UPDATE radar_sources SET last_attempt_at=now()"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO radar_sources (id, name, feed_url, region, kind)
		VALUES ('radar-scheduler-ci', 'Scheduler CI', 'http://example.invalid/feed', 'Andalucía', 'evento')`); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(context.Background(), "DELETE FROM radar_sources WHERE id='radar-scheduler-ci'")
	// The deliberately non-HTTPS source is rejected locally, without network IO.
	if err := radar.RefreshDue(ctx, db, slog.Default(), 6*time.Hour); err == nil {
		t.Fatal("expected first due attempt to report a source failure")
	}
	var attempted bool
	if err := db.QueryRow(ctx, "SELECT last_attempt_at IS NOT NULL AND last_error IS NOT NULL FROM radar_sources WHERE id='radar-scheduler-ci'").Scan(&attempted); err != nil || !attempted {
		t.Fatalf("expected failure to be recorded: attempted=%v err=%v", attempted, err)
	}
	if err := radar.RefreshDue(ctx, db, slog.Default(), 6*time.Hour); err != nil {
		t.Fatalf("recent attempts should be skipped after restart: %v", err)
	}
}

func TestRadarUpcomingEventsIntegration(t *testing.T) {
	dsn := os.Getenv("RADAR_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("RADAR_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	db, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, "../../migrations"); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `INSERT INTO radar_items (source_id, url, title, kind, event_start, event_end, category, venue)
		VALUES ('agenda-espectaculos-sevilla','https://example.org/radar-ci-upcoming','Concierto de prueba','evento',CURRENT_DATE+2,CURRENT_DATE+2,'concierto','Teatro de prueba'),
		('agenda-espectaculos-sevilla','https://example.org/radar-ci-expired','Concierto pasado','evento',CURRENT_DATE-3,CURRENT_DATE-2,'concierto','Teatro de prueba'),
		('agenda-espectaculos-sevilla','https://example.org/radar-ci-undated','Concierto sin fecha','evento',NULL,NULL,'concierto','Teatro de prueba'),
		('agenda-espectaculos-sevilla','https://example.org/radar-ci-no-venue','Concierto sin recinto','evento',CURRENT_DATE+2,CURRENT_DATE+2,'concierto','')
		ON CONFLICT (url) DO NOTHING`)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Exec(ctx, "DELETE FROM radar_items WHERE url LIKE 'https://example.org/radar-ci-%'")
	rec := httptest.NewRecorder()
	NewRadarRouter(db, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/radar/items?province=Sevilla&category=concierto&days=7", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("search status %d: %s", rec.Code, rec.Body.String())
	}
	var response struct {
		Items []radarItemResponse `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || len(response.Items) != 1 || response.Items[0].URL != "https://example.org/radar-ci-upcoming" || response.Items[0].StartDate == nil {
		t.Fatalf("unexpected upcoming events: %v, %s", err, rec.Body.String())
	}
}

func TestRadarWeekendIntegration(t *testing.T) {
	dsn := os.Getenv("RADAR_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("RADAR_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	db, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, "../../migrations"); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `WITH clock AS (
		SELECT (now() AT TIME ZONE 'Europe/Madrid')::date AS today
	), dates AS (
		SELECT today + (7-EXTRACT(ISODOW FROM today)::int) AS sunday FROM clock
	)
	INSERT INTO radar_items (source_id, url, title, kind, event_start, event_end, category, venue)
	SELECT 'agenda-fiesta-sevilla','https://example.org/radar-weekend-yes','Mercadillo domingo','evento',sunday,sunday,'mercado','Plaza de prueba' FROM dates
	UNION ALL
	SELECT 'agenda-fiesta-sevilla','https://example.org/radar-weekend-no','Mercadillo lunes','evento',sunday+1,sunday+1,'mercado','Plaza de prueba' FROM dates
	ON CONFLICT (url) DO NOTHING`)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Exec(ctx, "DELETE FROM radar_items WHERE url LIKE 'https://example.org/radar-weekend-%'")
	rec := httptest.NewRecorder()
	NewRadarRouter(db, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/radar/items?province=Sevilla&category=mercado&days=weekend", nil))
	var response struct {
		Items []radarItemResponse `json:"items"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &response) != nil || len(response.Items) != 1 || response.Items[0].URL != "https://example.org/radar-weekend-yes" {
		t.Fatalf("unexpected weekend plans: %d %s", rec.Code, rec.Body.String())
	}
}

func TestRadarMusicDetailsIntegration(t *testing.T) {
	dsn := os.Getenv("RADAR_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("RADAR_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	db, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, "../../migrations"); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `INSERT INTO radar_items (source_id, url, title, kind, event_start, event_end, category, venue, event_province, price_text, poster_url, ticket_url, lineup_text, details_checked_at)
		VALUES ('agenda-musica-festivales','https://example.org/radar-festival-ci','Festival prueba','evento',CURRENT_DATE+120,CURRENT_DATE+122,'festival','Recinto de prueba','Cádiz','Desde 25 €','https://example.org/cartel.jpg','https://example.org/entradas','Orquesta Verificada',now())
		ON CONFLICT (url) DO NOTHING`)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Exec(ctx, "DELETE FROM radar_items WHERE url='https://example.org/radar-festival-ci'")
	rec := httptest.NewRecorder()
	NewRadarRouter(db, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/radar/items?province=C%C3%A1diz&category=festival&days=365&q=Verificada", nil))
	var response struct {
		Items []radarItemResponse `json:"items"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &response) != nil || len(response.Items) != 1 {
		t.Fatalf("unexpected music results: %d %s", rec.Code, rec.Body.String())
	}
	got := response.Items[0]
	if got.Price != "Desde 25 €" || got.Poster == "" || got.Ticket == "" || got.Lineup != "Orquesta Verificada" || got.DetailsCheckedAt == nil || got.Province == nil || *got.Province != "Cádiz" {
		t.Fatalf("missing event facts: %+v", got)
	}
}
