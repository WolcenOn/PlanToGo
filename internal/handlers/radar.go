package handlers

import (
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/WolcenOn/PlanToGo/internal/radar"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewRadarRouter adds a public read-only catalogue; existing plan routes are unchanged.
func NewRadarRouter(db *pgxpool.Pool, origins []string) http.Handler {
	api := &API{db: db}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/radar/items", api.radarItems)
	mux.HandleFunc("GET /api/v1/radar/sources", api.radarSources)
	mux.HandleFunc("POST /api/v1/radar/items/{id}/add-to-calendar", api.addRadarPlan)
	mux.Handle("/", NewRouterV18(db, origins))
	return corsWithWrites(origins, securityHeaders(mux))
}

type radarItemResponse struct {
	ID               string     `json:"id"`
	URL              string     `json:"url"`
	Title            string     `json:"title"`
	Summary          string     `json:"summary"`
	Kind             string     `json:"kind"`
	Source           string     `json:"source"`
	Region           string     `json:"region"`
	Province         *string    `json:"province"`
	PublishedAt      *time.Time `json:"published_at"`
	FirstSeenAt      time.Time  `json:"first_seen_at"`
	LastSeenAt       time.Time  `json:"last_seen_at"`
	StartDate        *string    `json:"event_start"`
	EndDate          *string    `json:"event_end"`
	Category         string     `json:"category"`
	Venue            string     `json:"venue"`
	Municipality     string     `json:"municipality,omitempty"`
	Schedule         string     `json:"schedule"`
	Price            string     `json:"price_text,omitempty"`
	Poster           string     `json:"poster_url,omitempty"`
	Ticket           string     `json:"ticket_url,omitempty"`
	Lineup           string     `json:"lineup_text,omitempty"`
	DetailsCheckedAt *time.Time `json:"details_checked_at,omitempty"`
	SourceUpdatedAt  *time.Time `json:"source_updated_at,omitempty"`
	Website          string     `json:"website_url,omitempty"`
	Showtime         *time.Time `json:"showtime_at,omitempty"`
	CinemaVenue      bool       `json:"cinema_venue,omitempty"`
	Attribution      string     `json:"source_attribution,omitempty"`

	DirectoryCandidate bool `json:"directory_candidate,omitempty"`
}

func validRadarCategory(category string) bool {
	switch category {
	case "", "concierto", "festival", "monologo", "teatro", "cine", "flamenco", "espectaculo", "exposicion", "fiesta", "feria", "familiar", "gastronomia", "mercado", "senderismo", "paintball", "escape", "realidadvirtual", "turismoactivo", "visita":
		return true
	}
	return false
}

const radarMaxRangeDays = 366

func validRadarProvince(province string) bool {
	switch province {
	case "Almería", "Cádiz", "Córdoba", "Granada", "Huelva", "Jaén", "Málaga", "Sevilla", "Madrid", "Albacete", "Ciudad Real", "Cuenca", "Guadalajara", "Toledo", "Barcelona", "Girona", "Lleida", "Tarragona", "Álava", "Bizkaia", "Gipuzkoa":
		return true
	}
	return false
}

func (api *API) radarItems(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	q := strings.TrimSpace(query.Get("q"))
	kind := query.Get("kind")
	if kind == "" {
		kind = "evento"
	}
	// Keep an independently retrievable ODbL directory layer, including
	// candidates suppressed as duplicates in the normal result list.
	candidatesOnly := query.Get("directory_candidates") == "all"
	if query.Has("directory_candidates") && (!candidatesOnly || kind != "cines") {
		writeError(w, http.StatusBadRequest, "invalid directory candidates filter")
		return
	}
	region := query.Get("region")
	province := query.Get("province")
	provinces := []string{}
	if raw := query.Get("provinces"); raw != "" {
		provinces = strings.Split(raw, ",")
		if len(provinces) > 21 || province != "" {
			writeError(w, http.StatusBadRequest, "invalid provinces filter")
			return
		}
		for _, p := range provinces {
			if !validRadarProvince(p) {
				writeError(w, http.StatusBadRequest, "invalid province")
				return
			}
		}
	}
	locality := strings.TrimSpace(query.Get("locality"))
	category := query.Get("category")
	categories := []string{}
	if raw := query.Get("categories"); raw != "" {
		categories = strings.Split(raw, ",")
		if len(categories) > 19 {
			writeError(w, http.StatusBadRequest, "too many categories")
			return
		}
		for _, cat := range categories {
			if cat == "" || !validRadarCategory(cat) {
				writeError(w, http.StatusBadRequest, "invalid event category")
				return
			}
		}
	}
	from, to := query.Get("from"), query.Get("to")
	if from != "" || to != "" {
		start, errStart := time.Parse("2006-01-02", from)
		end, errEnd := time.Parse("2006-01-02", to)
		if errStart != nil || errEnd != nil || end.Before(start) || end.Sub(start) > (radarMaxRangeDays-1)*24*time.Hour {
			writeError(w, http.StatusBadRequest, "invalid calendar date range")
			return
		}
	}
	days := 0
	weekend := query.Get("days") == "weekend"
	if raw := query.Get("days"); raw != "" && !weekend {
		n, err := strconv.Atoi(raw)
		if err != nil || (n != 7 && n != 30 && n != 90 && n != 365) {
			writeError(w, http.StatusBadRequest, "invalid days filter")
			return
		}
		days = n
	}
	if province != "" && !validRadarProvince(province) {
		writeError(w, http.StatusBadRequest, "invalid province")
		return
	}
	if !validRadarCategory(category) {
		writeError(w, http.StatusBadRequest, "invalid event category")
		return
	}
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
	if utf8.RuneCountInString(q) > 160 || utf8.RuneCountInString(locality) > 120 || (kind != "" && kind != "noticia" && kind != "convocatoria" && kind != "normativa" && kind != "evento" && kind != "actividad" && kind != "ocio" && kind != "cines" && kind != "sesiones") ||
		(region != "" && region != "Andalucía" && region != "España" && region != "Castilla-La Mancha" && region != "Cataluña" && region != "País Vasco") {
		writeError(w, http.StatusBadRequest, "invalid radar filters")
		return
	}
	// Preserve the old route, but never return articles or official publications.
	if kind != "evento" && kind != "actividad" && kind != "ocio" && kind != "cines" && kind != "sesiones" {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{"items": []radarItemResponse{}, "has_more": false, "catalogue_version": 3, "locality_search": true, "multi_province_search": true, "range_search_days": radarMaxRangeDays, "flexible_activities": true, "clm_search": true, "regional_sources": true, "source_quality": true, "cinema_search": true, "public_cinema_sessions": true, "film_sessions_configured": radar.FilmAgendaConfigured(), "film_session_provinces": radar.FilmAgendaProvinces()})
		return
	}
	rows, err := api.db.Query(r.Context(), `WITH clock AS (
		SELECT (now() AT TIME ZONE 'Europe/Madrid')::date AS today
	), dates AS (
		SELECT today, EXTRACT(ISODOW FROM today)::int AS dow FROM clock
	)
	SELECT i.id::text, i.url, i.title, i.summary, i.kind,
		s.name, CASE WHEN s.adapter IN ('filmagenda','cinemalinks') THEN CASE WHEN i.event_province IN ('Almería','Cádiz','Córdoba','Granada','Huelva','Jaén','Málaga','Sevilla') THEN 'Andalucía' WHEN i.event_province IN ('Barcelona','Girona','Lleida','Tarragona') THEN 'Cataluña' WHEN i.event_province IN ('Álava','Bizkaia','Gipuzkoa') THEN 'País Vasco' WHEN i.event_province IN ('Albacete','Ciudad Real','Cuenca','Guadalajara','Toledo') THEN 'Castilla-La Mancha' ELSE s.region END ELSE s.region END, COALESCE(NULLIF(i.event_province,''), s.province), i.published_at, i.first_seen_at, i.last_seen_at,
		i.event_start::text, i.event_end::text, i.category, i.venue, i.schedule, i.price_text, i.poster_url, i.ticket_url, i.lineup_text, i.details_checked_at, i.event_municipality, s.source_updated_at, i.website_url, i.event_showtime, (s.adapter IN ('cinemadirectory','cinemalinks','osmcinema')), s.source_attribution, (s.adapter='osmcinema')
		FROM radar_items i JOIN radar_sources s ON s.id=i.source_id CROSS JOIN dates d
		WHERE s.enabled AND s.kind='evento' AND NOT i.withdrawn AND i.kind IN ('evento','actividad')
		AND (s.adapter<>'osmcinema' OR $14='cines')
		AND (NOT $15::boolean OR s.adapter='osmcinema')
		AND (s.adapter<>'osmcinema' OR $15::boolean OR NOT EXISTS (
			SELECT 1 FROM radar_items v JOIN radar_sources vs ON vs.id=v.source_id
			WHERE vs.enabled AND vs.adapter IN ('cinemadirectory','cinemalinks') AND NOT v.withdrawn
				AND v.last_seen_at >= now()-INTERVAL '7 days'
				AND COALESCE(NULLIF(v.event_province,''),vs.province)=i.event_province
				AND regexp_replace(translate(lower(v.title),'áéíóúüñ','aeiouun'),'[^a-z0-9]','','g')=regexp_replace(translate(lower(i.title),'áéíóúüñ','aeiouun'),'[^a-z0-9]','','g')
				AND (i.event_municipality='' OR v.event_municipality='' OR translate(lower(i.event_municipality),'áéíóúüñ','aeiouun')=translate(lower(v.event_municipality),'áéíóúüñ','aeiouun'))
		))
		AND (s.adapter<>'filmagenda' OR $14='sesiones' OR $1<>'' OR $6='cine' OR 'cine'=ANY($9::text[]))
		AND ($14 = 'ocio' OR i.kind=$14 OR ($14='cines' AND s.adapter IN ('cinemadirectory','cinemalinks','osmcinema') AND i.kind='actividad') OR ($14='sesiones' AND i.category='cine' AND i.kind='evento' AND i.event_showtime IS NOT NULL))
		AND ($1 = '' OR (i.search_vector || to_tsvector('spanish', i.venue) || to_tsvector('spanish', i.category) || to_tsvector('spanish', i.lineup_text) || to_tsvector('spanish', i.event_municipality)) @@ websearch_to_tsquery('spanish', $1))
		AND ($2 = '' OR (CASE WHEN s.adapter IN ('filmagenda','cinemalinks') THEN CASE WHEN i.event_province IN ('Almería','Cádiz','Córdoba','Granada','Huelva','Jaén','Málaga','Sevilla') THEN 'Andalucía' WHEN i.event_province IN ('Barcelona','Girona','Lleida','Tarragona') THEN 'Cataluña' WHEN i.event_province IN ('Álava','Bizkaia','Gipuzkoa') THEN 'País Vasco' WHEN i.event_province IN ('Albacete','Ciudad Real','Cuenca','Guadalajara','Toledo') THEN 'Castilla-La Mancha' ELSE s.region END ELSE s.region END)=$2 OR ($2='España' AND s.adapter IN ('filmagenda','cinemalinks')))
		AND ($5 = '' OR COALESCE(NULLIF(i.event_province,''), s.province)=$5)
		AND (cardinality($13::text[]) = 0 OR COALESCE(NULLIF(i.event_province,''), s.province)=ANY($13::text[]))
		AND (i.venue <> '' OR i.event_municipality <> '')
		AND ((i.kind='evento' AND i.event_start IS NOT NULL) OR (i.kind='actividad' AND i.event_start IS NULL))
		AND ($12 = '' OR strpos(translate(lower(i.event_municipality || ' ' || i.venue), 'áéíóúüñ', 'aeiouun'), translate(lower($12), 'áéíóúüñ', 'aeiouun')) > 0)
		AND (i.kind='actividad' OR COALESCE(i.event_end, i.event_start) >= d.today)
		AND (i.event_showtime IS NULL OR i.event_showtime>now())
		AND (s.adapter<>'filmagenda' OR s.source_updated_at>=now()-INTERVAL '48 hours')
		AND i.last_seen_at >= now() - CASE WHEN s.adapter IN ('catalunya','kulturklik','filmagenda','huelvateatros') THEN INTERVAL '48 hours' ELSE INTERVAL '7 days' END
		AND ($6 = '' OR i.category=$6 OR ($6 NOT IN ('concierto','festival') AND s.event_topic=$6))
		AND (i.kind='actividad' OR $7::int = 0 OR i.event_start <= d.today + $7::int - 1)
		AND (cardinality($9::text[]) = 0 OR i.category = ANY($9::text[]))
		AND (i.kind='actividad' OR NULLIF($10,'')::date IS NULL OR COALESCE(i.event_end,i.event_start) >= NULLIF($10,'')::date)
		AND (i.kind='actividad' OR NULLIF($11,'')::date IS NULL OR i.event_start <= NULLIF($11,'')::date)
		AND (i.kind='actividad' OR NOT $8::boolean OR (i.event_start <= d.today + (7-d.dow)
			AND COALESCE(i.event_end, i.event_start) >= d.today + GREATEST(5-d.dow, 0)))
		ORDER BY ROW_NUMBER() OVER (PARTITION BY i.kind ORDER BY CASE WHEN s.adapter='osmcinema' THEN 1 ELSE 0 END, CASE WHEN i.title ILIKE 'programación de actividades%' THEN 1 ELSE 0 END,
		CASE WHEN COALESCE(i.event_end, i.event_start)-i.event_start > 30 THEN 1 ELSE 0 END,
		GREATEST(i.event_start, d.today) ASC,
		CASE WHEN i.category='espectaculo' THEN 1 ELSE 0 END,
		CASE WHEN $1 = '' THEN 0 ELSE ts_rank(i.search_vector, websearch_to_tsquery('spanish', $1)) END DESC,
		COALESCE(i.event_end, i.event_start), i.event_showtime, i.id DESC), i.kind
		LIMIT $3 OFFSET $4`, q, region, limit+1, offset, province, category, days, weekend, categories, from, to, locality, provinces, kind, candidatesOnly)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not search radar catalogue")
		return
	}
	defer rows.Close()
	items := make([]radarItemResponse, 0)
	for rows.Next() {
		var item radarItemResponse
		if err := rows.Scan(&item.ID, &item.URL, &item.Title, &item.Summary, &item.Kind, &item.Source,
			&item.Region, &item.Province, &item.PublishedAt, &item.FirstSeenAt, &item.LastSeenAt,
			&item.StartDate, &item.EndDate, &item.Category, &item.Venue, &item.Schedule, &item.Price, &item.Poster, &item.Ticket, &item.Lineup, &item.DetailsCheckedAt, &item.Municipality, &item.SourceUpdatedAt, &item.Website, &item.Showtime, &item.CinemaVenue, &item.Attribution, &item.DirectoryCandidate); err != nil {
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
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "has_more": hasMore, "catalogue_version": 3, "locality_search": true, "multi_province_search": true, "range_search_days": radarMaxRangeDays, "flexible_activities": true, "clm_search": true, "regional_sources": true, "source_quality": true, "cinema_search": true, "public_cinema_sessions": true, "film_sessions_configured": radar.FilmAgendaConfigured(), "film_session_provinces": radar.FilmAgendaProvinces()})
}

func (api *API) radarSources(w http.ResponseWriter, r *http.Request) {
	type source struct {
		ID            string     `json:"id"`
		Name          string     `json:"name"`
		Region        string     `json:"region"`
		LastSuccess   *time.Time `json:"last_success_at"`
		LastAttempt   *time.Time `json:"last_attempt_at"`
		SourceUpdated *time.Time `json:"source_updated_at,omitempty"`
		Status        string     `json:"status"`
		Events        int        `json:"events"`
		Activities    int        `json:"activities"`
		Schedules     int        `json:"with_schedule"`
		Prices        int        `json:"with_price"`
		Tickets       int        `json:"with_tickets"`
		Sessions      int        `json:"with_sessions"`
	}
	rows, err := api.db.Query(r.Context(), `SELECT s.id, s.name, s.region, s.last_success_at, s.last_attempt_at, s.source_updated_at,
		CASE WHEN s.adapter='filmagenda' AND NOT $1::boolean THEN 'configuration' WHEN s.last_error IS NOT NULL THEN 'error' WHEN s.last_success_at IS NULL THEN 'pending'
			WHEN s.last_success_at < now() - CASE WHEN s.adapter='osmcinema' THEN INTERVAL '7 days' ELSE INTERVAL '48 hours' END OR (s.adapter='filmagenda' AND s.source_updated_at < now()-INTERVAL '48 hours') THEN 'stale'
			WHEN counts.events + counts.activities = 0 THEN 'empty' ELSE 'ok' END,
		counts.events, counts.activities, counts.schedules, counts.prices, counts.tickets, counts.sessions
		FROM radar_sources s
		CROSS JOIN LATERAL (
			SELECT COUNT(*) FILTER (WHERE i.kind='evento') AS events,
				COUNT(*) FILTER (WHERE i.kind='actividad') AS activities,
				COUNT(*) FILTER (WHERE i.schedule<>'') AS schedules,
				COUNT(*) FILTER (WHERE i.price_text<>'') AS prices,
				COUNT(*) FILTER (WHERE i.ticket_url<>'') AS tickets,
				COUNT(*) FILTER (WHERE i.kind='evento' AND i.category='cine' AND i.event_showtime IS NOT NULL) AS sessions
			FROM radar_items i WHERE i.source_id=s.id AND NOT i.withdrawn
				AND (i.venue<>'' OR i.event_municipality<>'')
				AND ((i.kind='evento' AND i.event_start IS NOT NULL AND COALESCE(i.event_end,i.event_start)>=(now() AT TIME ZONE 'Europe/Madrid')::date)
					OR (i.kind='actividad' AND i.event_start IS NULL))
				AND (i.event_showtime IS NULL OR i.event_showtime>now())
		AND (s.adapter<>'filmagenda' OR s.source_updated_at>=now()-INTERVAL '48 hours')
		AND i.last_seen_at >= now() - CASE WHEN s.adapter IN ('catalunya','kulturklik','filmagenda','huelvateatros') THEN INTERVAL '48 hours' ELSE INTERVAL '7 days' END
		) counts
		WHERE s.enabled AND s.kind='evento' ORDER BY s.name`, radar.FilmAgendaConfigured())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load radar sources")
		return
	}
	defer rows.Close()
	sources := make([]source, 0)
	for rows.Next() {
		var s source
		if err := rows.Scan(&s.ID, &s.Name, &s.Region, &s.LastSuccess, &s.LastAttempt, &s.SourceUpdated, &s.Status, &s.Events, &s.Activities, &s.Schedules, &s.Prices, &s.Tickets, &s.Sessions); err != nil {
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
	writeJSON(w, http.StatusOK, map[string]any{"sources": sources, "catalogue_version": 3, "locality_search": true, "multi_province_search": true, "range_search_days": radarMaxRangeDays, "flexible_activities": true, "clm_search": true, "regional_sources": true, "source_quality": true, "cinema_search": true, "public_cinema_sessions": true, "film_sessions_configured": radar.FilmAgendaConfigured(), "film_session_provinces": radar.FilmAgendaProvinces()})
}
