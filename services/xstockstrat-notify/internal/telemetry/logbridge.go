package telemetry

import (
	"context"
	"log/slog"
	"os"
	"time"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel"
)

// infoFloor drops records below INFO. otelslog has no level option, so without it DEBUG is exported.
type infoFloor struct{ slog.Handler }

func (h infoFloor) Enabled(ctx context.Context, l slog.Level) bool {
	return l >= slog.LevelInfo && h.Handler.Enabled(ctx, l)
}

func (h infoFloor) WithAttrs(attrs []slog.Attr) slog.Handler {
	return infoFloor{h.Handler.WithAttrs(attrs)}
}

func (h infoFloor) WithGroup(name string) slog.Handler {
	return infoFloor{h.Handler.WithGroup(name)}
}

// WrapLogHandler fans records out to base (stdout, unchanged) and, from INFO up, to the OTLP log pipeline.
// It returns base untouched when telemetry is disabled or no LoggerProvider was installed.
//
// Once slog.SetDefault runs, the stdlib log package (the default OTel error sink) routes into the
// default slog handler, so an export failure would be exported again. The OTel error handler is
// therefore pointed at base only: failures reach stdout and never re-enter the OTLP pipeline.
func WrapLogHandler(base slog.Handler) slog.Handler {
	if os.Getenv("OTEL_ENABLED") != "true" || !logProviderInstalled.Load() {
		return base
	}
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		if err == nil || !base.Enabled(context.Background(), slog.LevelError) {
			return
		}
		rec := slog.NewRecord(time.Now(), slog.LevelError, err.Error(), 0)
		_ = base.Handle(context.Background(), rec)
	}))
	return slog.NewMultiHandler(base, infoFloor{otelslog.NewHandler(serviceName())})
}
