// Run database migrations only (no bot). Usage: go run ./cmd/migrate
package main

import (
	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/logger"
)

func main() {
	logger.Init()
	defer logger.L.Sync()

	config.Load()
	logger.SetLevel(config.Env.LogLevel)

	if err := database.RunMigrations(); err != nil {
		logger.L.Fatalf("migrations failed: %v", err)
	}
	logger.L.Info("migrations completed successfully")
}
