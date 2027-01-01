package radar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const osmCinemaEndpoint = "https://overpass-api.de/api/interpreter"
const osmCinemaAttribution = "© OpenStreetMap contributors · ODbL 1.0 · https://www.openstreetmap.org/copyright"

func osmCinemaProvince(id string) (string, string, bool) {
	switch id {
	case "osm-cines-huelva":
		return "Huelva", "ES-H", true
	case "osm-cines-sevilla":
		return "Sevilla", "ES-SE", true
	default:
		return "", "", false
	}
}

func osmCinemaURL(code string) string {
	query := `[out:json][timeout:15];area["ISO3166-2"="` + code + `"]["boundary"="administrative"]->.p;nwr["amenity"="cinema"](area.p);out tags;`
	return osmCinemaEndpoint + "?" + url.Values{"data": {query}}.Encode()
}

type osmCinemaElement struct {
	Type string            `json:"type"`
	ID   int64             `json:"id"`
	Tags map[string]string `json:"tags"`
}

type osmCinemaSnapshot struct {
	Remark   string             `json:"remark"`
	Elements []osmCinemaElement `json:"elements"`
	OSM3S    struct {
		Timestamp time.Time `json:"timestamp_osm_base"`
	} `json:"osm3s"`
}

func parseOSMCinemas(data []byte, province string, now time.Time) (feedResult, error) {
	var snapshot osmCinemaSnapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return feedResult{}, err
	}
	// Partial or unexpectedly empty snapshots must not withdraw previous venues.
	if snapshot.Remark != "" || len(snapshot.Elements) == 0 || len(snapshot.Elements) > 250 ||
		snapshot.OSM3S.Timestamp.IsZero() || snapshot.OSM3S.Timestamp.After(now.Add(time.Hour)) ||
		snapshot.OSM3S.Timestamp.Before(now.Add(-7*24*time.Hour)) {
		return feedResult{}, errors.New("OSM cinema snapshot empty, partial, excessive or stale")
	}
	result := feedResult{completeSnapshot: true, sourceUpdatedAt: &snapshot.OSM3S.Timestamp, attribution: osmCinemaAttribution}
	seen := map[string]bool{}
	for _, entry := range snapshot.Elements {
		tags := entry.Tags
		if entry.ID <= 0 || tags["amenity"] != "cinema" || tags["disused"] == "yes" || tags["abandoned"] == "yes" || tags["access"] == "private" {
			continue
		}
		switch entry.Type {
		case "node", "way", "relation":
		default:
			continue
		}
		name := plainText(tags["name"], 240)
		if name == "" {
			continue
		}
		objectURL := fmt.Sprintf("https://www.openstreetmap.org/%s/%d", entry.Type, entry.ID)
		if seen[objectURL] {
			continue
		}
		seen[objectURL] = true
		town := plainText(tags["addr:city"], 120)
		if town == "" {
			town = plainText(tags["addr:town"], 120)
		}
		address := plainText(strings.TrimSpace(tags["addr:street"]+" "+tags["addr:housenumber"]), 240)
		if address == "" {
			address = name
		}
		// Website tags are community-provided and not verified. Never fetch
		// them automatically or label them as official.
		website := ""
		for _, raw := range []string{tags["website"], tags["contact:website"]} {
			link, err := url.Parse(strings.TrimSpace(raw))
			if err == nil && link.Scheme == "https" && strings.Contains(link.Hostname(), ".") && link.User == nil && link.Port() == "" {
				website = link.String()
				break
			}
		}
		result.items = append(result.items, Item{Kind: "actividad", URL: objectURL, Title: name, Province: province,
			Municipality: town, Venue: address, Category: "cine", Website: website, Summary: "Recinto localizado en el mapa colaborativo. Pendiente de verificar actividad y cartelera."})
	}
	if len(result.items) == 0 {
		return feedResult{}, errors.New("no recognizable named cinema venues in OSM snapshot")
	}
	return result, nil
}

func fetchOSMCinemas(ctx context.Context, client *http.Client, source Source) (feedResult, error) {
	province, code, ok := osmCinemaProvince(source.ID)
	if !ok || source.FeedURL != osmCinemaURL(code) {
		return feedResult{}, errors.New("invalid OSM cinema source")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source.FeedURL, nil)
	if err != nil {
		return feedResult{}, err
	}
	req.Header.Set("User-Agent", "PlanToGo-Radar/0.5 (+https://github.com/WolcenOn/PlanToGo)")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return feedResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return feedResult{}, fmt.Errorf("OSM cinema directory returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFeedBytes+1))
	if err != nil {
		return feedResult{}, err
	}
	if len(data) > maxFeedBytes {
		return feedResult{}, errors.New("OSM cinema response exceeds size limit")
	}
	return parseOSMCinemas(data, province, time.Now())
}
