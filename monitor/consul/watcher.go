// Package consul handles the monitor capabilities of harvester using Consul.
package consul

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"time"

	"github.com/beatlabs/harvester/change"
	"github.com/beatlabs/harvester/config"
	"github.com/hashicorp/consul/api"
	"github.com/hashicorp/consul/api/watch"
)

const (
	keyType       = "key"
	keyPrefixType = "keyprefix"
)

// Item definition.
type Item struct {
	tp     string
	key    string
	prefix string
}

// NewKeyItem creates a new key watch item for the watcher.
func NewKeyItem(key string) Item {
	return Item{tp: keyType, key: key}
}

// NewKeyItemWithPrefix creates a new key item for a given key and prefix.
func NewKeyItemWithPrefix(key, prefix string) Item {
	return Item{tp: keyType, key: key, prefix: prefix}
}

// NewPrefixItem creates a prefix key watch item for the watcher.
func NewPrefixItem(key string) Item {
	return Item{tp: keyPrefixType, key: key}
}

// Watcher of Consul changes.
type Watcher struct {
	cl    *api.Client
	dc    string
	token string
	pp    []*watch.Plan
	ii    []Item
}

// New creates a new watcher.
func New(addr, dc, token string, timeout time.Duration, ii ...Item) (*Watcher, error) {
	if addr == "" {
		return nil, errors.New("address is empty")
	}
	if len(ii) == 0 {
		return nil, errors.New("items are empty")
	}
	cfg := api.DefaultConfig()
	cfg.Address = addr
	if timeout > 0 {
		cfg.WaitTime = timeout
	}

	cl, err := api.NewClient(cfg)
	if err != nil {
		return nil, err
	}
	return &Watcher{cl: cl, dc: dc, token: token, ii: ii}, nil
}

// Watch key and prefixes for changes.
func (w *Watcher) Watch(ctx context.Context, ch chan<- []*change.Change) error {
	if ctx == nil {
		return errors.New("context is nil")
	}
	if ch == nil {
		return errors.New("change channel is nil")
	}
	plans := make([]*watch.Plan, 0, len(w.ii))
	for _, i := range w.ii {
		var pl *watch.Plan
		var err error
		switch i.tp {
		case keyType:
			pl, err = w.createKeyPlanWithPrefix(ctx, i.key, i.prefix, ch)
		case keyPrefixType:
			pl, err = w.createKeyPrefixPlan(ctx, i.key, ch)
		default:
			return fmt.Errorf("unsupported watch item type %q", i.tp)
		}
		if err != nil {
			return err
		}
		plans = append(plans, pl)
	}

	w.pp = append(w.pp, plans...)
	for idx, pl := range plans {
		item := w.ii[idx]
		go func(plan *watch.Plan, tp, key string) {
			err := plan.RunWithClientAndHclog(w.cl, logger)
			if err != nil {
				slog.Error("plan failed", "plan", tp, "key", key, "err", err)
			} else {
				slog.Debug("plan stopped", "plan", tp, "key", key)
			}
		}(pl, item.tp, item.key)
	}
	go func() {
		<-ctx.Done()
		for _, pl := range plans {
			pl.Stop()
		}
		slog.Debug("all watch plans have been stopped")
	}()

	return nil
}

func (w *Watcher) createKeyPlanWithPrefix(ctx context.Context, key, prefix string, ch chan<- []*change.Change) (*watch.Plan, error) {
	pl, err := w.getPlan(keyType, path.Join(prefix, key))
	if err != nil {
		return nil, err
	}
	pl.Handler = func(_ uint64, data any) {
		if data == nil {
			return
		}
		pair, ok := data.(*api.KVPair)
		if !ok {
			slog.Error("data is not a kv pair", "data", data)
		} else {
			select {
			case ch <- []*change.Change{change.New(config.SourceConsul, key, string(pair.Value), pair.ModifyIndex)}:
			case <-ctx.Done():
			}
		}
	}
	slog.Debug("plan created", keyType, key)
	return pl, nil
}

func (w *Watcher) createKeyPrefixPlan(ctx context.Context, keyPrefix string, ch chan<- []*change.Change) (*watch.Plan, error) {
	pl, err := w.getPlan(keyPrefixType, keyPrefix)
	if err != nil {
		return nil, err
	}
	pl.Handler = func(_ uint64, data any) {
		if data == nil {
			return
		}
		pp, ok := data.(api.KVPairs)
		if !ok {
			slog.Error("data is not a kv pairs", "data", data)
		} else {
			cc := make([]*change.Change, len(pp))
			for i := range pp {
				cc[i] = change.New(config.SourceConsul, pp[i].Key, string(pp[i].Value), pp[i].ModifyIndex)
			}
			select {
			case ch <- cc:
			case <-ctx.Done():
			}
		}
	}
	slog.Debug("plan created", "keyPrefix", keyPrefix)
	return pl, nil
}

func (w *Watcher) getPlan(tp, key string) (*watch.Plan, error) {
	params := map[string]any{}
	params["datacenter"] = w.dc
	params["token"] = w.token
	if tp == keyType {
		params[keyType] = key
	} else {
		params["prefix"] = key
	}
	params["type"] = tp
	return watch.Parse(params)
}
