# Development

pigeon supports Linux and macOS. For how the code is organised see
[architecture](architecture.md).

## Prerequisites

| Tool | Version | Used for |
| --- | --- | --- |
| Go | 1.27.4 (the `go` line of `go.mod`) | everything |
| [golangci-lint](https://golangci-lint.run) | v2.15.0 (the version CI runs) | `make lint` |
| `govulncheck` | v1.10.0, installed by `make tools` | `make vuln` |
| [buf](https://buf.build/docs/installation) | 1.75.0 (the version CI runs) | `make proto`, `make proto-check` |
| `protoc-gen-go` | v1.36.12, installed by `make tools` | `make proto` |
| `protoc-gen-go-grpc` | v1.6.2, installed by `make tools` | `make proto` |
| [actionlint](https://github.com/rhysd/actionlint) | v1.7.12 (the version CI runs) | when you change `.github/workflows` |
| [vhs](https://github.com/charmbracelet/vhs), `ttyd`, `ffmpeg` | any recent | `make demo` only |

`$(go env GOPATH)/bin` must be on your `PATH`, so that `buf` finds the code
generators and you find `govulncheck`. The pinned versions are in the
`Makefile` (`PROTOC_GEN_GO_VERSION`, `PROTOC_GEN_GO_GRPC_VERSION`,
`GOVULNCHECK_VERSION`) and in `.github/workflows/ci.yaml`.

## Make targets

| Target | What it does |
| --- | --- |
| `make tools` | Installs `protoc-gen-go`, `protoc-gen-go-grpc` and `govulncheck` at pinned versions. |
| `make proto` | Lints the proto files with `buf lint`, then runs `buf generate`. |
| `make proto-check` | Runs `make proto` and fails if the generated code in `internal/rpc/rpctest/testpb` changed. |
| `make build` | Builds `bin/pigeon`; set `VERSION=...` to stamp the version. |
| `make run` | Builds, then runs `bin/pigeon`. |
| `make demo` | Records `docs/demo.gif` from `docs/demo.tape` with `vhs`; see [the demo recording](#the-demo-recording). |
| `make test` | Runs `make test-zones`, then all tests with the race detector. |
| `make test-zones` | Runs the time-sensitive packages' tests with `TZ` set to `UTC`, `Asia/Kolkata` and `America/Los_Angeles`. |
| `make coverage` | Runs `make test-zones`, then all tests with a coverage profile, and fails unless `./internal/...` has 100% statement coverage. |
| `make fmt-check` | Fails when a Go file is not `gofmt`-formatted. |
| `make lint` | Runs `make fmt-check`, `go vet ./...` and `golangci-lint run`. |
| `make tidy-check` | Fails when `go.mod` or `go.sum` are not tidy (`go mod tidy -diff`). |
| `make vuln` | Scans dependencies with `govulncheck ./...`. |
| `make clean` | Removes `bin/` and `coverage.out`. |

Before opening a pull request run `make lint`, `make test`, `make coverage`,
`make tidy-check`, `make vuln` and `make proto-check`.

## Layout

- `cmd/pigeon`: the binary entry point.
- `internal/`: the packages described in [architecture](architecture.md).
- `internal/docs`: tests that keep the documentation in step with the code.
- `api/proto/pigeon/test/v1/test.proto`: the definition of the test gRPC
  service.
- `scripts/check-coverage.sh`: the coverage gate used by `make coverage`.
- `docs/`: this documentation; `docs/demo.tape` is the demo recording script.

## Tests

Tests run with the race detector and need no network beyond the loopback
interface: HTTP tests use a local test server and gRPC tests use an in-memory
connection.

- **Unit tests** sit beside the code in each package. The interface's tests
  drive the Bubble Tea model with a fake `Backend` and run the commands it
  returns themselves.
- **Time zones.** History files are named by the local date, and times read
  back are in the local zone, so tests of dates and times must be right in
  any zone. `make test-zones` (run by `make test` and `make coverage`) runs
  `internal/store`, `internal/core`, `internal/engine`, `internal/cli` and
  `internal/tui` under `UTC`, `Asia/Kolkata` (a half-hour offset) and
  `America/Los_Angeles`; edit `ZONES` or `ZONE_PKGS` in the `Makefile` to
  change them. A test that needs a particular zone sets `time.Local` and
  restores it when it ends.
- **Golden files.** `internal/tui/testdata/*.golden` hold whole screens drawn
  at 100 by 30 without colour. They are compared by `TestGoldenEmptyWorkspace`,
  `TestGoldenTreeWithSelection`, `TestGoldenRESTRequestAndResponse`,
  `TestGoldenGRPCStream`, `TestGoldenEnvironmentPicker` and `TestGoldenHelp`.
  After changing how the interface looks, regenerate them and review the diff
  before committing:

  ```sh
  go test ./internal/tui -run Golden -update
  git diff internal/tui/testdata
  ```

- **The test gRPC service.** `internal/rpc/rpctest` starts an in-memory gRPC
  server (`EchoService`, with server reflection) that the gRPC tests of
  `rpc`, `engine`, `cli` and `tui` call. Its Go code is generated from
  `api/proto/pigeon/test/v1/test.proto` into
  `internal/rpc/rpctest/testpb/pigeon/test/v1/` and committed. After editing
  the proto file, run:

  ```sh
  make tools   # once, to install the pinned generators
  make proto
  ```

  and commit the regenerated `*.pb.go` files with the change. CI runs
  `make proto-check`, which fails when the committed code is out of date.
  `buf.yaml` exempts `test.proto` from three request and response naming
  rules, because the test service deliberately reuses messages across methods
  (for example `Shape(Everything) returns (Everything)`).
- **The documentation tests** in `internal/docs` read the documents and fail
  when they drift from the code:

  | Test | What it requires |
  | --- | --- |
  | `TestUsageDocumentsEveryCommandAndFlag` | Every command of the real command tree, built-in ones included, and every flag is named in `docs/usage.md`. |
  | `TestUsageDocumentsEveryKey` | The key reference in `docs/usage.md` has exactly one row for every key in `tui.Keys`, `tui.FieldKeys`, `tui.AreaKeys` and `tui.DialogHints`. |
  | `TestWorkspaceExamplesLoad` | Every `yaml` block in `docs/workspace.md` that starts with `# file: <path>` loads through the store, and requests validate. |
  | `TestReadmeQuickstartFileLoads` | The request files in the README's quickstart load and validate. |
  | `TestReadmeScreenIsRealOutput` | Every line of the README's screen is a line of a golden file. |
  | `TestDocsLinksResolve` | Every relative link, and every `#anchor`, in the documents points at something that exists. |
  | `TestDocsMentionNothingUnreleased` | The README and the usage guide do not present anything on a deny-list of things that are not available. |
  | `TestDevelopmentDocumentsEveryMakeTarget` | This guide mentions every target of the `Makefile`'s `.PHONY` list. |

  When you add a command, flag, key, Make target or example file, the
  matching test tells you which document to change.

## The coverage gate

`make coverage` measures statement coverage of `./internal/...` while running
every package's tests (`-coverpkg=./internal/...`), and
`scripts/check-coverage.sh` fails unless the total is `100.0%`. It prints the
coverage of every function, so a gap is easy to find.

- `cmd/pigeon` is not counted; it is a few lines of wiring.
- The generated test service (`internal/rpc/rpctest/testpb`, the `*.pb.go`
  files) and the in-memory test server (`internal/rpc/rpctest`) are dropped
  from the profile by the script.
- `internal/docs` holds only tests, so it adds no statements.

Add tests with new code rather than excluding it.

## Lint

`make lint` runs `gofmt -l`, `go vet` and `golangci-lint` with the linters
enabled in `.golangci.yaml`: `bodyclose`, `contextcheck`, `errcheck`,
`errorlint`, `forbidigo`, `funlen`, `gocritic`, `gocyclo`, `govet`,
`ineffassign`, `misspell`, `noctx`, `revive`, `staticcheck` and `unused`.
The limits that most often matter:

| Rule | Limit |
| --- | --- |
| Function length (`funlen`) | 40 lines and 30 statements |
| Cyclomatic complexity (`gocyclo`) | 10 |
| Output (`forbidigo`) | no `log.*`, `fmt.Print*` or `println`; write to the injected `io.Writer` |
| Documentation | the convention is a package comment on every package and a doc comment on every exported name; the linter does not enforce it, because `.golangci.yaml` excludes the `comments` preset |

Test files (`_test.go`) are exempt from the function-length, complexity and
output rules, but must compile cleanly. Generated code and
`internal/rpc/rpctest` are not linted.

## The demo recording

`docs/demo.tape` is a [VHS](https://github.com/charmbracelet/vhs) script that
records a short session: pigeon starts on a temporary workspace, a collection
and a request are created, and the request is sent to a local server. It sets
the Catppuccin Mocha theme and a fixed size, and writes `docs/demo.gif`.

`make demo` checks that `vhs` is installed, builds `bin/pigeon` and runs
`vhs docs/demo.tape`. It needs `vhs`, `ttyd` and `ffmpeg` on the `PATH`, and
`python3` for the local server, and prints a message if `vhs` is missing.

The recording is committed as `docs/demo.gif` and shown at the top of the
README. Run `make demo` again and commit the new file when the interface's
look changes. The script asks for 24-bit colour, so the recording shows the
theme's exact colours.

## Continuous integration

`.github/workflows/ci.yaml` runs on pushes to `main` and on pull requests to
it. Each job maps to a Make target, so a failure reproduces locally.

| Job | Runs | Local equivalent |
| --- | --- | --- |
| Proto is up to date | `make tools`, then `make proto-check`, with buf 1.75.0 | `make proto-check` |
| Lint | `make tidy-check`, `make fmt-check`, `go vet ./...`, golangci-lint v2.15.0, actionlint v1.7.12 | `make tidy-check`, `make lint`, `actionlint` |
| Tests and coverage | `make coverage` on `ubuntu-24.04` and `macos-15` | `make coverage` |
| Vulnerability scan | `make tools`, then `govulncheck ./...` | `make vuln` |
| Build | `go build ./cmd/pigeon` for linux and darwin on amd64 and arm64, after the four jobs above pass | `GOOS=<os> GOARCH=<arch> go build ./cmd/pigeon` |

The jobs use the Go version in `go.mod`.
