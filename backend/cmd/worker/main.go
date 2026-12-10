package worker

import (
	"coderchirag/folio-tracker/lib/config"
	"coderchirag/folio-tracker/lib/db"
	"coderchirag/folio-tracker/lib/db/repository"
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
)

func Main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level:     slog.LevelDebug,
		AddSource: true,
	})))

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()

	cfg, err := config.Load()
	if err != nil {
		fatal("config parsing failed", err)
	}

	sqlDB := db.EnsureDB(cfg)
	defer sqlDB.Close()
	db.VerifyDB(sqlDB)

	repository.UseSchema("")

	repos := getRepos(sqlDB, db.SystemClock)
	reg := getRegistries(ctx, repos)
	handlers := getHandlers(sqlDB, reg, repos)

	s := getScheduler(sqlDB, repos, handlers)
	s.Run(ctx)
}

func fatal(msg string, err error) {
	slog.Error(msg, "err", err)
	os.Exit(1)
}
