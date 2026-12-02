package config

import (
	"context"
	"testing"
	"time"

	"github.com/beatlabs/harvester/sync"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testName         = "John Doe"
	testTrue         = "true"
	testInvalidValue = "XXX"
)

func TestField_Set(t *testing.T) {
	c := testConfig{}
	cfg, err := New(&c, nil)
	require.NoError(t, err)
	cfg.Fields[0].version = 2
	type args struct {
		value   string
		version uint64
	}
	tests := map[string]struct {
		field   *Field
		args    args
		wantErr bool
	}{
		"success String":            {field: cfg.Fields[0], args: args{value: testName, version: 3}, wantErr: false},
		"success Int64":             {field: cfg.Fields[1], args: args{value: "18", version: 1}, wantErr: false},
		"success Float64":           {field: cfg.Fields[2], args: args{value: "99.9", version: 1}, wantErr: false},
		"success Bool":              {field: cfg.Fields[3], args: args{value: testTrue, version: 1}, wantErr: false},
		"failure Int64":             {field: cfg.Fields[1], args: args{value: testInvalidValue, version: 1}, wantErr: true},
		"failure Float64":           {field: cfg.Fields[2], args: args{value: testInvalidValue, version: 1}, wantErr: true},
		"failure Bool":              {field: cfg.Fields[3], args: args{value: testInvalidValue, version: 1}, wantErr: true},
		"warn String version older": {field: cfg.Fields[0], args: args{value: testName, version: 2}, wantErr: false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			// for failure test cases we need to set version to 1 because we set it to 2 at the beginning of the test
			if tt.wantErr {
				tt.field.version = 0
			}
			err := tt.field.Set(tt.args.value, tt.args.version)
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestNew(t *testing.T) {
	var typedNilConfig *testConfig

	type args struct {
		cfg interface{}
	}
	tests := map[string]struct {
		args    args
		wantErr bool
	}{
		"success":                         {args: args{cfg: &testConfig{}}, wantErr: false},
		"cfg is nil":                      {args: args{cfg: nil}, wantErr: true},
		"cfg is typed nil pointer":        {args: args{cfg: typedNilConfig}, wantErr: true},
		"cfg is not pointer":              {args: args{cfg: testConfig{}}, wantErr: true},
		"cfg pointer is not struct":       {args: args{cfg: new(int)}, wantErr: true},
		"cfg field not supported":         {args: args{cfg: &testInvalidTypeConfig{}}, wantErr: true},
		"cfg duplicate consul key":        {args: args{cfg: &testDuplicateConfig{}}, wantErr: true},
		"cfg duplicate flag key":          {args: args{cfg: &testDuplicateFlagConfig{}}, wantErr: true},
		"cfg unexported tagged field":     {args: args{cfg: &testUnexportedTaggedConfig{}}, wantErr: true},
		"cfg tagged struct not supported": {args: args{cfg: &testInvalidNestedStructWithTags{}}, wantErr: true},
		"cfg nested duplicate consul key": {args: args{cfg: &testDuplicateNestedConsulConfig{}}, wantErr: true},
		"cfg nested duplicate redis key":  {args: args{cfg: &testDuplicateNestedRedisConfig{}}, wantErr: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := New(tt.args.cfg, nil)
			if tt.wantErr {
				require.Error(t, err)
				assert.Nil(t, got)
			} else {
				require.NoError(t, err)
				assert.NotNil(t, got)
				assert.Len(t, got.Fields, 7)
				assertField(t, got.Fields[0], "Name", "String",
					map[Source]string{SourceSeed: testName, SourceEnv: "ENV_NAME"})
				assertField(t, got.Fields[1], "Age", "Int64",
					map[Source]string{SourceEnv: "ENV_AGE", SourceConsul: "/config/age"})
				assertField(t, got.Fields[2], "Balance", "Float64",
					map[Source]string{SourceSeed: "99.9", SourceEnv: "ENV_BALANCE", SourceConsul: "/config/balance"})
				assertField(t, got.Fields[3], "HasJob", "Bool",
					map[Source]string{SourceSeed: testTrue, SourceEnv: "ENV_HAS_JOB", SourceConsul: "/config/has-job"})
				assertField(t, got.Fields[4], "PositionSalary", "Int64",
					map[Source]string{SourceSeed: "2000", SourceEnv: "ENV_SALARY"})
				assertField(t, got.Fields[5], "LevelOneLevelTwoDeepField", "String",
					map[Source]string{SourceSeed: "foobar"})
				assertField(t, got.Fields[6], "IsAdult", "Bool",
					map[Source]string{SourceSeed: testTrue, SourceEnv: "ENV_IS_ADULT", SourceRedis: "is-adult"})
			}
		})
	}
}

func assertField(t *testing.T, fld *Field, name, typ string, sources map[Source]string) {
	assert.Equal(t, name, fld.Name())
	assert.Equal(t, typ, fld.Type())
	assert.Equal(t, uint64(0), fld.version)
	assert.Equal(t, sources, fld.Sources())
}

func TestConfig_Set(t *testing.T) {
	c := testConfig{}
	chNotify := make(chan ChangeNotification, 1)
	cfg, err := New(&c, chNotify)
	require.NoError(t, err)
	err = cfg.Fields[0].Set(testName, 1)
	require.NoError(t, err)
	change := <-chNotify
	assert.Equal(t, "field [Name] of type [String] changed from [] to [John Doe]", change.String())
	err = cfg.Fields[1].Set("18", 1)
	require.NoError(t, err)
	change = <-chNotify
	assert.Equal(t, "field [Age] of type [Int64] changed from [0] to [18]", change.String())
	err = cfg.Fields[2].Set("99.9", 1)
	require.NoError(t, err)
	change = <-chNotify
	assert.Equal(t, "field [Balance] of type [Float64] changed from [0] to [99.9]", change.String())
	err = cfg.Fields[3].Set(testTrue, 1)
	require.NoError(t, err)
	change = <-chNotify
	assert.Equal(t, "field [HasJob] of type [Bool] changed from [false] to [true]", change.String())
	err = cfg.Fields[4].Set("6000", 1)
	require.NoError(t, err)
	change = <-chNotify
	assert.Equal(t, "field [PositionSalary] of type [Int64] changed from [0] to [6000]", change.String())
	err = cfg.Fields[5].Set("baz", 1)
	require.NoError(t, err)
	change = <-chNotify
	assert.Equal(t, "field [LevelOneLevelTwoDeepField] of type [String] changed from [] to [baz]", change.String())
	err = cfg.Fields[6].Set(testTrue, 1)
	require.NoError(t, err)
	change = <-chNotify
	assert.Equal(t, "field [IsAdult] of type [Bool] changed from [false] to [true]", change.String())
	assert.Equal(t, testName, c.Name.Get())
	assert.Equal(t, int64(18), c.Age.Get())
	assert.InDelta(t, 99.9, c.Balance.Get(), 0.01)
	assert.True(t, c.HasJob.Get())
	assert.Equal(t, int64(6000), c.Position.Salary.Get())
	assert.Equal(t, "baz", c.LevelOne.LevelTwo.DeepField.Get())
	assert.True(t, c.IsAdult.Get())
}

func TestField_SetSecretNotificationRedactsValue(t *testing.T) {
	c := struct {
		Token sync.Secret `seed:"initial"`
	}{}
	notifications := make(chan ChangeNotification, 1)
	cfg, err := New(&c, notifications)
	require.NoError(t, err)

	require.NoError(t, cfg.Fields[0].Set("super-secret", 1))
	notification := <-notifications

	assert.Equal(t, "***", notification.Previous)
	assert.Equal(t, "***", notification.Current)
	assert.NotContains(t, notification.String(), "super-secret")
}

func TestField_SetDoesNotHoldMutexWhileSendingNotification(t *testing.T) {
	c := struct {
		Value sync.String `seed:"initial"`
	}{}
	notifications := make(chan ChangeNotification)
	cfg, err := New(&c, notifications)
	require.NoError(t, err)

	firstDone := make(chan struct{})
	go func() {
		_ = cfg.Fields[0].Set("first", 1)
		close(firstDone)
	}()
	require.Eventually(t, func() bool { return c.Value.Get() == "first" }, time.Second, time.Millisecond)

	secondDone := make(chan struct{})
	go func() {
		_ = cfg.Fields[0].Set("second", 2)
		close(secondDone)
	}()
	require.Eventually(t, func() bool { return c.Value.Get() == "second" }, time.Second, time.Millisecond)

	first := <-notifications
	second := <-notifications
	assert.Equal(t, "first", first.Current)
	assert.Equal(t, "second", second.Current)
	<-firstDone
	<-secondDone
}

func TestField_SetZeroVersionPreservesExistingVersion(t *testing.T) {
	c := struct {
		Value sync.String `consul:"/config/value" flag:"value"`
	}{}
	cfg, err := New(&c, nil)
	require.NoError(t, err)

	require.NoError(t, cfg.Fields[0].Set("from-consul", 42))
	assert.Equal(t, "from-consul", c.Value.Get())
	assert.Equal(t, uint64(42), cfg.Fields[0].version)

	// Override with version 0 (e.g., CLI flag) should apply and preserve version 42.
	require.NoError(t, cfg.Fields[0].Set("from-flag", 0))
	assert.Equal(t, "from-flag", c.Value.Get())
	assert.Equal(t, uint64(42), cfg.Fields[0].version)

	// Subsequent watch event with version 42 must not overwrite the CLI flag value.
	require.NoError(t, cfg.Fields[0].Set("from-consul", 42))
	assert.Equal(t, "from-flag", c.Value.Get())

	// Newer watch event with version 43 should still apply.
	require.NoError(t, cfg.Fields[0].Set("from-consul-v43", 43))
	assert.Equal(t, "from-consul-v43", c.Value.Get())
}

func TestField_SetContext_CancelsBlockedNotification(t *testing.T) {
	c := struct {
		Value sync.String `seed:"initial"`
	}{}
	notifications := make(chan ChangeNotification)
	cfg, err := New(&c, notifications)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- cfg.Fields[0].SetContext(ctx, "updated", 1)
	}()

	require.Eventually(t, func() bool { return c.Value.Get() == "updated" }, time.Second, time.Millisecond)
	cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("SetContext remained blocked after context cancellation")
	}
}

func TestField_SetContext_NilContext(t *testing.T) {
	c := struct {
		Value sync.String `seed:"initial"`
	}{}
	cfg, err := New(&c, nil)
	require.NoError(t, err)

	err = cfg.Fields[0].SetContext(nil, "updated", 1) //nolint:staticcheck // asserting the nil-context guard
	require.EqualError(t, err, "context is nil")
}

func TestField_SourcesReturnsCopy(t *testing.T) {
	c := struct {
		Value sync.String `seed:"initial" env:"ENV_VALUE"`
	}{}
	cfg, err := New(&c, nil)
	require.NoError(t, err)

	sources := cfg.Fields[0].Sources()
	sources[SourceConsul] = "/mutated"
	_, exists := cfg.Fields[0].Sources()[SourceConsul]
	assert.False(t, exists)
}

type testNestedConfig struct {
	Salary sync.Int64 `seed:"2000" env:"ENV_SALARY"`
}

type testConfig struct {
	Name     sync.String  `seed:"John Doe" env:"ENV_NAME"`
	Age      sync.Int64   `env:"ENV_AGE" consul:"/config/age"`
	Balance  sync.Float64 `seed:"99.9" env:"ENV_BALANCE" consul:"/config/balance"`
	HasJob   sync.Bool    `seed:"true" env:"ENV_HAS_JOB" consul:"/config/has-job"`
	Position testNestedConfig
	LevelOne struct {
		LevelTwo struct {
			DeepField sync.String `seed:"foobar"`
		}
	}
	IsAdult sync.Bool `seed:"true" env:"ENV_IS_ADULT" redis:"is-adult"`
}

type testDuplicateNestedConsulConfig struct {
	Age1   sync.Int64 `env:"ENV_AGE" consul:"/config/age"`
	Nested struct {
		Age2 sync.Int64 `env:"ENV_AGE" consul:"/config/age"`
	}
}

type testDuplicateNestedRedisConfig struct {
	Age1   sync.Int64 `env:"ENV_AGE" redis:"age"`
	Nested struct {
		Age2 sync.Int64 `env:"ENV_AGE" redis:"age"`
	}
}

type testInvalidTypeConfig struct {
	Balance float32 `seed:"99.9" env:"ENV_BALANCE" consul:"/config/balance"`
}

type testInvalidNestedStructWithTags struct {
	Nested testNestedConfig `seed:"foo"`
}

type testDuplicateConfig struct {
	Name sync.String `seed:"John Doe" env:"ENV_NAME"`
	Age1 sync.Int64  `env:"ENV_AGE" consul:"/config/age"`
	Age2 sync.Int64  `env:"ENV_AGE" consul:"/config/age"`
}

type testDuplicateFlagConfig struct {
	First  sync.Int64 `flag:"age"`
	Second sync.Int64 `flag:"age"`
}

type testUnexportedTaggedConfig struct {
	age sync.Int64 `seed:"1"` //nolint:unused // accessed via reflection to assert the unexported field error
}

func TestParser_ParseCfg_Nil(t *testing.T) {
	ff, err := newParser().ParseCfg(nil, nil) //nolint:staticcheck // asserting the nil-configuration guard
	assert.Nil(t, ff)
	assert.EqualError(t, err, "configuration is nil")
}
