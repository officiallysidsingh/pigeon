# Development

pigeon supports Linux and macOS.

## Prerequisites

- Go 1.27.4 or newer (see `go.mod`).
- [golangci-lint](https://golangci-lint.run) v2.15.0 for `make lint`.
- `govulncheck`, installed with `make tools`, for `make vuln`.

## Make targets

| Target            | What it does                                                        |
| ----------------- | ------------------------------------------------------------------- |
| `make tools`      | Installs `govulncheck` at the pinned version.                       |
| `make build`      | Builds `bin/pigeon`; set `VERSION=...` to stamp the version.        |
| `make run`        | Builds, then runs `bin/pigeon`.                                     |
| `make test`       | Runs all tests with the race detector.                              |
| `make coverage`   | Runs the tests and fails unless `./internal/...` has 100% coverage. |
| `make fmt-check`  | Fails when a Go file is not `gofmt`-formatted.                      |
| `make lint`       | Runs `fmt-check`, `go vet` and `golangci-lint`.                     |
| `make tidy-check` | Fails when `go.mod` or `go.sum` are not tidy.                       |
| `make vuln`       | Scans dependencies with `govulncheck`.                              |
| `make clean`      | Removes `bin/` and `coverage.out`.                                  |

## Layout

- `cmd/pigeon`: the binary entry point.
- `internal/buildinfo`: version, commit and build date reporting.
- `scripts/check-coverage.sh`: the 100% coverage gate used by `make coverage`.

Coverage is measured over `./internal/...`; `cmd/pigeon` is not counted. The
exclusions for test-support and generated code live in
`scripts/check-coverage.sh`.
