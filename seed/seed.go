// Package seed handles seeding config values.
package seed

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/beatlabs/harvester/config"
)

// Getter interface for fetching a value for a specific key.
type Getter interface {
	Get(key string) (*string, uint64, error)
}

// ContextGetter optionally supports cancellation while fetching a value.
type ContextGetter interface {
	GetContext(context.Context, string) (*string, uint64, error)
}

// Param parameters for setting a getter for a specific source.
type Param struct {
	src    config.Source
	getter Getter
}

// NewParam constructor.
func NewParam(src config.Source, getter Getter) (*Param, error) {
	if getter == nil {
		return nil, errors.New("getter is nil")
	}
	return &Param{src: src, getter: getter}, nil
}

// Seeder handles initializing the configuration value.
type Seeder struct {
	getters map[config.Source]Getter
}

// New constructor.
func New(pp ...Param) *Seeder {
	gg := make(map[config.Source]Getter)
	for _, p := range pp {
		gg[p.src] = p.getter
	}
	return &Seeder{getters: gg}
}

type fieldMap map[*config.Field]bool

type flagInfo struct {
	key   string
	field *config.Field
	value *string
}

// Seed the provided config with values for their sources.
func (s *Seeder) Seed(cfg *config.Config) error {
	return s.SeedContext(context.Background(), cfg)
}

// SeedContext initializes configuration values and propagates cancellation to
// context-aware getters. Getters that only implement Getter retain the legacy
// behavior and cannot be interrupted while they are running.
func (s *Seeder) SeedContext(ctx context.Context, cfg *config.Config) error {
	if ctx == nil {
		return errors.New("context is nil")
	}
	if cfg == nil {
		return errors.New("config is nil")
	}

	seeded := make(fieldMap, len(cfg.Fields))
	flagSet := flag.NewFlagSet("Harvester flags", flag.ContinueOnError)

	var flagInfos []*flagInfo
	for _, f := range cfg.Fields {
		if err := ctx.Err(); err != nil {
			return err
		}
		seeded[f] = false

		err := processSeedField(ctx, f, seeded)
		if err != nil {
			return err
		}

		err = processEnvField(ctx, f, seeded)
		if err != nil {
			return err
		}

		fi, ok := processFlagField(f, flagSet)
		if ok {
			flagInfos = append(flagInfos, fi)
		}

		err = processFileField(ctx, f, seeded)
		if err != nil {
			return err
		}

		err = s.processConsulField(ctx, f, seeded)
		if err != nil {
			return err
		}

		err = s.processRedisField(ctx, f, seeded)
		if err != nil {
			return err
		}
	}

	err := processFlags(ctx, flagInfos, flagSet, seeded)
	if err != nil {
		return err
	}

	return evaluateSeedMap(seeded)
}

func processSeedField(ctx context.Context, f *config.Field, seedMap fieldMap) error {
	val, ok := f.Sources()[config.SourceSeed]
	if !ok {
		return nil
	}
	err := f.SetContext(ctx, val, 0)
	if err != nil {
		return err
	}
	slog.Debug("seed applied", "value", f, "name", f.Name())
	seedMap[f] = true
	return nil
}

func processEnvField(ctx context.Context, f *config.Field, seedMap fieldMap) error {
	key, ok := f.Sources()[config.SourceEnv]
	if !ok {
		return nil
	}
	val, ok := os.LookupEnv(key)
	if !ok {
		if seedMap[f] {
			slog.Debug("env var did not exist", "key", key, "name", f.Name())
		} else {
			slog.Debug("env var did not exist and no seed value provided", "key", key, "name", f.Name())
		}
		return nil
	}
	if val == "" {
		if seedMap[f] {
			slog.Debug("env var was empty", "key", key, "name", f.Name())
		} else {
			slog.Debug("env var was empty and no seed value provided", "key", key, "name", f.Name())
		}
		return nil
	}

	err := f.SetContext(ctx, val, 0)
	if err != nil {
		return err
	}
	slog.Debug("env var applied", "value", f, "name", f.Name())
	seedMap[f] = true
	return nil
}

func processFileField(ctx context.Context, f *config.Field, seedMap fieldMap) error {
	key, ok := f.Sources()[config.SourceFile]
	if !ok {
		return nil
	}

	body, err := os.ReadFile(key)
	if err != nil {
		slog.Error("failed to read file", "file", key, "name", f.Name(), "err", err)
		return nil
	}

	err = f.SetContext(ctx, strings.TrimRight(string(body), "\r\n"), 0)
	if err != nil {
		return err
	}

	slog.Debug("file based var applied", "value", f, "field", f.Name())
	seedMap[f] = true
	return nil
}

func (s *Seeder) processConsulField(ctx context.Context, f *config.Field, seedMap fieldMap) error {
	key, ok := f.Sources()[config.SourceConsul]
	if !ok {
		return nil
	}
	gtr, ok := s.getters[config.SourceConsul]
	if !ok {
		return errors.New("consul getter required")
	}
	value, version, err := get(ctx, gtr, key)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		slog.Error("failed to get consul", "key", key, "field", f.Name(), "err", err)
		return nil
	}
	if value == nil {
		slog.Debug("consul key does not exist", "key", key, "field", f.Name())
		return nil
	}
	err = f.SetContext(ctx, *value, version)
	if err != nil {
		return err
	}
	slog.Debug("consul value applied", "value", f, "field", f.Name())
	seedMap[f] = true
	return nil
}

func (s *Seeder) processRedisField(ctx context.Context, f *config.Field, seedMap fieldMap) error {
	key, ok := f.Sources()[config.SourceRedis]
	if !ok {
		return nil
	}
	gtr, ok := s.getters[config.SourceRedis]
	if !ok {
		return errors.New("redis getter required")
	}
	value, version, err := get(ctx, gtr, key)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		slog.Error("failed to get redis", "key", key, "field", f.Name(), "err", err)
		return nil
	}
	if value == nil {
		slog.Debug("redis key does not exist", "key", key, "field", f.Name())
		return nil
	}
	err = f.SetContext(ctx, *value, version)
	if err != nil {
		return err
	}
	slog.Debug("redis value applied", "value", f, "field", f.Name())
	seedMap[f] = true
	return nil
}

func get(ctx context.Context, getter Getter, key string) (*string, uint64, error) {
	if contextGetter, ok := getter.(ContextGetter); ok {
		return contextGetter.GetContext(ctx, key)
	}
	return getter.Get(key)
}

func processFlagField(f *config.Field, flagSet *flag.FlagSet) (*flagInfo, bool) {
	key, ok := f.Sources()[config.SourceFlag]
	if !ok {
		return nil, false
	}
	var val string
	flagSet.StringVar(&val, key, "", "")
	return &flagInfo{key, f, &val}, true
}

func processFlags(ctx context.Context, infos []*flagInfo, flagSet *flag.FlagSet, seedMap fieldMap) error {
	if len(infos) == 0 {
		return nil
	}

	if !flagSet.Parsed() {
		if err := parseFlags(infos, flagSet); err != nil {
			return err
		}
	}

	for _, info := range infos {
		hasFlag := false
		flagSet.Visit(func(f *flag.Flag) {
			if f.Name == info.key {
				hasFlag = true
				return
			}
		})
		if hasFlag && info.value != nil {
			err := info.field.SetContext(ctx, *info.value, 0)
			if err != nil {
				return err
			}
			slog.Debug("flag value applied", "value", info.field, "field", info.field.Name())
			seedMap[info.field] = true
		} else {
			slog.Debug("flag var did not exist", "key", info.key, "field", info.field.Name())
		}
	}
	return nil
}

func parseFlags(infos []*flagInfo, flagSet *flag.FlagSet) error {
	// Set the flagSet output to something that will not be displayed, otherwise in case of an error
	// it will display the usage, which we don't want.
	flagSet.SetOutput(io.Discard)

	// Build a set of flags we care about
	harvesterFlags := make(map[string]bool)
	for _, info := range infos {
		harvesterFlags[info.key] = true
	}

	// Filter os.Args to only include flags that harvester defines
	var filteredArgs []string
	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		if len(arg) == 0 || arg[0] != '-' {
			continue
		}

		// Extract flag name (handle -flag=value and -flag value formats)
		flagName := arg[1:]
		if len(flagName) == 0 {
			continue
		}
		if flagName[0] == '-' {
			flagName = flagName[1:] // handle --flag
		}
		// Split on = to get the flag name
		if idx := strings.IndexByte(flagName, '='); idx >= 0 {
			flagName = flagName[:idx]
		}

		// Only include flags that harvester cares about
		if harvesterFlags[flagName] {
			filteredArgs = append(filteredArgs, arg)
			// If this flag doesn't use = format and has a value in the next arg, include it.
			// The flag package accepts values beginning with '-' (for example, -5).
			if !strings.Contains(arg, "=") && i+1 < len(args) {
				i++
				filteredArgs = append(filteredArgs, args[i])
			}
		}
	}

	// Parse only the flags we care about
	return flagSet.Parse(filteredArgs)
}

func evaluateSeedMap(seedMap fieldMap) error {
	var errs []error
	for f, seeded := range seedMap {
		if !seeded {
			errs = append(errs, fmt.Errorf("field %s not seeded", f.Name()))
		}
	}
	return errors.Join(errs...)
}
