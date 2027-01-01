package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type addRadarPlanRequest struct {
	CreatorName  string `json:"creator_name"`
	CreatorEmail string `json:"creator_email"`
	Date         string `json:"date"`
	Time         string `json:"time"`
}

// Import a single public event into the existing personal-plan model. Never create
// a group publication or invent an official hour; the user confirms a day and time.
func (api *API) addRadarPlan(w http.ResponseWriter, r *http.Request) {
	var eventID pgtype.UUID
	if err := eventID.Scan(r.PathValue("id")); err != nil || !eventID.Valid {
		writeError(w, http.StatusBadRequest, "invalid event ID")
		return
	}
	var input addRadarPlanRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	input.CreatorName = strings.TrimSpace(input.CreatorName)
	input.CreatorEmail = strings.ToLower(strings.TrimSpace(input.CreatorEmail))
	address, err := mail.ParseAddress(input.CreatorEmail)
	if err != nil || address.Address != input.CreatorEmail || len(input.CreatorEmail) > 254 || utf8.RuneCountInString(input.CreatorName) < 1 || utf8.RuneCountInString(input.CreatorName) > 100 {
		writeError(w, http.StatusBadRequest, "configure your profile first")
		return
	}
	zone, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "time zone unavailable")
		return
	}
	value := input.Date + " " + input.Time
	confirmed, err := time.ParseInLocation("2006-01-02 15:04", value, zone)
	if err != nil || confirmed.Format("2006-01-02 15:04") != value {
		writeError(w, http.StatusBadRequest, "choose a valid date and time in Europe/Madrid")
		return
	}
	ctx := r.Context()
	tx, err := api.db.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create plan")
		return
	}
	defer tx.Rollback(ctx)

	var userID string
	_, err = tx.Exec(ctx, "INSERT INTO users(name,email) VALUES($1,$2) ON CONFLICT(email) DO NOTHING", input.CreatorName, input.CreatorEmail)
	if err == nil {
		err = tx.QueryRow(ctx, "SELECT id::text FROM users WHERE email=$1", input.CreatorEmail).Scan(&userID)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load profile")
		return
	}
	// Existing users use the app's established email-based profile mechanism.
	// An existing linked plan makes retries idempotent, including on another device.
	var planID string
	err = tx.QueryRow(ctx, "SELECT id::text FROM plans WHERE created_by=$1 AND radar_item_id=$2 AND NOT radar_reusable", userID, eventID).Scan(&planID)
	if err == nil {
		writeJSON(w, http.StatusOK, map[string]any{"id": planID, "already_added": true})
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusInternalServerError, "could not load plan")
		return
	}

	var title, venue, sourceURL, ticket, price, schedule, category, start, end, sourceName, kind, website, attribution string
	var showtime *time.Time
	err = tx.QueryRow(ctx, `SELECT i.title,COALESCE(NULLIF(i.venue,''),i.event_municipality),i.url,i.ticket_url,i.price_text,i.schedule,i.category,COALESCE(i.event_start::text,''),COALESCE(COALESCE(i.event_end,i.event_start)::text,''),s.name,i.kind,i.website_url,i.event_showtime,s.source_attribution
		FROM radar_items i JOIN radar_sources s ON s.id=i.source_id WHERE i.id=$1 AND NOT i.withdrawn AND s.enabled AND s.kind='evento' AND i.kind IN ('evento','actividad') AND (i.venue<>'' OR i.event_municipality<>'')
		AND ((i.kind='evento' AND i.event_start IS NOT NULL AND COALESCE(i.event_end,i.event_start)>=(now() AT TIME ZONE 'Europe/Madrid')::date) OR (i.kind='actividad' AND i.event_start IS NULL)) AND (i.event_showtime IS NULL OR i.event_showtime>now()) AND (s.adapter<>'filmagenda' OR s.source_updated_at>=now()-INTERVAL '48 hours') AND i.last_seen_at>=now()-CASE WHEN s.adapter IN ('catalunya','kulturklik','filmagenda','huelvateatros') THEN INTERVAL '48 hours' ELSE INTERVAL '7 days' END`, eventID).Scan(&title, &venue, &sourceURL, &ticket, &price, &schedule, &category, &start, &end, &sourceName, &kind, &website, &showtime, &attribution)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "event no longer available")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not read event")
		return
	}
	reusable := kind == "actividad"
	if input.Date < time.Now().In(zone).Format("2006-01-02") || (!reusable && (input.Date < start || input.Date > end)) {
		writeError(w, http.StatusBadRequest, "choose a day within the announced event dates")
		return
	}
	if showtime != nil {
		if showtime.In(zone).Format("2006-01-02 15:04") != value {
			writeError(w, http.StatusBadRequest, "choose the published screening time")
			return
		}
		confirmed = *showtime
	}
	var description []string
	if reusable {
		description = append(description, "Actividad flexible del Radar · "+sourceName, "Fecha y hora elegidas por ti; no es una reserva. Confirma disponibilidad, horario y precio con la fuente.")
	} else {
		description = append(description, "Evento del Radar Cultural · "+sourceName, "Fechas anunciadas: "+start+" – "+end)
	}
	if schedule != "" {
		description = append(description, "Horario publicado: "+schedule)
	}
	if price != "" {
		description = append(description, "Precio anunciado: "+price)
	}
	description = append(description, "Fuente: "+sourceURL)
	if website != "" && website != sourceURL {
		description = append(description, "Web / cartelera oficial: "+website)
	}
	if attribution != "" {
		description = append(description, attribution, "Selección y formato adaptados por PlanToGo. Licencia: https://creativecommons.org/licenses/by/4.0/")
	}
	if ticket != "" && ticket != sourceURL {
		description = append(description, "Entradas: "+ticket)
	}
	if runes := []rune(title); len(runes) > 160 {
		title = string(runes[:159]) + "…"
	}
	err = tx.QueryRow(ctx, `INSERT INTO plans(title,description,type,status,confirmed_date,location_name,created_by,radar_item_id,radar_category,radar_reusable)
		VALUES($1,$2,'fixed','confirmed',$3,$4,$5,$6,$7,$8) ON CONFLICT DO NOTHING RETURNING id::text`, title, strings.Join(description, "\n"), confirmed, venue, userID, eventID, category, reusable).Scan(&planID)
	// The unique index also handles simultaneous requests from separate tabs.
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, "SELECT id::text FROM plans WHERE created_by=$1 AND radar_item_id=$2 AND radar_reusable=$3 AND (NOT radar_reusable OR confirmed_date=$4)", userID, eventID, reusable, confirmed).Scan(&planID)
		if err == nil {
			if err := tx.Commit(ctx); err != nil {
				writeError(w, http.StatusInternalServerError, "could not create plan")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"id": planID, "already_added": true})
			return
		}
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create plan")
		return
	}
	_, hash, err := newToken()
	if err == nil {
		_, err = tx.Exec(ctx, "INSERT INTO access_tokens(purpose,token_hash,plan_id) VALUES('plan_access',$1,$2)", hash[:], planID)
	}
	if err != nil || tx.Commit(ctx) != nil {
		writeError(w, http.StatusInternalServerError, "could not create plan")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": planID, "already_added": false})
}
