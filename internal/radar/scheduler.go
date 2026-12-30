package radar

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ScheduleConfig enables automatic refresh on Railway production by default.
// Explicit overrides also allow local testing or a deliberate opt-out.
func ScheduleConfig() (bool, time.Duration, error) {
	enabled := os.Getenv("RAILWAY_SERVICE_ID") != "" &&
		strings.EqualFold(strings.TrimSpace(os.Getenv("RAILWAY_ENVIRONMENT_NAME")), "production")
	if raw := strings.TrimSpace(os.Getenv("RADAR_AUTO_REFRESH")); raw != "" {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			return false, 0, fmt.Errorf("RADAR_AUTO_REFRESH must be true or false")
		}
		enabled = value
	}
	interval := 6 * time.Hour
	if raw := strings.TrimSpace(os.Getenv("RADAR_REFRESH_INTERVAL")); raw != "" {
		value, err := time.ParseDuration(raw)
		if err != nil || value < time.Hour || value > 7*24*time.Hour {
			return false, 0, fmt.Errorf("RADAR_REFRESH_INTERVAL must be a duration between 1h and 168h")
		}
		interval = value
	}
	return enabled, interval, nil
}

// Schedule checks immediately and every five minutes; each source is refreshed
// only after its configured interval has elapsed. It runs outside HTTP requests,
// does not need any paid APIs, and exits when the API's context is cancelled.
func Schedule(ctx context.Context, db *pgxpool.Pool, logger *slog.Logger, interval time.Duration) {
	logger.Info("radar automatic refresh enabled", "interval", interval.String())
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		runCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		err := RefreshDue(runCtx, db, logger, interval)
		cancel()
		if err != nil && ctx.Err() == nil {
			logger.Warn("scheduled radar refresh reported an issue", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
