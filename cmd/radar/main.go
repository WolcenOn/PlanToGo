// Command radar refreshes the cultural catalogue once and exits (for cron).
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/WolcenOn/PlanToGo/internal/database"
	"github.com/WolcenOn/PlanToGo/internal/radar"
)

func main() {
	os.Exit(run())
}

func run() int {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	if os.Getenv("DATABASE_URL") == "" {
		logger.Error("DATABASE_URL is required")
		return 1
	}
	db, err := database.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		logger.Error("open database", "error", err)
		return 1
	}
	defer db.Close()
	// The API service applies migrations. This avoids concurrent migration races.
	if err := radar.Run(ctx, db, logger); err != nil {
		logger.Error("radar refresh", "error", err)
		return 1
	}
	return 0
}
