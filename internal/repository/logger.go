package repository

import (
	"fmt"
	"log/slog"
	"time"

	"gorm.io/gorm/logger"
)

// slowQueryThreshold is how long a query may take before it is logged.
const slowQueryThreshold = 200 * time.Millisecond

// slogWriter passes gorm's log lines to an slog.Logger at warn level.
type slogWriter struct {
	logger *slog.Logger
}

func (w slogWriter) Printf(format string, args ...any) {
	w.logger.Warn("gorm", "detail", fmt.Sprintf(format, args...))
}

// newGormLogger logs failed and slow queries through l. Query parameters are
// left out of the log, since they can hold password and token hashes.
func newGormLogger(l *slog.Logger) logger.Interface {
	return logger.New(slogWriter{logger: l}, logger.Config{
		SlowThreshold:             slowQueryThreshold,
		LogLevel:                  logger.Warn,
		IgnoreRecordNotFoundError: true,
		ParameterizedQueries:      true,
	})
}
