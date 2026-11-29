# Development

pigeon supports Linux and macOS.

## Prerequisites

- Go 1.27.4 or newer (see `go.mod`).
- [golangci-lint](https://golangci-lint.run) v2.15.0 for `make lint`.
- `govulncheck`, installed with `make tools`, for `make vuln`.
- [buf](https://buf.build/docs/installation) 1.75.0 for `make proto` and
  `make proto-check`.
- The code generators `protoc-gen-go` v1.36.12 and `protoc-gen-go-grpc`
  v1.6.2, installed with `make tools`. `$(go env GOPATH)/bin` must be on your
  `PATH` so `buf` finds them.

## Make targets

| Target             | What it does                                                        |
| ------------------ | ------------------------------------------------------------------- |
| `make tools`       | Installs the code generators and `govulncheck` at pinned versions.  |
| `make proto`       | Lints the proto files with `buf lint`, then runs `buf generate`.    |
| `make proto-check` | Runs `make proto` and fails if the generated code changed.          |
| `make build`       | Builds `bin/pigeon`; set `VERSION=...` to stamp the version.        |
| `make run`         | Builds, then runs `bin/pigeon`.                                     |
| `make test`        | Runs `make test-zones`, then all tests with the race detector.      |
| `make test-zones`  | Runs the store, core, engine and CLI tests with `TZ` set to `UTC`, `Asia/Kolkata` and `America/Los_Angeles`. |
| `make coverage`    | Runs `make test-zones`, then the tests, and fails unless `./internal/...` has 100% coverage. |
| `make fmt-check`   | Fails when a Go file is not `gofmt`-formatted.                      |
| `make lint`        | Runs `fmt-check`, `go vet` and `golangci-lint`.                     |
| `make tidy-check`  | Fails when `go.mod` or `go.sum` are not tidy.                       |
| `make vuln`        | Scans dependencies with `govulncheck`.                              |
| `make clean`       | Removes `bin/` and `coverage.out`.                                  |

## Layout

- `cmd/pigeon`: the binary entry point.
- `internal/buildinfo`: version, commit and build date reporting.
- `internal/tui`: the terminal interface (Bubble Tea). It reaches the
  workspace only through its `Backend` interface; the tests use an in-memory
  fake.
- `internal/rpc`: gRPC discovery by server reflection or from `.proto` files.
- `internal/rpc/rpctest`: an in-memory test gRPC server (`EchoService`) used by
  the gRPC tests.
- `api/proto/pigeon/test/v1/test.proto`: the definition of that test service.
- `scripts/check-coverage.sh`: the 100% coverage gate used by `make coverage`.

Coverage is measured over `./internal/...`; `cmd/pigeon` is not counted. The
exclusions for test-support and generated code live in
`scripts/check-coverage.sh`.

## Regenerating the test proto

The test service's Go code is generated from
`api/proto/pigeon/test/v1/test.proto` into
`internal/rpc/rpctest/testpb/pigeon/test/v1/` and committed. After editing the
proto file, run:

```sh
make tools   # once, to install the pinned generators
make proto
```

and commit the regenerated `*.pb.go` files with the change. CI runs
`make proto-check`, which fails when the committed code is out of date.
`buf.yaml` exempts `test.proto` from three request/response naming rules,
because the test service deliberately reuses messages across methods (for
example `Shape(Everything) returns (Everything)`).

## Golden files

Two interface tests, `TestGoldenEmptyWorkspace` and
`TestGoldenTreeWithSelection`, compare the screen drawn at 100×30 without
colour with `internal/tui/testdata/*.golden`. After changing how the
interface looks, regenerate them and review the diff before committing:

```sh
go test ./internal/tui -run Golden -update
git diff internal/tui/testdata
```

## Time zones

History files are named by the local date, and times read back are in the
local zone, so tests of dates and times must be right in any zone. A test
that passes only where the machine's zone is not UTC fails on CI, whose
runners use UTC. `make test-zones` (run by `make test` and `make coverage`)
runs the time-sensitive packages under `UTC`, `Asia/Kolkata` (a half-hour
offset) and `America/Los_Angeles`; edit `ZONES` in the `Makefile` to add
one. A test that needs a particular zone sets `time.Local` and restores it
when it ends. CI runs `make coverage`, so the zone runs happen there too.
