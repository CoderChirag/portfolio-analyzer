package db

import (
	"coderchirag/folio-tracker/lib/config"
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
)

type TimezoneInfo struct {
	SessionTimeZone string    `db:"session_time_zone"`
	Now             time.Time `db:"now"`
	UTCNow          time.Time `db:"utc_now"`
}

func Connect(dsn string, poolSize int) (*sqlx.DB, error) {
	db, err := sqlx.Connect("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("db connect: %w", err)
	}
	db.SetMaxOpenConns(poolSize)
	db.SetMaxIdleConns(poolSize / 2)
	return db, nil
}

// VerifyUTC checks that the MySQL session runs in UTC, so DB-generated
// timestamps (CURRENT_TIMESTAMP defaults, NOW()) match Go-written ones.
func VerifyUTC(ctx context.Context, db *sqlx.DB) (TimezoneInfo, error) {
	var tz TimezoneInfo
	err := db.GetContext(ctx, &tz, `
					SELECT @@session.time_zone AS session_time_zone,
								 NOW(3)              AS now,
								 UTC_TIMESTAMP(3)    AS utc_now`)
	if err != nil {
		return tz, fmt.Errorf("verify timezone: %w", err)
	}
	if !tz.Now.Equal(tz.UTCNow) {
		return tz, fmt.Errorf(
			"mysql session time_zone is %q: NOW()=%s but UTC_TIMESTAMP()=%s; add time_zone='+00:00' to the DSN",
			tz.SessionTimeZone, tz.Now.Format(time.RFC3339Nano), tz.UTCNow.Format(time.RFC3339Nano))
	}
	return tz, nil
}

func EnsureDB(cfg *config.Config) *sqlx.DB {
	dsn := (&mysql.Config{
		User:                 cfg.DbFolioUser,
		Passwd:               cfg.DbFolioPassword,
		Net:                  "tcp",
		Addr:                 net.JoinHostPort(cfg.DbHost, cfg.DbPort),
		DBName:               cfg.DbName,
		ParseTime:            true,
		Loc:                  time.UTC,
		Params:               map[string]string{"time_zone": "'+00:00'"},
		AllowNativePasswords: true,
	}).FormatDSN()
	sqlDB, err := Connect(dsn, cfg.DbPoolSize)
	if err != nil {
		slog.Error("open db connection", "err", err)
		os.Exit(1)
	}
	return sqlDB
}

func VerifyDB(sqlDB *sqlx.DB) {
	tz, err := VerifyUTC(context.Background(), sqlDB)
	if err != nil {
		slog.Error("verify db utc", "err", err)
		os.Exit(1)
	}

	slog.Info(fmt.Sprintf("mysql time_zone=%s now=%s utc=%s",
		tz.SessionTimeZone, tz.Now.Format(time.RFC3339Nano), tz.UTCNow.Format(time.RFC3339Nano)))

	if err := sqlDB.Ping(); err != nil {
		slog.Error("ping db connection", "err", err)
		os.Exit(1)
	}
}

// WithTx runs fn in a transaction: commit if fn returns nil, otherwise roll back.
// A panic also rolls back, then continues.
func WithTx(ctx context.Context, db *sqlx.DB, fn func(tx *sqlx.Tx) error) (err error) {
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}

	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	if err = fn(tx); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}
