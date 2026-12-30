package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/WolcenOn/PlanToGo/internal/database"
)

func TestRadarCatalogueIntegration(t *testing.T) {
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
	_, err = db.Exec(ctx, `INSERT INTO radar_items (source_id, url, title, summary, kind) VALUES
		('cadiz-arte','https://example.org/radar-ci-test','Exposición de pintura','Una muestra artística','noticia')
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
		Items []radarItemResponse `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || len(response.Items) != 1 || response.Items[0].URL != "https://example.org/radar-ci-test" {
		t.Fatalf("unexpected catalogue result: %v, %s", err, rec.Body.String())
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
