// Package config handles config struct parsing.
package config

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"sync"
)

// Source definition.
type Source string

const (
	// SourceSeed defines a seed value.
	SourceSeed Source = "seed"
	// SourceEnv defines a value from environment variables.
	SourceEnv Source = "env"
	// SourceConsul defines a value from consul.
	SourceConsul Source = "consul"
	// SourceRedis defines a value from redis.
	SourceRedis Source = "redis"
	// SourceFlag defines a value from CLI flag.
	SourceFlag Source = "flag"
	// SourceFile defines a value from external file.
	SourceFile Source = "file"
)

var sourceTags = [...]Source{SourceSeed, SourceEnv, SourceConsul, SourceRedis, SourceFlag, SourceFile}

// CfgType represents an interface which any config field type must implement.
type CfgType interface {
	fmt.Stringer
	SetString(string) error
}

// ChangeNotification definition for a configuration change.
type ChangeNotification struct {
	Name     string
	Type     string
	Previous string
	Current  string
}

func (n ChangeNotification) String() string {
	return fmt.Sprintf("field [%s] of type [%s] changed from [%s] to [%s]", n.Name, n.Type, n.Previous, n.Current)
}

// Field definition of a config value that can change.
type Field struct {
	name        string
	tp          string
	version     uint64
	structField CfgType
	sources     map[Source]string
	chNotify    chan<- ChangeNotification
	mu          sync.Mutex // serializes field updates and version checks
	notifyMu    sync.Mutex // serializes notification delivery
}

// newField constructor.
func newField(prefix string, fld reflect.StructField, val reflect.Value, chNotify chan<- ChangeNotification) (*Field, error) {
	sf, ok := val.Addr().Interface().(CfgType)
	if !ok {
		return nil, errors.New("failed to type assert to CfgType")
	}

	f := &Field{
		name:        prefix + fld.Name,
		tp:          fld.Type.Name(),
		version:     0,
		structField: sf,
		sources:     make(map[Source]string),
		chNotify:    chNotify,
	}

	for _, tag := range sourceTags {
		value, ok := fld.Tag.Lookup(string(tag))
		if ok {
			f.sources[tag] = value
		}
	}

	return f, nil
}

// Name getter.
func (f *Field) Name() string {
	return f.name
}

// Type getter.
func (f *Field) Type() string {
	return f.tp
}

// Sources returns a copy of the field's configured sources.
func (f *Field) Sources() map[Source]string {
	return maps.Clone(f.sources)
}

// String returns string representation of field's value.
func (f *Field) String() string {
	return f.structField.String()
}

// Set the value of the field.
// A version of 0 is the override sentinel: it always applies the value, bypasses
// the version check, and preserves any existing non-zero version so later
// monitoring events with older or equal versions do not clobber the override.
// Non-zero versions (for example Consul ModifyIndex or Redis watcher versions)
// enforce the "reject older/same version" guard.
func (f *Field) Set(value string, version uint64) error {
	return f.SetContext(context.Background(), value, version)
}

// SetContext sets the value of the field and cancels notification delivery if
// ctx is done before the notification channel accepts the update.
func (f *Field) SetContext(ctx context.Context, value string, version uint64) error {
	if ctx == nil {
		return errors.New("context is nil")
	}

	f.mu.Lock()
	locked := true
	defer func() {
		if locked {
			f.mu.Unlock()
		}
	}()

	// version == 0 is the override sentinel; skip version guards and always apply.
	if version != 0 && version < f.version {
		slog.Warn("version is older than the field's", "field", f.name, "old", f.version, "new", version)
		return nil
	}

	if version != 0 && version == f.version {
		slog.Debug("version is the same as field", "field", f.name, "version", version)
		return nil
	}

	prevValue := f.structField.String()

	if err := f.structField.SetString(value); err != nil {
		return err
	}

	if version != 0 {
		f.version = version
	}
	slog.Debug("field updated", "field", f.name, "version", version)
	currentValue := f.structField.String()
	f.mu.Unlock()
	locked = false
	f.sendNotification(ctx, prevValue, currentValue)
	return nil
}

func (f *Field) sendNotification(ctx context.Context, prev string, current string) {
	if f.chNotify == nil {
		return
	}
	f.notifyMu.Lock()
	defer f.notifyMu.Unlock()
	select {
	case f.chNotify <- ChangeNotification{
		Name:     f.name,
		Type:     f.tp,
		Previous: prev,
		Current:  current,
	}:
	case <-ctx.Done():
	}
}

// Config manages configuration and handles updates on the values.
type Config struct {
	Fields []*Field
}

// New creates a new config.
func New(cfg any, chNotify chan<- ChangeNotification) (*Config, error) {
	if cfg == nil {
		return nil, errors.New("configuration is nil")
	}

	ff, err := newParser().ParseCfg(cfg, chNotify)
	if err != nil {
		return nil, err
	}

	return &Config{Fields: ff}, nil
}
