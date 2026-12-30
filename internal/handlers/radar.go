package handlers

import (
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NewRadarRouter adds a public read-only catalogue; existing plan routes are unchanged.
func NewRadarRouter(db *pgxpool.Pool, origins []string) http.Handler {
	api := &API{db: db}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/radar/items", api.radarItems)
	mux.HandleFunc("GET /api/v1/radar/sources", api.radarSources)
	mux.Handle("/", NewRouterV18(db, origins))
	return corsWithWrites(origins, securityHeaders(mux))
}

type radarItemResponse struct {
	ID          string     `json:"id"`
	URL         string     `json:"url"`
	Title       string     `json:"title"`
	Summary     string     `json:"summary"`
	Kind        string     `json:"kind"`
	Source      string     `json:"source"`
	Region      string     `json:"region"`
	Province    *string    `json:"province"`
	PublishedAt *time.Time `json:"published_at"`
	FirstSeenAt time.Time  `json:"first_seen_at"`
	LastSeenAt  time.Time  `json:"last_seen_at"`
}

func (api *API) radarItems(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	q := strings.TrimSpace(query.Get("q"))
	kind := query.Get("kind")
	region := query.Get("region")
	limit, offset := 30, 0
	if v := query.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			writeError(w, http.StatusBadRequest, "limit must be between 1 and 100")
			return
		}
		limit = n
	}
	if v := query.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 10000 {
			writeError(w, http.StatusBadRequest, "offset must be between 0 and 10000")
			return
		}
		offset = n
	}
	if utf8.RuneCountInString(q) > 160 || (kind != "" && kind != "noticia" && kind != "convocatoria" && kind != "normativa" && kind != "evento") ||
		(region != "" && region != "Andalucía" && region != "España") {
		writeError(w, http.StatusBadRequest, "invalid radar filters")
		return
	}
	rows, err := api.db.Query(r.Context(), `SELECT i.id::text, i.url, i.title, i.summary, i.kind,
		s.name, s.region, s.province, i.published_at, i.first_seen_at, i.last_seen_at
		FROM radar_items i JOIN radar_sources s ON s.id=i.source_id
		WHERE s.enabled AND ($1 = '' OR i.search_vector @@ websearch_to_tsquery('spanish', $1))
		AND ($2 = '' OR i.kind=$2) AND ($3 = '' OR s.region=$3)
		ORDER BY CASE WHEN $1 = '' THEN 0 ELSE ts_rank(i.search_vector, websearch_to_tsquery('spanish', $1)) END DESC,
		COALESCE(i.published_at, i.first_seen_at) DESC, i.id DESC
		LIMIT $4 OFFSET $5`, q, kind, region, limit+1, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not search radar catalogue")
		return
	}
	defer rows.Close()
	items := make([]radarItemResponse, 0)
	for rows.Next() {
		var item radarItemResponse
		if err := rows.Scan(&item.ID, &item.URL, &item.Title, &item.Summary, &item.Kind, &item.Source,
			&item.Region, &item.Province, &item.PublishedAt, &item.FirstSeenAt, &item.LastSeenAt); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read radar catalogue")
			return
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		writeError(w, http.StatusInternalServerError, "could not read radar catalogue")
		return
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "has_more": hasMore})
}

func (api *API) radarSources(w http.ResponseWriter, r *http.Request) {
	type source struct {
		ID          string     `json:"id"`
		Name        string     `json:"name"`
		Region      string     `json:"region"`
		LastSuccess *time.Time `json:"last_success_at"`
		Status      string     `json:"status"`
	}
	rows, err := api.db.Query(r.Context(), `SELECT id, name, region, last_success_at,
		CASE WHEN last_error IS NOT NULL THEN 'error' WHEN last_success_at IS NULL THEN 'pending' ELSE 'ok' END
		FROM radar_sources WHERE enabled ORDER BY name`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load radar sources")
		return
	}
	defer rows.Close()
	sources := make([]source, 0)
	for rows.Next() {
		var s source
		if err := rows.Scan(&s.ID, &s.Name, &s.Region, &s.LastSuccess, &s.Status); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read radar sources")
			return
		}
		sources = append(sources, s)
	}
	if rows.Err() != nil {
		writeError(w, http.StatusInternalServerError, "could not read radar sources")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"sources": sources})
}
