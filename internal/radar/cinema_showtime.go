package radar

import (
	"regexp"
	"strings"
	"time"
	_ "time/tzdata"
)

var singleScreeningTime = regexp.MustCompile(`(?i)^([01]?\d|2[0-3]):([0-5]\d)\s*(?:h\.?|horas?)?\.?$`)
var labelledProjectionTime = regexp.MustCompile(`(?i)(?:^|\s)([01]?\d|2[0-3]):([0-5]\d)\s+(?:horas?\s+|h\.?\s+)?proyecci[oó]n(?:\s|$)`)

// Only publish a precise session when the source explicitly states a single
// day and a single start time (or labels exactly one time as the projection).
// A range of days or hours is not evidence for a session on each date.
func agendaScreeningTime(start, end, schedule string) *time.Time {
	if start == "" || start != end {
		return nil
	}
	schedule = strings.Join(strings.Fields(schedule), " ")
	match := singleScreeningTime.FindStringSubmatch(schedule)
	if match == nil {
		matches := labelledProjectionTime.FindAllStringSubmatch(schedule, 2)
		if len(matches) != 1 {
			return nil
		}
		match = matches[0]
	}
	hour := match[1]
	if len(hour) == 1 {
		hour = "0" + hour
	}
	wall := start + "T" + hour + ":" + match[2]
	const layout = "2006-01-02T15:04"
	zone, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		return nil
	}
	t, err := time.ParseInLocation(layout, wall, zone)
	if err != nil || t.Format(layout) != wall || t.Add(time.Hour).Format(layout) == wall || t.Add(-time.Hour).Format(layout) == wall {
		return nil
	}
	return &t
}
