package main

import (
	"testing"
	"time"
)

// CI also executes this binary in Alpine without the system tzdata package,
// matching the production runtime image rather than the developer's host.
func TestMadridTimezone(t *testing.T) {
	zone, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		month  time.Month
		offset int
	}{
		{time.January, 3600},
		{time.July, 7200},
	} {
		_, offset := time.Date(2027, tc.month, 1, 12, 0, 0, 0, zone).Zone()
		if offset != tc.offset {
			t.Fatalf("unexpected Madrid offset in %s: %d", tc.month, offset)
		}
	}
}
