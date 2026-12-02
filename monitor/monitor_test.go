package monitor

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/beatlabs/harvester/change"
	"github.com/beatlabs/harvester/config"
	"github.com/beatlabs/harvester/sync"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew(t *testing.T) {
	cfg, err := config.New(&testConfig{}, nil)
	require.NoError(t, err)
	errCfg, err := config.New(&duplicateEnvConfig{}, nil)
	require.NoError(t, err)
	watchers := []Watcher{&testWatcher{}}
	type args struct {
		cfg *config.Config
		ww  []Watcher
	}
	tests := map[string]struct {
		args    args
		wantErr bool
	}{
		"success":        {args: args{cfg: cfg, ww: watchers}, wantErr: false},
		"missing cfg":    {args: args{cfg: nil, ww: watchers}, wantErr: true},
		"empty watchers": {args: args{cfg: cfg, ww: nil}, wantErr: true},
		"error watchers": {args: args{cfg: errCfg, ww: watchers}, wantErr: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := New(tt.args.cfg, tt.args.ww...)
			if tt.wantErr {
				require.Error(t, err)
				assert.Nil(t, got)
			} else {
				require.NoError(t, err)
				assert.NotNil(t, got)
			}
		})
	}
}

func TestNewRejectsMultipleMonitoringSources(t *testing.T) {
	cfg, err := config.New(&multiSourceConfig{}, nil)
	require.NoError(t, err)

	mon, err := New(cfg, &testWatcher{})
	assert.Nil(t, mon)
	assert.EqualError(t, err, "field Value has multiple monitoring sources: consul and redis")
}

func TestMonitor_Monitor_Error(t *testing.T) {
	cfg, err := config.New(&testConfig{}, nil)
	require.NoError(t, err)
	first := &cancelTrackingWatcher{ctxDone: make(chan struct{})}
	watchers := []Watcher{first, &testWatcher{err: true}}
	mon, err := New(cfg, watchers...)
	require.NoError(t, err)
	err = mon.Monitor(context.Background())
	require.Error(t, err)
	select {
	case <-first.ctxDone:
	case <-time.After(time.Second):
		t.Fatal("expected first watcher context to be cancelled on subsequent watcher error")
	}
}

func TestMonitor_Monitor_NilContext(t *testing.T) {
	cfg, err := config.New(&testConfig{}, nil)
	require.NoError(t, err)
	mon, err := New(cfg, &testWatcher{})
	require.NoError(t, err)
	err = mon.Monitor(nil) //nolint:staticcheck // asserting the nil-context guard
	require.EqualError(t, err, "context is nil")
}

func TestMonitor_ApplyChangeDoesNotLogRawValueOnError(t *testing.T) {
	defaultLogger := slog.Default()
	t.Cleanup(func() {
		slog.SetDefault(defaultLogger)
	})
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))

	c := &failingSecretConfig{}
	cfg, err := config.New(c, nil)
	require.NoError(t, err)
	mon, err := New(cfg, &testWatcher{})
	require.NoError(t, err)

	mon.applyChange(t.Context(), []*change.Change{
		change.New(config.SourceConsul, "/config/secret", "super-secret-invalid", 1),
	})

	assert.Contains(t, buf.String(), "failed to set value")
	assert.NotContains(t, buf.String(), "value=")
	assert.NotContains(t, buf.String(), "super-secret-invalid")
}

func TestMonitor_Monitor(t *testing.T) {
	c := &testConfig{}
	cfg, err := config.New(c, nil)
	require.NoError(t, err)
	watchers := []Watcher{&testWatcher{}}
	mon, err := New(cfg, watchers...)
	require.NoError(t, err)
	ctx, cnl := context.WithCancel(context.Background())
	err = mon.Monitor(ctx)
	require.NoError(t, err)
	// Wait for the last change of the batch: applyChange processes it sequentially,
	// so every earlier change is applied by then and cnl() cannot drop pending work.
	require.Eventually(t, func() bool { return c.NonWorkHours.Get() == 7*time.Hour }, time.Second, 10*time.Millisecond)
	cnl()
	assert.Equal(t, int64(25), c.Age.Get())
	assert.InDelta(t, 111.11, c.Balance.Get(), 0.01)
	assert.False(t, c.HasJob.Get())
	assert.Equal(t, 6*time.Hour, c.WorkHours.Get())
	assert.Equal(t, 7*time.Hour, c.NonWorkHours.Get())
}

func TestNoopMonitor_Monitor(t *testing.T) {
	require.NoError(t, NewNoop().Monitor(context.Background()))
}

type testConfig struct {
	Name         sync.String       `seed:"John Doe" env:"ENV_NAME"`
	Age          sync.Int64        `env:"ENV_AGE" consul:"/config/age"`
	Balance      sync.Float64      `seed:"99.9" env:"ENV_BALANCE" consul:"/config/balance"`
	HasJob       sync.Bool         `seed:"true" env:"ENV_HAS_JOB" consul:"/config/has-job"`
	WorkHours    sync.TimeDuration `seed:"5h" env:"ENV_WORK_HOURS" consul:"/config/work_hours"`
	NonWorkHours sync.TimeDuration `seed:"5h" env:"ENV_NON_WORK_HOURS" redis:"/config/non_work_hours"`
}

type multiSourceConfig struct {
	Value sync.String `consul:"/config/value" redis:"config/value"`
}

type duplicateEnvConfig struct {
	First  sync.String `env:"ENV_DUP"`
	Second sync.String `env:"ENV_DUP"`
}

type failingSecretType struct{}

func (*failingSecretType) String() string { return "***" }

func (*failingSecretType) SetString(string) error { return errors.New("invalid secret format") }

type failingSecretConfig struct {
	Token failingSecretType `consul:"/config/secret"`
}

type cancelTrackingWatcher struct {
	ctxDone chan struct{}
}

func (w *cancelTrackingWatcher) Watch(ctx context.Context, _ chan<- []*change.Change) error {
	go func() {
		<-ctx.Done()
		close(w.ctxDone)
	}()
	return nil
}

type testWatcher struct {
	err bool
}

func (tw *testWatcher) Watch(_ context.Context, ch chan<- []*change.Change) error {
	if tw.err {
		return errors.New("TEST")
	}
	ch <- []*change.Change{
		change.New(config.SourceConsul, "/config/age", "25", 1),
		change.New(config.SourceConsul, "/config/balance", "111.11", 1),
		change.New(config.SourceConsul, "/config/has-job", "false", 1),
		change.New(config.SourceEnv, "/config/has-job", "false", 1),
		change.New(config.SourceConsul, "/config/has-job1", "false", 1),
		change.New(config.SourceConsul, "/config/has-job", "false", 0),
		change.New(config.SourceConsul, "/config/has-job", "XXX", 2),
		change.New(config.SourceConsul, "/config/work_hours", (6 * time.Hour).String(), 2),
		change.New(config.SourceRedis, "/config/non_work_hours", (7 * time.Hour).String(), 2),
	}
	return nil
}
