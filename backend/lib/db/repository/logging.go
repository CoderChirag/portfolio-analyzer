package repository

import (
	"context"
	"log/slog"

	mysqldialect "github.com/go-jet/jet/v2/mysql"
)

func LogQuery(ctx context.Context, op string, stmt mysqldialect.Statement) {
	defer func() {
		if p := recover(); p != nil {
			slog.WarnContext(ctx, "stmt.DebugSql() panicked", "err", p)
			q, args := stmt.Sql()
			slog.DebugContext(ctx, "sql query", "type", op, "sql_query", q, "args", args)
		}
	}()

	if slog.Default().Enabled(ctx, slog.LevelDebug) {
		slog.DebugContext(ctx, "sql query", "type", op, "sql", stmt.DebugSql())
	}
}
