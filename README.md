# Harvester ![Running CI](https://github.com/beatlabs/harvester/workflows/Running%20CI/badge.svg) [![codecov](https://codecov.io/gh/beatlabs/harvester/branch/master/graph/badge.svg)](https://codecov.io/gh/beatlabs/harvester) [![Go Report Card](https://goreportcard.com/badge/github.com/beatlabs/harvester)](https://goreportcard.com/report/github.com/beatlabs/harvester) [![Go Reference](https://pkg.go.dev/badge/github.com/beatlabs/harvester.svg)](https://pkg.go.dev/github.com/beatlabs/harvester) ![GitHub release](https://img.shields.io/github/release/beatlabs/harvester.svg) [![FOSSA Status](https://app.fossa.com/api/projects/git%2Bgithub.com%2Fbeatlabs%2Fharvester.svg?type=shield&issueType=license)](https://app.fossa.com/projects/git%2Bgithub.com%2Fbeatlabs%2Fharvester?ref=badge_shield&issueType=license)

`Harvester` is a configuration library which helps setting up and monitoring configuration values in order to dynamically
reconfigure your application.

Configuration can be obtained from the following sources:

- Seed values, are hard-coded values into your configuration struct
- Environment values, are obtained from the environment
- Flag values, are obtained from CLI flags with the form `-flag=value`
- File internals in local storage. Only text files are supported, don't use it for binary.
- Consul, which is used to get initial values and to monitor them for changes
- Redis, which is used to get initial values and to monitor them for changes

The seeding order is fixed: seed, environment, file, Consul, Redis, then CLI flags. Each later source overrides an earlier value when it provides one. Consul and Redis seeders and monitors are optional and are used only when the corresponding options are supplied.

`Harvester` expects a go structure with tags which defines one or more of the above like the following:

```go
type Config struct {
    IndexName      sync.String          `seed:"customers-v1"`
    CacheRetention sync.Int64           `seed:"86400" env:"ENV_CACHE_RETENTION_SECONDS"`
    LogLevel       sync.String          `seed:"DEBUG" flag:"loglevel"`
    Signature      sync.String          `file:"signature.txt"`
    Sandbox        sync.Bool            `seed:"true" env:"ENV_SANDBOX" consul:"/config/sandbox-mode"`
    AccessToken    sync.Secret          `seed:"defaultaccesstoken" env:"ENV_ACCESS_TOKEN" consul:"/config/access-token"`
    WorkDuration   sync.TimeDuration    `seed:"1s" env:"ENV_WORK_DURATION" consul:"/config/work-duration"`
    OpeningBalance sync.Float64         `seed:"0.0" env:"ENV_OPENING_BALANCE" redis:"opening-balance"`
}
```

The above defines the following fields:

- IndexName, which will be seeded with the value `customers-v1`
- CacheRetention, which will be seeded with the value `86400`, and if it exists, overridden with whatever value the env var `ENV_CACHE_RETENTION_SECONDS` holds
- LogLevel, which will be seeded with the value `DEBUG`, and if it exists, overridden with whatever value the flag `loglevel` holds
- Sandbox, which will be seeded with the value `true`, and if exists, overridden with whatever value the env var `ENV_SANDBOX` holds and then from Consul if the consul seeder and/or watcher are provided.
- WorkDuration, which will be seeded with the value `1s`, and if exists, overridden with whatever value the env var `ENV_WORK_DURATION` holds and then from Consul if the consul seeder and/or watcher are provided.
- OpeningBalance, which will be seeded with the value `0.0`, and if it exists, overridden with whatever value the env var `ENV_OPENING_BALANCE` holds and then from Redis if the Redis seeder and/or watcher are provided.

The fields have to be one of the types that the sync package supports in order to allow concurrent read and write to the fields. The following types are supported:

- sync.String, allows for concurrent string manipulation
- sync.Int64, allows for concurrent int64 manipulation
- sync.Float64, allows for concurrent float64 manipulation
- sync.Bool, allows for concurrent bool manipulation
- sync.Secret, allows for concurrent secret manipulation. Secrets can only be strings
- sync.TimeDuration, allows for concurrent time.duration manipulation.
- sync.Regexp, allows for concurrent *regexp.Regexp manipulation.
- sync.StringMap, allows for concurrent map[string]string manipulation.
- sync.StringSlice, allows for concurrent []string manipulation.

For sensitive configuration (passwords, tokens, etc.) that shouldn't be printed in log, you can use the `Secret` flavor of `sync` types. If one of these is selected, then at harvester log instead of the real value the text `***` will be displayed.

`Harvester` has a seeding phase and an optional monitoring phase.

## Seeding phase
  
- Apply the seed tag value, if present
- Apply the value contained in the env var, if present
- Apply the value contained in the file, if present
- Apply the value returned from Consul, if present and harvester is setup to seed from consul
- Apply the value returned from Redis, if present and harvester is setup to seed from Redis
- Apply the value contained in the CLI flags, if present

Conditions where seeding fails:

- If at the end of the seeding phase one or more fields have not been seeded
- If the seed value is invalid

Errors reading optional sources are logged and the previous source value remains in place. A field still fails seeding when no source successfully provides a value. Context-aware Consul and Redis getters stop when the context passed to `Harvest` is cancelled.

### Seeder

`Harvester` allows the creation of custom getters which are used by the seeder and implement the following interface:

```go
type Getter interface {
    Get(key string) (*string, uint64, error)
}
```

Seed, environment, file, and flag tags are supported by default. Consul and Redis getters are configured when creating a `Harvester` with the builder. Custom getters can optionally implement the context-aware form:

```go
type ContextGetter interface {
    GetContext(context.Context, string) (*string, uint64, error)
}
```

## Monitoring phase
  
- Monitor a key and apply if tag key matches (Consul and Redis)
- Monitor a key-prefix and apply if tag key matches (Consul only)

### Monitor

`Harvester` allows for dynamically changing the config value by monitoring a source. The following sources are available:

- Consul, which supports monitoring for keys and key-prefixes.
- Redis, which supports polling keys for changes.

This feature has to be set up when creating a `Harvester` with the builder. Monitoring stops when the context passed to `Harvest` is cancelled. Watchers publish batches of changes to the internal monitor and do not own or close the notification channel supplied to `New`.

## Builder

The `Harvester` builder pattern is used to create a `Harvester` instance. The builder supports setting up:

- Consul seed, for setting up seeding from Consul
- Consul monitor, for setting up monitoring from Consul
- Redis seed, for setting up seeding from Redis
- Redis monitor, for setting up monitoring from Redis

```go
     h, err := harvester.New(&cfg, chNotify,
        harvester.WithConsulSeed(consulAddress, consulDC, consulToken, 0),
        harvester.WithConsulMonitor(consulAddress, consulDC, consulToken, 0),
        harvester.WithRedisSeed(redisClient),
        harvester.WithRedisMonitor(redisClient, 200*time.Millisecond),
    )    
```

The above snippet sets up a `Harvester` instance with Consul and Redis seed and monitor.

## Consul

Consul has support for versioning (`ModifyIndex`) which allows us to change the value only if the version is higher than the one currently.

## Examples

Head over to [examples](examples) readme on how to use harvester

## How to Contribute

See [Contribution Guidelines](CONTRIBUTE.md).

## Code of conduct

Please note that this project is released with a [Contributor Code of Conduct](https://www.contributor-covenant.org/adopters). By participating in this project and its community you agree to abide by those terms.
