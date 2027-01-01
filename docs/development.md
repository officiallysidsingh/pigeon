# Development

pigeon supports Linux and macOS. For how the code is organised see
[architecture](architecture.md).

## Prerequisites

| Tool | Version | Used for |
| --- | --- | --- |
| Go | 1.27.5 (the `go` line of `go.mod`) | everything |
| [golangci-lint](https://golangci-lint.run) | v2.15.0 (the version CI runs) | `make lint` |
| `govulncheck` | v1.10.0, installed by `make tools` | `make vuln` |
| [buf](https://buf.build/docs/installation) | 1.75.0 (the version CI runs) | `make proto`, `make proto-check` |
| `protoc-gen-go` | v1.36.12, installed by `make tools` | `make proto` |
| `protoc-gen-go-grpc` | v1.6.2, installed by `make tools` | `make proto` |
| [actionlint](https://github.com/rhysd/actionlint) | v1.7.12 (the version CI runs) | when you change `.github/workflows` |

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
| `make test` | Runs `make test-zones`, then all tests with the race detector. |
| `make test-zones` | Runs the time-sensitive packages' tests with `TZ` set to `UTC`, `Asia/Kolkata` and `America/Los_Angeles`. |
| `make coverage` | Runs `make test-zones`, then all tests with a coverage profile, and fails unless `./internal/...` has 100% statement coverage. |
| `make fmt-check` | Fails when a Go file is not `gofmt`-formatted. |
| `make lint` | Runs `make fmt-check`, `go vet ./...` and `golangci-lint run`. |
| `make tidy-check` | Fails when `go.mod` or `go.sum` are not tidy (`go mod tidy -diff`). |
| `make vuln` | Scans dependencies with `govulncheck ./...`. |
| `make snapshot` | Runs `goreleaser check`, then `goreleaser release --snapshot --clean --skip=publish` (GoReleaser v2.20.3, run through `go run`): builds the four archives, `checksums.txt` and the Homebrew cask into `dist/` without publishing anything. |
| `make clean` | Removes `bin/`, `dist/`, `completions/` and `coverage.out`. |

Before opening a pull request run `make lint`, `make test`, `make coverage`,
`make tidy-check`, `make vuln` and `make proto-check`.

## Layout

- `cmd/pigeon`: the binary entry point.
- `internal/`: the packages described in [architecture](architecture.md).
- `internal/docs`: tests that keep the documentation in step with the code.
- `api/proto/pigeon/test/v1/test.proto`: the definition of the test gRPC
  service.
- `scripts/check-coverage.sh`: the coverage gate used by `make coverage`.
- `scripts/check-tap-token.sh`: the check of the Homebrew token, run by a release.
- `docs/`: this documentation; `docs/demo.gif` is the recording shown in the
  README.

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
  without colour, at 100 by 30 or at the smallest window, 80 by 24. Each is
  compared by the `TestGolden…` test it is named after.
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
  | `TestUsageDocumentsEveryKey` | The key reference in `docs/usage.md` has exactly one row for every key in `tui.Keys`, `tui.FieldKeys`, `tui.CellKeys`, `tui.AreaKeys` and `tui.DialogHints`. |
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
`scripts/check-coverage.sh` fails unless every statement was run. The script
reads the profile itself: it adds up the counts of each block across the
test binaries, lists every block that was never run as `file:line` with how
many statements it holds, and ends with `total: (statements) 100.0%`, a
figure that is rounded down so that it reads 100.0% only when nothing is
missed. It does not use `go tool cover -func`, which counts only the
statements of named functions and so never sees a function literal held in a
package-level variable, such as the handlers in a map of keys.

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

## Continuous integration

`.github/workflows/ci.yaml` runs on pull requests to `main`, and again as
the first step of a release. It does not run on a push to `main`: a ruleset
there requires a pull request whose checks passed on an up-to-date branch.
Each job maps to a Make target, so a failure reproduces locally.

| Job | Runs | Local equivalent |
| --- | --- | --- |
| Proto is up to date | `make tools`, then `make proto-check`, with buf 1.75.0 | `make proto-check` |
| Lint | `make tidy-check`, `make fmt-check`, `go vet ./...`, golangci-lint v2.15.0, actionlint v1.7.12 | `make tidy-check`, `make lint`, `actionlint` |
| Tests and coverage | `make coverage` on `ubuntu-24.04` and `macos-15` | `make coverage` |
| Vulnerability scan | `make tools`, then `govulncheck ./...` | `make vuln` |
| Release configuration | `goreleaser check`, then a snapshot release with publishing skipped, then checks that `dist/` holds the four archives and `checksums.txt` and that the linux/amd64 binary prints its version, commit and date | `make snapshot` |
| Build | `go build ./cmd/pigeon` for linux and darwin on amd64 and arm64, after the four jobs above pass | `GOOS=<os> GOARCH=<arch> go build ./cmd/pigeon` |

The jobs use the Go version in `go.mod`.

## Releasing

A release is made by pushing a version tag; nothing is published from a pull
request or a branch. [GoReleaser](https://goreleaser.com) does the work, as
configured in `.goreleaser.yaml`.

1. Merge everything the release needs into `main`.
2. From an up-to-date `main`, tag and push:

   ```bash
   git switch main && git pull --ff-only
   git tag v0.1.0
   git push origin v0.1.0
   ```

3. `.github/workflows/release.yaml` runs on tags matching `v*.*.*`. It fails
   early if the tagged commit is not on the history of `main`, or if GitHub
   does not let the `HOMEBREW_TAP_TOKEN` secret push to the tap. Then it calls
   `ci.yaml`, so the release passes the same gates as a pull request. After
   that GoReleaser builds `pigeon` for linux and darwin on amd64 and arm64
   (`CGO_ENABLED=0`, `-trimpath`, stamped with the version, short commit and
   commit date), and:
   - packs one `pigeon_<version>_<os>_<arch>.tar.gz` per target, holding the
     binary, `LICENSE`, `README.md` and the bash, zsh and fish completions
     (generated from the built source by a `before` hook into the
     git-ignored `completions/`);
   - writes `checksums.txt` (sha256);
   - creates the GitHub release with notes generated from the commits,
     grouped by Conventional Commit type (features, fixes, other; `docs`,
     `test`, `ci`, `build`, `chore`, `style`, `refactor` and merge commits
     are left out), each with the first seven characters of its hash;
   - commits `Casks/pigeon.rb` to the `main` branch of
     [`officiallysidsingh/homebrew-tap`](https://github.com/officiallysidsingh/homebrew-tap).
     The cask installs the binary and the completions and, on macOS, removes
     the quarantine attribute, because the binaries are not signed or
     notarized.

A tag with a suffix, such as `v0.1.0-rc.1`, is published as a pre-release on
GitHub and does not update the tap: the cask is not committed
(`skip_upload: auto`), so the tap keeps offering the last full release.

A full release may be tagged on the same commit as its release candidate. The
workflow releases the tag that was pushed (`GORELEASER_CURRENT_TAG`), whatever
other tags the commit carries.

`make snapshot` runs the same build locally into `dist/` without publishing;
the `Release configuration` CI job runs it on every pull request, so a broken
`.goreleaser.yaml` is caught before a tag is pushed. Neither needs the tap
token. The snapshot also writes the cask to `dist/homebrew/Casks/pigeon.rb`
for inspection.

Two things outside this repository must hold for `brew install
officiallysidsingh/tap/pigeon` to work:

- The tap repository and this repository must both be public. While the tap
  is private, only its owner can install from it; while this repository is
  private, the cask's downloads of the release archives fail.
- The `HOMEBREW_TAP_TOKEN` Actions secret of this repository must be a valid
  fine-grained token with Contents read and write access to the tap. Tokens
  expire; when one has, the release stops before anything is published. Create
  a new token, update the secret and re-run the failed run; the tag stays.
  To find out before tagging, run the `Homebrew token` workflow from the
  Actions page. It asks GitHub whether the token may push to the tap, as
  `git push` does, and pushes nothing (`scripts/check-tap-token.sh`).

If a release fails part-way, for example when the push to the tap is
rejected, fix the cause and re-run the failed workflow from the Actions page.
The release is created first and the cask last, so the GitHub release already
exists; the re-run builds everything again and replaces the release's assets,
`checksums.txt` included (`replace_existing_artifacts`), then writes the cask
from the archives it has just built, so the release and the cask agree with
each other whatever the first run uploaded. The checksums of a re-run are
not the same as the first run's: the build pins what it can (`-trimpath`, file
times set to the commit date, and the Go and GoReleaser versions), but two
runs of the same tag have produced different archives.

The tap needs, besides being public:

- a default branch named `main` with at least one commit, and no rule that
  requires pull requests or status checks on it, because the cask is
  committed directly;
- a current Homebrew (5.1.15 or later; run `brew update`), because the
  generated cask uses the install-steps syntax.

Pushing a pre-release tag such as `v0.1.0-rc.1` first exercises the pipeline
up to and including the GitHub release, which is marked as a pre-release. It
does not exercise the tap: the cask is not committed for a pre-release, so
the push to the tap itself is first tried by a full release. The token is
checked for a pre-release tag too.

The workflow file at the tagged commit is what runs, so restrict who can
create `v*` tags with a tag ruleset in the repository settings.

Release notes live on the
[GitHub releases page](https://github.com/officiallysidsingh/pigeon/releases),
not in a hand-written file; see [CHANGELOG.md](../CHANGELOG.md).
