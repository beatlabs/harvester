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

## GitNexus

Use the `harvester` index. On a stale-index warning run `npx gitnexus analyze`
before retrying. Keep generated changes to `AGENTS.md` and `CLAUDE.md` out
of commits. Use `gitnexus_query` for unfamiliar flows and
`gitnexus_context` for symbol details.

- Before editing any symbol, run
  `gitnexus_impact({target: "symbolName", direction: "upstream"})`.
  Report direct callers, affected processes and risk to the user.
  Warn the user before proceeding on HIGH or CRITICAL risk.
- Rename symbols with `gitnexus_rename`. Never use find-and-replace.
- Before committing, run `gitnexus_detect_changes()` and verify only intended
  symbols and flows changed.
