package consul

import (
	"context"
	"io"
	"log"
	"log/slog"
	"os"

	"github.com/hashicorp/go-hclog"
)

var logger = &clog{}

type clog struct{}

var _ hclog.Logger = logger

func (l clog) Log(level hclog.Level, msg string, args ...any) {
	switch level {
	case hclog.NoLevel, hclog.Off:
	case hclog.Trace:
		l.Trace(msg, args...)
	case hclog.Debug:
		l.Debug(msg, args...)
	case hclog.Info:
		l.Info(msg, args...)
	case hclog.Warn:
		l.Warn(msg, args...)
	case hclog.Error:
		l.Error(msg, args...)
	}
}

func (l clog) Trace(msg string, args ...any) {
	slog.Debug(msg, args...)
}

func (l clog) Debug(msg string, args ...any) {
	slog.Debug(msg, args...)
}

func (l clog) Info(msg string, args ...any) {
	slog.Info(msg, args...)
}

func (l clog) Warn(msg string, args ...any) {
	slog.Warn(msg, args...)
}

func (l clog) Error(msg string, args ...any) {
	slog.Error(msg, args...)
}

func (l clog) IsTrace() bool {
	return slog.Default().Enabled(context.Background(), slog.LevelDebug)
}

func (l clog) IsDebug() bool {
	return slog.Default().Enabled(context.Background(), slog.LevelDebug)
}

func (l clog) IsInfo() bool {
	return slog.Default().Enabled(context.Background(), slog.LevelInfo)
}

func (l clog) IsWarn() bool {
	return slog.Default().Enabled(context.Background(), slog.LevelWarn)
}

func (l clog) IsError() bool {
	return slog.Default().Enabled(context.Background(), slog.LevelError)
}

func (l clog) ImpliedArgs() []any {
	return []any{}
}

func (l clog) With(_ ...any) hclog.Logger {
	return logger
}

func (l clog) Name() string {
	return "consul"
}

func (l clog) Named(_ string) hclog.Logger {
	return logger
}

func (l clog) ResetNamed(_ string) hclog.Logger {
	return logger
}

func (l clog) SetLevel(_ hclog.Level) {
}

func (l clog) StandardLogger(_ *hclog.StandardLoggerOptions) *log.Logger {
	return slog.NewLogLogger(slog.Default().Handler(), slog.LevelInfo)
}

func (l clog) StandardWriter(_ *hclog.StandardLoggerOptions) io.Writer {
	return os.Stderr
}

func (l clog) GetLevel() hclog.Level {
	return hclog.NoLevel
}
