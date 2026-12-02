.PHONY: tools proto proto-check build run test test-zones coverage fmt-check lint tidy-check vuln clean snapshot

# Pinned tool versions
PROTOC_GEN_GO_VERSION := v1.36.12
PROTOC_GEN_GO_GRPC_VERSION := v1.6.2
GOVULNCHECK_VERSION := v1.10.0
GORELEASER_VERSION := v2.20.3

# Build settings
BIN_DIR := bin
CMD := ./cmd/pigeon
VERSION ?= dev

# Install the code generators and the vulnerability scanner
tools:
	go install google.golang.org/protobuf/cmd/protoc-gen-go@$(PROTOC_GEN_GO_VERSION)
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@$(PROTOC_GEN_GO_GRPC_VERSION)
	go install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)

# Lint the proto files and regenerate the test service code
proto:
	buf lint
	buf generate

# Fail when the committed generated code is out of date
proto-check:
	$(MAKE) proto
	git diff --exit-code internal/rpc/rpctest/testpb

# Build the pigeon binary
build:
	go build -ldflags "-X main.version=$(VERSION)" -o $(BIN_DIR)/pigeon $(CMD)

# Run pigeon (using built binary)
run: build
	$(BIN_DIR)/pigeon

# Time zones the time-sensitive packages are tested in: UTC (CI), one with a
# half-hour offset and one behind UTC.
ZONES := UTC Asia/Kolkata America/Los_Angeles
ZONE_PKGS := ./internal/store/... ./internal/core/... ./internal/engine/... ./internal/cli/... ./internal/tui/...

# Run the time-sensitive packages' tests in several time zones
test-zones:
	@for z in $(ZONES); do \
		echo "TZ=$$z"; \
		TZ=$$z go test -race -count=1 $(ZONE_PKGS) || exit 1; \
	done

# Run tests, then the time-sensitive ones again in other time zones
test: test-zones
	go test -race ./...

# Run tests and fail below 100% statement coverage of ./internal/...; the
# time-sensitive packages are also run in other time zones
coverage: test-zones
	go test -race -count=1 -coverpkg=./internal/... -coverprofile=coverage.out ./...
	./scripts/check-coverage.sh coverage.out

# Fail when any Go file is not gofmt-formatted
fmt-check:
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "$$out" >&2; exit 1; fi

# Lint
lint: fmt-check
	go vet ./...
	golangci-lint run

# Fail when go.mod or go.sum are not tidy
tidy-check:
	go mod tidy -diff

# Scan dependencies for known vulnerabilities
vuln:
	govulncheck ./...

# Validate the release configuration and build a release locally into dist/
# without publishing anything
snapshot:
	go run github.com/goreleaser/goreleaser/v2@$(GORELEASER_VERSION) check
	go run github.com/goreleaser/goreleaser/v2@$(GORELEASER_VERSION) release --snapshot --clean --skip=publish

# Clean build artifacts
clean:
	rm -rf $(BIN_DIR) coverage.out dist completions
