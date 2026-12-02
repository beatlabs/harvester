package consul

import (
	"bytes"
	"log/slog"
	"os"
	"testing"

	"github.com/hashicorp/go-hclog"
	"github.com/stretchr/testify/assert"
)

func Test_clog(t *testing.T) {
	defaultLogger := slog.Default()
	t.Cleanup(func() {
		slog.SetDefault(defaultLogger)
	})

	var b bytes.Buffer
	slog.SetDefault(slog.New(slog.NewTextHandler(&b, nil)))

	t.Run("configs", func(t *testing.T) {
		assert.False(t, logger.IsTrace())
		assert.False(t, logger.IsDebug())
		assert.True(t, logger.IsInfo())
		assert.True(t, logger.IsWarn())
		assert.True(t, logger.IsError())
		assert.Empty(t, logger.ImpliedArgs())
		assert.NotNil(t, logger.With(nil))
		assert.Equal(t, "consul", logger.Name())
		assert.NotNil(t, logger.Named(""))
		assert.NotNil(t, logger.ResetNamed(""))
		logger.SetLevel(hclog.Info)
		assert.NotNil(t, logger.StandardLogger(nil))
		assert.Equal(t, os.Stderr, logger.StandardWriter(nil))
		assert.Equal(t, hclog.NoLevel, logger.GetLevel())
	})

	t.Run("debug enabled", func(t *testing.T) {
		var debugBuf bytes.Buffer
		slog.SetDefault(slog.New(slog.NewTextHandler(&debugBuf, &slog.HandlerOptions{Level: slog.LevelDebug})))
		t.Cleanup(func() {
			slog.SetDefault(slog.New(slog.NewTextHandler(&b, nil)))
		})

		assert.True(t, logger.IsTrace())
		assert.True(t, logger.IsDebug())
		logger.Log(hclog.Debug, "watch update", "key", "foo")
		assert.Contains(t, debugBuf.String(), `level=DEBUG msg="watch update" key=foo`)
	})

	t.Run("off", func(t *testing.T) {
		logger.Log(hclog.Off, "ignored", "name", "One")
		assert.Empty(t, b.String())
		b.Reset()
	})

	t.Run("no level", func(t *testing.T) {
		logger.Log(hclog.NoLevel, "ignored", "name", "One")
		assert.Empty(t, b.String())
		b.Reset()
	})

	t.Run("trace", func(t *testing.T) {
		logger.Log(hclog.Trace, "trace msg", "name", "One")
		assert.Empty(t, b.String())
		b.Reset()
	})

	t.Run("debug", func(t *testing.T) {
		logger.Log(hclog.Debug, "debug msg", "name", "One")
		assert.Empty(t, b.String())
		b.Reset()
	})

	t.Run("info", func(t *testing.T) {
		logger.Log(hclog.Info, "watch info", "name", "One")
		assert.Contains(t, b.String(), `level=INFO msg="watch info" name=One`)
		b.Reset()
	})

	t.Run("warn", func(t *testing.T) {
		logger.Log(hclog.Warn, "watch warn", "name", "One")
		assert.Contains(t, b.String(), `level=WARN msg="watch warn" name=One`)
		b.Reset()
	})

	t.Run("error", func(t *testing.T) {
		logger.Log(hclog.Error, "watch error", "name", "One")
		assert.Contains(t, b.String(), `level=ERROR msg="watch error" name=One`)
		b.Reset()
	})
}
