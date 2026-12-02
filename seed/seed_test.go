package seed

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/beatlabs/harvester/config"
	"github.com/beatlabs/harvester/sync"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewParam(t *testing.T) {
	type args struct {
		src    config.Source
		getter Getter
	}
	tests := map[string]struct {
		args    args
		wantErr bool
	}{
		"success":        {args: args{src: config.SourceConsul, getter: &stubGetter{}}, wantErr: false},
		"missing getter": {args: args{src: config.SourceConsul, getter: nil}, wantErr: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := NewParam(tt.args.src, tt.args.getter)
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

type flagConfig interface {
	GetAge() *sync.Int64
}

type configWithSeedStruct struct {
	Age sync.Int64 `seed:"42" flag:"age"`
}

func (c *configWithSeedStruct) GetAge() *sync.Int64 { return &c.Age }

type configWithoutSeedStruct struct {
	Age sync.Int64 `flag:"age"`
}

func (c *configWithoutSeedStruct) GetAge() *sync.Int64 { return &c.Age }

func TestSeeder_Seed_Flags(t *testing.T) {
	// Each test can alter os.Args, so we need to reset it manually with their original value.
	originalArgs := make([]string, 0, len(os.Args))
	originalArgs = append(originalArgs, os.Args...)
	t.Cleanup(func() { os.Args = originalArgs })

	testCases := []struct {
		desc         string
		inputConfig  flagConfig
		extraCliArgs []string
		expectedAge  int64
		expectedErr  error
	}{
		{
			desc:         "seed with an unexpected flag",
			inputConfig:  &configWithSeedStruct{},
			extraCliArgs: []string{"-foo=bar"},
			expectedAge:  42,
			expectedErr:  nil,
		},
		{
			desc:         "seed with a default value",
			inputConfig:  &configWithSeedStruct{},
			extraCliArgs: []string{},
			expectedAge:  42,
			expectedErr:  nil,
		},
		{
			desc:         "override seed default value",
			inputConfig:  &configWithSeedStruct{},
			extraCliArgs: []string{"-age=1337"},
			expectedAge:  1337,
			expectedErr:  nil,
		},
		{
			desc:         "override seed default value with a non-compatible value",
			inputConfig:  &configWithSeedStruct{},
			extraCliArgs: []string{"-age=something"},
			expectedAge:  0,
			expectedErr:  errors.New(`strconv.ParseInt: parsing "something": invalid syntax`),
		},
		{
			desc:         "missing CLI flag without a default seed",
			inputConfig:  &configWithoutSeedStruct{},
			extraCliArgs: []string{},
			expectedAge:  0,
			expectedErr:  errors.New("field Age not seeded"),
		},
		{
			desc:         "set flag value without default seed",
			inputConfig:  &configWithoutSeedStruct{},
			extraCliArgs: []string{"-age=42"},
			expectedAge:  42,
			expectedErr:  nil,
		},
		{
			desc:         "additional flags passed to the CLI",
			inputConfig:  &configWithSeedStruct{},
			extraCliArgs: []string{"-foo=bar"},
			expectedAge:  42,
			expectedErr:  nil,
		},
		{
			desc:         "lone dash is ignored",
			inputConfig:  &configWithSeedStruct{},
			extraCliArgs: []string{"-"},
			expectedAge:  42,
			expectedErr:  nil,
		},
		{
			desc:         "double dash stops flag parsing",
			inputConfig:  &configWithSeedStruct{},
			extraCliArgs: []string{"--", "-age=1337"},
			expectedAge:  42,
			expectedErr:  nil,
		},
		{
			desc:         "negative flag value is preserved",
			inputConfig:  &configWithoutSeedStruct{},
			extraCliArgs: []string{"-age", "-5"},
			expectedAge:  -5,
			expectedErr:  nil,
		},
		{
			desc:         "missing recognized flag value returns an error",
			inputConfig:  &configWithSeedStruct{},
			extraCliArgs: []string{"-age"},
			expectedErr:  errors.New("flag needs an argument: -age"),
		},
	}
	for _, tC := range testCases {
		t.Run(tC.desc, func(t *testing.T) {
			os.Args = originalArgs
			os.Args = append(os.Args, tC.extraCliArgs...)

			seeder := New()
			cfg, err := config.New(tC.inputConfig, nil)
			require.NoError(t, err)
			err = seeder.Seed(cfg)

			if tC.expectedErr != nil {
				require.EqualError(t, err, tC.expectedErr.Error())
			} else {
				require.NoError(t, err)
				actualAge := tC.inputConfig.GetAge()
				assert.Equal(t, tC.expectedAge, actualAge.Get())
			}
		})
	}
}

func TestSeeder_Seed(t *testing.T) {
	t.Setenv("ENV_AGE", "25")
	t.Setenv("ENV_WORK_HOURS", "9h")

	consulParamSuccess, err := NewParam(config.SourceConsul, &stubGetter{})
	require.NoError(t, err)

	redisParamSuccess, err := NewParam(config.SourceRedis, &stubGetter{})
	require.NoError(t, err)

	t.Run("consul success", func(t *testing.T) {
		c := testConfig{}
		goodCfg, err := config.New(&c, nil)
		require.NoError(t, err)

		err = New(*consulParamSuccess, *redisParamSuccess).Seed(goodCfg)

		require.NoError(t, err)
		assert.Equal(t, "John Doe", c.Name.Get())
		assert.Equal(t, int64(25), c.Age.Get())
		assert.InDelta(t, 99.9, c.Balance.Get(), 0.01)
		assert.True(t, c.HasJob.Get())
		assert.Equal(t, "foobar", c.About.Get())
		assert.Equal(t, 9*time.Hour, c.WorkHours.Get())
		assert.True(t, c.IsAdult.Get())
	})

	t.Run("consul error, success", func(t *testing.T) {
		c := testConfig{}
		goodCfg, err := config.New(&c, nil)
		require.NoError(t, err)

		consulParamError, err := NewParam(config.SourceConsul, &stubGetter{err: true})
		require.NoError(t, err)

		err = New(*consulParamError, *redisParamSuccess).Seed(goodCfg)

		require.NoError(t, err)
		assert.Equal(t, "John Doe", c.Name.Get())
		assert.Equal(t, int64(25), c.Age.Get())
		assert.InDelta(t, 99.9, c.Balance.Get(), 0.1)
		assert.True(t, c.HasJob.Get())
		assert.Equal(t, "foobar", c.About.Get())
		assert.Equal(t, 9*time.Hour, c.WorkHours.Get())
		assert.True(t, c.IsAdult.Get())
	})

	t.Run("redis error, success", func(t *testing.T) {
		c := testConfig{}
		goodCfg, err := config.New(&c, nil)
		require.NoError(t, err)

		redisParamFailure, err := NewParam(config.SourceRedis, &stubGetter{err: true})
		require.NoError(t, err)

		err = New(*consulParamSuccess, *redisParamFailure).Seed(goodCfg)

		require.NoError(t, err)
		assert.Equal(t, "John Doe", c.Name.Get())
		assert.Equal(t, int64(25), c.Age.Get())
		assert.InDelta(t, 99.9, c.Balance.Get(), 0.01)
		assert.True(t, c.HasJob.Get())
		assert.Equal(t, "foobar", c.About.Get())
		assert.Equal(t, 9*time.Hour, c.WorkHours.Get())
		assert.False(t, c.IsAdult.Get())
	})

	t.Run("file not exists, success", func(t *testing.T) {
		c := &testFileDoesNotExist{}
		fileNotExistCfg, err := config.New(c, nil)
		require.NoError(t, err)

		err = New().Seed(fileNotExistCfg)

		require.NoError(t, err)
		assert.Equal(t, int64(20), c.Age.Get())
	})

	t.Run("empty env var skipped, success", func(t *testing.T) {
		t.Setenv("ENV_AGE", "")

		c := testConfig{}
		goodCfg, err := config.New(&c, nil)
		require.NoError(t, err)

		err = New(*consulParamSuccess, *redisParamSuccess).Seed(goodCfg)

		require.NoError(t, err)
		assert.Equal(t, int64(18), c.Age.Get())
	})

	t.Run("consul nil, failure", func(t *testing.T) {
		c := testConfig{}
		goodCfg, err := config.New(&c, nil)
		require.NoError(t, err)

		err = New().Seed(goodCfg)

		require.Error(t, err)
	})

	t.Run("consul missing value, failure", func(t *testing.T) {
		missingCfg, err := config.New(&testMissingValue{}, nil)
		require.NoError(t, err)

		err = New().Seed(missingCfg)

		require.Error(t, err)
	})

	t.Run("invalid int, failure", func(t *testing.T) {
		invalidIntCfg, err := config.New(&testInvalidInt{}, nil)
		require.NoError(t, err)

		err = New().Seed(invalidIntCfg)

		require.Error(t, err)
	})

	t.Run("invalid float, failure", func(t *testing.T) {
		invalidFloatCfg, err := config.New(&testInvalidFloat{}, nil)
		require.NoError(t, err)

		err = New().Seed(invalidFloatCfg)

		require.Error(t, err)
	})

	t.Run("invalid bool, failure", func(t *testing.T) {
		invalidBoolCfg, err := config.New(&testInvalidBool{}, nil)
		require.NoError(t, err)

		err = New().Seed(invalidBoolCfg)

		require.Error(t, err)
	})

	t.Run("invalid file int, failure", func(t *testing.T) {
		invalidFileIntCfg, err := config.New(&testInvalidFileInt{}, nil)
		require.NoError(t, err)

		err = New().Seed(invalidFileIntCfg)

		require.Error(t, err)
	})

	t.Run("multiple unseeded fields, errors separated by newline", func(t *testing.T) {
		cfg, err := config.New(&testMultipleUnseeded{}, nil)
		require.NoError(t, err)

		err = New().Seed(cfg)

		require.Error(t, err)
		errMsg := err.Error()
		assert.Contains(t, errMsg, "field First not seeded")
		assert.Contains(t, errMsg, "field Second not seeded")
		assert.Contains(t, errMsg, "\n")
	})
}

func TestSeeder_SeedContext_CancelledGetter(t *testing.T) {
	c := testInvalidBool{}
	cfg, err := config.New(&c, nil)
	require.NoError(t, err)

	started := make(chan struct{})
	getter := &blockingGetter{started: started}
	param, err := NewParam(config.SourceConsul, getter)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- New(*param).SeedContext(ctx, cfg)
	}()

	<-started
	cancel()
	require.ErrorIs(t, <-done, context.Canceled)
}

func TestSeeder_Seed_FileWithTrailingNewline(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, os.WriteFile("value", []byte("42\n"), 0o600))

	c := struct {
		Age sync.Int64 `file:"value"`
	}{}
	cfg, err := config.New(&c, nil)
	require.NoError(t, err)

	require.NoError(t, New().Seed(cfg))
	assert.Equal(t, int64(42), c.Age.Get())
}

func TestSeeder_SeedContext_NilContext(t *testing.T) {
	c := testConfig{}
	cfg, err := config.New(&c, nil)
	require.NoError(t, err)

	err = New().SeedContext(nil, cfg) //nolint:staticcheck // asserting the nil-context guard
	require.EqualError(t, err, "context is nil")
}

func TestSeeder_SeedContext_CancelledBeforeSeeding(t *testing.T) {
	c := testConfig{}
	cfg, err := config.New(&c, nil)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err = New().SeedContext(ctx, cfg)
	require.ErrorIs(t, err, context.Canceled)
}

func TestSeeder_SeedContext_RedisCancelledGetter(t *testing.T) {
	c := testRedisOnly{}
	cfg, err := config.New(&c, nil)
	require.NoError(t, err)

	started := make(chan struct{})
	getter := &blockingGetter{started: started}
	param, err := NewParam(config.SourceRedis, getter)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- New(*param).SeedContext(ctx, cfg)
	}()

	<-started
	cancel()
	require.ErrorIs(t, <-done, context.Canceled)
}

func TestSeeder_SeedContext_LegacyGetter(t *testing.T) {
	c := testLegacyConsul{}
	cfg, err := config.New(&c, nil)
	require.NoError(t, err)

	param, err := NewParam(config.SourceConsul, &stubGetter{})
	require.NoError(t, err)

	err = New(*param).SeedContext(t.Context(), cfg)
	require.NoError(t, err)
}

type testConfig struct {
	Name      sync.String       `seed:"John Doe"`
	Age       sync.Int64        `seed:"18" env:"ENV_AGE"`
	City      sync.String       `seed:"London" flag:"city"`
	Balance   sync.Float64      `seed:"99.9" env:"ENV_BALANCE"`
	HasJob    sync.Bool         `seed:"true" env:"ENV_HAS_JOB" consul:"/config/has-job"`
	About     sync.String       `seed:"" file:"testdata/test.txt"`
	WorkHours sync.TimeDuration `seed:"10h" flag:"workHours" env:"ENV_WORK_HOURS" consul:"/config/work_hours"`
	IsAdult   sync.Bool         `seed:"false" env:"ENV_IS_ADULT" redis:"is-adult"`
}

type testInvalidFileInt struct {
	Age sync.Int64 `file:"testdata/test.txt"`
}

type testFileDoesNotExist struct {
	Age sync.Int64 `seed:"20" file:"testdata/test_not_exist.txt"`
}

type testInvalidInt struct {
	Age sync.Int64 `seed:"XXX"`
}

type testMultipleUnseeded struct {
	First  sync.String `env:"ENV_FIRST_UNSEEDED"`
	Second sync.String `env:"ENV_SECOND_UNSEEDED"`
}

type testInvalidFloat struct {
	Balance sync.Float64 `env:"ENV_XXX"`
}

type testInvalidBool struct {
	HasJob sync.Bool `consul:"/config/XXX"`
}

type testMissingValue struct {
	HasJob sync.Bool `consul:"/config/YYY"`
}

type testRedisOnly struct {
	IsAdult sync.Bool `redis:"is-adult"`
}

type testLegacyConsul struct {
	HasJob sync.Bool `consul:"/config/has-job"`
}

type stubGetter struct {
	err bool
}

type blockingGetter struct {
	started chan struct{}
}

func (g *blockingGetter) Get(string) (*string, uint64, error) {
	return nil, 0, errors.New("legacy getter should not be called")
}

func (g *blockingGetter) GetContext(ctx context.Context, _ string) (*string, uint64, error) {
	close(g.started)
	<-ctx.Done()
	return nil, 0, ctx.Err()
}

func (tcg *stubGetter) Get(key string) (*string, uint64, error) {
	if tcg.err {
		return nil, 0, errors.New("TEST")
	}
	if key == "/config/YYY" {
		return nil, 0, nil
	}
	val := "XXX"
	if key == "/config/XXX" {
		return &val, 0, nil
	}
	if key == "/config/work_hours" {
		val := "9h"
		return &val, 0, nil
	}
	val = "true"
	return &val, 1, nil
}

func TestSeedContext_NilConfig(t *testing.T) {
	s := New()
	err := s.SeedContext(t.Context(), nil)
	require.EqualError(t, err, "config is nil")
}
