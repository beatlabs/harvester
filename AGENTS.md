# Harvester

## Go changes

Add unit tests for new behavior. Run `make test` for race-enabled unit tests.
After dependency changes, regenerate `vendor/` with `go mod vendor`.

[CI](.github/workflows/go.yml) runs `make lint` (Docker, vendored modules)
and `make ci`. Both check gofmt first. Lint also checks gofumpt and goimports.

Integration tests write and delete fixed keys. Before `make ci`, `make testint`
(uncached) or `make cover`, verify that local Consul (8500) and Redis (6379)
are disposable test services. If absent, start them with `make deps-start`.
Run one suite at a time across worktrees. Run `make deps-stop` afterward only
if you started the stack.

## Contributions

Follow [CONTRIBUTE.md](CONTRIBUTE.md). [Sign off](SIGNYOURWORK.md) every
commit with `git commit -s`. Address one discussed issue per
[PR](.github/PULL_REQUEST_TEMPLATE.md) and link it in the description.
Do not merge without at least two curator approvals.
