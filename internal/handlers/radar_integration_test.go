package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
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

func TestRadarCalendarImportIntegration(t *testing.T) {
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
	var id, start, end string
	err = db.QueryRow(ctx, `INSERT INTO radar_items (source_id,url,title,kind,event_start,event_end,category,venue,price_text,schedule)
		VALUES ('cadiz-programacion','https://example.org/radar-calendar-ci','CalendarCI Concierto','evento',(now() AT TIME ZONE 'Europe/Madrid')::date+3,(now() AT TIME ZONE 'Europe/Madrid')::date+4,'concierto','Recinto CI','15 €','20:30') RETURNING id::text,event_start::text,event_end::text`).Scan(&id, &start, &end)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Exec(ctx, "DELETE FROM radar_items WHERE id=$1", id)
	email := "radar-calendar-ci@example.org"
	defer db.Exec(ctx, "DELETE FROM users WHERE email=$1", email)
	defer db.Exec(ctx, "DELETE FROM plans WHERE created_by IN (SELECT id FROM users WHERE email=$1)", email)
	router := NewRadarRouter(db, nil)
	search := url.Values{"province": {"Cádiz"}, "categories": {"concierto,festival"}, "from": {start}, "to": {end}, "q": {"CalendarCI"}}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/radar/items?"+search.Encode(), nil))
	var results struct {
		Items []radarItemResponse `json:"items"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &results) != nil || len(results.Items) != 1 || results.Items[0].ID != id {
		t.Fatalf("calendar range lookup failed: %d %s", rec.Code, rec.Body.String())
	}
	search.Set("categories", "cine")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/radar/items?"+search.Encode(), nil))
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &results) != nil || len(results.Items) != 0 {
		t.Fatalf("category filtering failed: %d %s", rec.Code, rec.Body.String())
	}
	body, _ := json.Marshal(addRadarPlanRequest{CreatorName: "Calendar CI", CreatorEmail: email, Date: start, Time: "20:30"})
	route := "/api/v1/radar/items/" + id + "/add-to-calendar"
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, route, bytes.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(rec.Body.Bytes(), &created) != nil || created.ID == "" {
		t.Fatalf("no plan ID: %s", rec.Body.String())
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, route, bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("duplicate import failed: %d %s", rec.Code, rec.Body.String())
	}
	var total int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM plans WHERE radar_item_id=$1", id).Scan(&total); err != nil || total != 1 {
		t.Fatalf("duplicate personal plans: %d %v", total, err)
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/dashboard?email="+url.QueryEscape(email), nil))
	var dashboard struct {
		Plans []dashboardPlanV11 `json:"plans"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &dashboard) != nil || len(dashboard.Plans) != 1 ||
		dashboard.Plans[0].ID != created.ID || dashboard.Plans[0].RadarItemID == nil || *dashboard.Plans[0].RadarItemID != id ||
		dashboard.Plans[0].RadarCategory != "concierto" || dashboard.Plans[0].ConfirmedDate == nil {
		t.Fatalf("plan not in dashboard: %d %s", rec.Code, rec.Body.String())
	}
}

func TestRadarLocalFeriaIntegration(t *testing.T) {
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
	var id, start string
	err = db.QueryRow(ctx, `INSERT INTO radar_items (source_id,url,title,kind,event_start,event_end,category,event_municipality)
		VALUES ('agenda-fiesta-cadiz','https://example.org/radar-local-ci','LocalCI Feria','evento',(now() AT TIME ZONE 'Europe/Madrid')::date+5,(now() AT TIME ZONE 'Europe/Madrid')::date+7,'feria','Sanlúcar de Barrameda') RETURNING id::text,event_start::text`).Scan(&id, &start)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Exec(ctx, "DELETE FROM radar_items WHERE id=$1", id)
	email := "radar-local-ci@example.org"
	defer db.Exec(ctx, "DELETE FROM users WHERE email=$1", email)
	defer db.Exec(ctx, "DELETE FROM plans WHERE created_by IN (SELECT id FROM users WHERE email=$1)", email)
	router := NewRadarRouter(db, nil)
	search := url.Values{"province": {"Cádiz"}, "categories": {"feria,fiesta"}, "locality": {"Sanlucar"}, "q": {"LocalCI"}}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/radar/items?"+search.Encode(), nil))
	var response struct {
		Items          []radarItemResponse `json:"items"`
		LocalitySearch bool                `json:"locality_search"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &response) != nil || len(response.Items) != 1 ||
		!response.LocalitySearch || response.Items[0].ID != id || response.Items[0].Municipality != "Sanlúcar de Barrameda" || response.Items[0].Venue != "" {
		t.Fatalf("local feria missing: %d %s", rec.Code, rec.Body.String())
	}
	search.Set("locality", "Jerez")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/radar/items?"+search.Encode(), nil))
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &response) != nil || len(response.Items) != 0 {
		t.Fatalf("locality filter did not exclude other towns: %d %s", rec.Code, rec.Body.String())
	}
	body, _ := json.Marshal(addRadarPlanRequest{CreatorName: "Local Feria CI", CreatorEmail: email, Date: start, Time: "19:00"})
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/radar/items/"+id+"/add-to-calendar", bytes.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("town-wide event could not be saved: %d %s", rec.Code, rec.Body.String())
	}
	var location, category string
	if err := db.QueryRow(ctx, "SELECT location_name,radar_category FROM plans WHERE radar_item_id=$1", id).Scan(&location, &category); err != nil || location != "Sanlúcar de Barrameda" || category != "feria" {
		t.Fatalf("calendar saved incorrect location/category: %q %q %v", location, category, err)
	}
}

func TestRadarMultiProvinceRangeIntegration(t *testing.T) {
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
	defer db.Exec(ctx, "DELETE FROM radar_items WHERE url LIKE 'https://example.org/radar-multirange-ci-%'")
	for _, row := range []struct {
		key, source, province, cat string
		start, end                 int
	}{
		{"cadiz", "agenda-espectaculos-cadiz", "", "concierto", 5, 15},
		{"sevilla", "agenda-espectaculos-sevilla", "", "festival", 120, 120},
		{"override", "agenda-espectaculos-malaga", "Sevilla", "concierto", 20, 20},
		{"excluded-area", "agenda-espectaculos-malaga", "", "concierto", 20, 20},
		{"excluded-type", "agenda-espectaculos-cadiz", "", "teatro", 20, 20},
		{"excluded-date", "agenda-espectaculos-cadiz", "", "concierto", 201, 201},
	} {
		_, err := db.Exec(ctx, `INSERT INTO radar_items (source_id,url,title,kind,event_start,event_end,category,venue,event_province)
		VALUES ($1,$2,'RadarMultiRangeCI','evento',(now() AT TIME ZONE 'Europe/Madrid')::date+$3::int,(now() AT TIME ZONE 'Europe/Madrid')::date+$4::int,$5,'Recinto CI',$6)`, row.source, "https://example.org/radar-multirange-ci-"+row.key, row.start, row.end, row.cat, row.province)
		if err != nil {
			t.Fatal(err)
		}
	}
	var from, to, beyond string
	err = db.QueryRow(ctx, `SELECT ((now() AT TIME ZONE 'Europe/Madrid')::date+10)::text, ((now() AT TIME ZONE 'Europe/Madrid')::date+200)::text, ((now() AT TIME ZONE 'Europe/Madrid')::date+376)::text`).Scan(&from, &to, &beyond)
	if err != nil {
		t.Fatal(err)
	}
	router := NewRadarRouter(db, nil)
	get := func(query url.Values) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/radar/items?"+query.Encode(), nil))
		return rec
	}
	query := url.Values{"provinces": {"Cádiz,Sevilla"}, "categories": {"concierto,festival"}, "from": {from}, "to": {to}, "q": {"RadarMultiRangeCI"}}
	rec := get(query)
	var result struct {
		Items []radarItemResponse `json:"items"`
		Multi bool                `json:"multi_province_search"`
		Range int                 `json:"range_search_days"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &result) != nil || len(result.Items) != 3 || !result.Multi || result.Range != 366 {
		t.Fatalf("multi-province range lookup failed: %d %s", rec.Code, rec.Body.String())
	}
	seen := map[string]bool{}
	for _, item := range result.Items {
		seen[strings.TrimPrefix(item.URL, "https://example.org/radar-multirange-ci-")] = true
	}
	if !seen["cadiz"] || !seen["sevilla"] || !seen["override"] {
		t.Fatalf("wrong events returned: %v", seen)
	}
	query.Set("provinces", "Cádiz,Inventada")
	if rec := get(query); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown province accepted: %d %s", rec.Code, rec.Body.String())
	}
	query.Set("provinces", "Cádiz,Sevilla")
	query.Set("province", "Cádiz")
	if rec := get(query); rec.Code != http.StatusBadRequest {
		t.Fatalf("conflicting province filters accepted: %d %s", rec.Code, rec.Body.String())
	}
	query.Del("province")
	query.Set("to", beyond)
	if rec := get(query); rec.Code != http.StatusBadRequest {
		t.Fatalf("excessive range accepted: %d %s", rec.Code, rec.Body.String())
	}
	query.Set("to", to)
	query.Del("provinces")
	query.Set("province", "Cádiz")
	rec = get(query)
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &result) != nil || len(result.Items) != 1 || result.Items[0].Province == nil || *result.Items[0].Province != "Cádiz" {
		t.Fatalf("legacy single province filter failed: %d %s", rec.Code, rec.Body.String())
	}
}

func TestRadarFlexibleActivitiesIntegration(t *testing.T) {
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
	defer db.Exec(ctx, "DELETE FROM radar_items WHERE url LIKE 'https://example.org/radar-flex-ci-%'")
	email := "radar-flex-ci@example.org"
	defer db.Exec(ctx, "DELETE FROM users WHERE email=$1", email)
	defer db.Exec(ctx, "DELETE FROM plans WHERE created_by IN (SELECT id FROM users WHERE email=$1)", email)
	var id, first, second string
	err = db.QueryRow(ctx, `INSERT INTO radar_items (source_id,url,title,kind,category,venue,event_municipality,schedule)
		VALUES ('clm-albacete','https://example.org/radar-flex-ci-activity','FlexCI Escape','actividad','escape','Sala CI','Albacete','Consultar')
		RETURNING id::text,((now() AT TIME ZONE 'Europe/Madrid')::date+3)::text,((now() AT TIME ZONE 'Europe/Madrid')::date+11)::text`).Scan(&id, &first, &second)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `INSERT INTO radar_items (source_id,url,title,kind,event_start,event_end,category,venue)
		VALUES ('clm-albacete','https://example.org/radar-flex-ci-event','FlexCI Concierto','evento',$1::text::date,$1::text::date,'concierto','Teatro CI')`, first)
	if err != nil {
		t.Fatal(err)
	}
	router := NewRadarRouter(db, nil)
	search := func(kind, from string, want int) []radarItemResponse {
		t.Helper()
		params := url.Values{"region": {"Castilla-La Mancha"}, "provinces": {"Albacete,Cuenca"}, "q": {"FlexCI"}, "kind": {kind}, "from": {from}, "to": {from}}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/radar/items?"+params.Encode(), nil))
		var output struct {
			Items []radarItemResponse `json:"items"`
			Flex  bool                `json:"flexible_activities"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &output) != nil || !output.Flex || len(output.Items) != want {
			t.Fatalf("unexpected %s results: %d %s", kind, rec.Code, rec.Body.String())
		}
		return output.Items
	}
	if items := search("evento", first, 1); items[0].Kind != "evento" {
		t.Fatal("flexible items must not appear in agenda")
	}
	if items := search("actividad", second, 1); items[0].Kind != "actividad" || items[0].StartDate != nil || items[0].EndDate != nil {
		t.Fatal("activity must not have artificial dates")
	}
	search("ocio", first, 2)
	add := func(day string, status int) string {
		t.Helper()
		body, _ := json.Marshal(addRadarPlanRequest{CreatorName: "Flexible CI", CreatorEmail: email, Date: day, Time: "11:00"})
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/radar/items/"+id+"/add-to-calendar", bytes.NewReader(body)))
		var result struct {
			ID string `json:"id"`
		}
		if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &result) != nil || result.ID == "" {
			t.Fatalf("unexpected import: %d %s", rec.Code, rec.Body.String())
		}
		return result.ID
	}
	a := add(first, http.StatusCreated)
	if add(first, http.StatusOK) != a || add(second, http.StatusCreated) == a {
		t.Fatal("activities should be reusable but idempotent per time slot")
	}
}

func TestRegionalSourceQualityIntegration(t *testing.T) {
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
	defer db.Exec(ctx, "DELETE FROM radar_items WHERE url LIKE 'https://example.org/quality-ci-%'")
	_, err = db.Exec(ctx, `INSERT INTO radar_items (source_id,url,title,kind,event_start,event_end,category,venue,event_province,schedule,price_text,withdrawn)
		VALUES ('catalunya-agenda','https://example.org/quality-ci-current','Quality fixture','evento',CURRENT_DATE+2,CURRENT_DATE+2,'concierto','Auditori','Girona','20 h','10 €',false),
		('catalunya-agenda','https://example.org/quality-ci-withdrawn','Quality fixture','evento',CURRENT_DATE+2,CURRENT_DATE+2,'concierto','Auditori','Girona','20 h','10 €',true)`)
	if err != nil {
		t.Fatal(err)
	}
	router := NewRadarRouter(db, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/radar/items?province=Girona&region=Catalu%C3%B1a&q=Quality", nil))
	var response struct {
		Items []radarItemResponse `json:"items"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &response) != nil || len(response.Items) != 1 || response.Items[0].URL != "https://example.org/quality-ci-current" {
		t.Fatalf("withdrawn event leaked or provincial filter failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/radar/sources", nil))
	var sources struct {
		Sources []struct {
			ID        string `json:"id"`
			Events    int    `json:"events"`
			Schedules int    `json:"with_schedule"`
			Prices    int    `json:"with_price"`
		} `json:"sources"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &sources) != nil {
		t.Fatalf("source quality: %d %s", rec.Code, rec.Body.String())
	}
	for _, source := range sources.Sources {
		if source.ID == "catalunya-agenda" {
			if source.Events != 1 || source.Schedules != 1 || source.Prices != 1 {
				t.Fatalf("incorrect source metrics: %+v", source)
			}
			return
		}
	}
	t.Fatal("Catalunya source missing")
}

func TestRadarCinemaIntegration(t *testing.T) {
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
	if _, err := db.Exec(ctx, "UPDATE radar_sources SET source_updated_at=now(),source_attribution='FilmAgenda CI' WHERE id='filmagenda-sesiones'"); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `INSERT INTO radar_items (source_id,url,title,kind,category,venue,event_province,event_municipality,website_url,event_start,event_end,event_showtime,schedule) VALUES
		('agenda-cines-andalucia','https://example.org/cinema-ci-venue','Multicines CineCI','actividad','cine','Calle Prueba','Cádiz','Rota','https://example.org/cartelera',NULL,NULL,NULL,''),
		('filmagenda-sesiones','https://example.org/cinema-ci-screening','Película CineCI','evento','cine','CineCI','Sevilla','','',((now()+interval '1 day') AT TIME ZONE 'Europe/Madrid')::date,((now()+interval '1 day') AT TIME ZONE 'Europe/Madrid')::date,now()+interval '1 day','18:00'),
		('huelva-teatros','https://example.org/cinema-ci-huelva','Película Pública CineCI','evento','cine','Gran Teatro','Huelva','Huelva','',((now()+interval '1 day') AT TIME ZONE 'Europe/Madrid')::date,((now()+interval '1 day') AT TIME ZONE 'Europe/Madrid')::date,now()+interval '1 day','20:00'),
		('huelva-teatros','https://example.org/cinema-ci-ambiguous','CineCI pase sin hora','evento','cine','Gran Teatro','Huelva','Huelva','',((now()+interval '1 day') AT TIME ZONE 'Europe/Madrid')::date,((now()+interval '1 day') AT TIME ZONE 'Europe/Madrid')::date,NULL,'Consultar'),
		('huelva-teatros','https://example.org/cinema-ci-theatre','CineCI teatro','evento','teatro','Gran Teatro','Huelva','Huelva','',((now()+interval '1 day') AT TIME ZONE 'Europe/Madrid')::date,((now()+interval '1 day') AT TIME ZONE 'Europe/Madrid')::date,now()+interval '1 day','20:00'),
		('filmagenda-sesiones','https://example.org/cinema-ci-expired','Película CineCI pasada','evento','cine','CineCI','Sevilla','','',(now() AT TIME ZONE 'Europe/Madrid')::date,(now() AT TIME ZONE 'Europe/Madrid')::date,now()-interval '1 minute','10:00')`)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Exec(ctx, "DELETE FROM radar_items WHERE url LIKE 'https://example.org/cinema-ci-%'")
	for _, tc := range []struct {
		query string
		cines bool
	}{
		{"kind=cines&locality=Rota&province=C%C3%A1diz", true},
		{"kind=sesiones&q=CineCI&province=Sevilla", false},
		{"kind=sesiones&q=CineCI&province=Huelva", false},
	} {
		rec := httptest.NewRecorder()
		NewRadarRouter(db, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/radar/items?"+tc.query, nil))
		var response struct {
			Items []radarItemResponse `json:"items"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &response) != nil || len(response.Items) != 1 {
			t.Fatalf("unexpected cinema search: %s %d %s", tc.query, rec.Code, rec.Body.String())
		}
		item := response.Items[0]
		if item.CinemaVenue != tc.cines || (tc.cines && item.Website == "") || (!tc.cines && (item.Showtime == nil || item.Attribution == "")) {
			t.Fatalf("unexpected cinema item: %+v", item)
		}
	}
}

func TestRadarRunSourceIntegration(t *testing.T) {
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
	// Both feeds fail locally if attempted, without any network request.
	_, err = db.Exec(ctx, `INSERT INTO radar_sources (id,name,feed_url,region,kind,last_attempt_at) VALUES
		('radar-target-ci','Target CI','http://example.invalid/target','Andalucía','evento',now()),
		('radar-other-ci','Other CI','http://example.invalid/other','Andalucía','evento',NULL)`)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Exec(context.Background(), "DELETE FROM radar_sources WHERE id IN ('radar-target-ci','radar-other-ci')")
	if err := radar.RunSource(ctx, db, slog.Default(), "radar-target-ci"); err == nil {
		t.Fatal("expected failure from targeted non-HTTPS feed")
	}
	var targetFailed, otherUntouched bool
	err = db.QueryRow(ctx, "SELECT last_error IS NOT NULL FROM radar_sources WHERE id='radar-target-ci'").Scan(&targetFailed)
	if err != nil || !targetFailed {
		t.Fatalf("target was not refreshed despite recent attempt: %v %v", targetFailed, err)
	}
	err = db.QueryRow(ctx, "SELECT last_attempt_at IS NULL AND last_error IS NULL FROM radar_sources WHERE id='radar-other-ci'").Scan(&otherUntouched)
	if err != nil || !otherUntouched {
		t.Fatalf("other source was unexpectedly refreshed: %v %v", otherUntouched, err)
	}
	if err := radar.RunSource(ctx, db, slog.Default(), "radar-nonexistent-ci"); err == nil {
		t.Fatal("unknown target should not silently succeed")
	}
}
