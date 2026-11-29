.PHONY: tools build run test coverage fmt-check lint tidy-check vuln clean

# Pinned tool versions
GOVULNCHECK_VERSION := v1.10.0

# Build settings
BIN_DIR := bin
CMD := ./cmd/pigeon
VERSION ?= dev

# Install the vulnerability scanner
tools:
	go install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)

# Build the pigeon binary
build:
	go build -ldflags "-X main.version=$(VERSION)" -o $(BIN_DIR)/pigeon $(CMD)

# Run pigeon (using built binary)
run: build
	$(BIN_DIR)/pigeon

# Run tests
test:
	go test -race ./...

# Run tests and fail below 100% statement coverage of ./internal/...
coverage:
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

# Clean build artifacts
clean:
	rm -rf $(BIN_DIR) coverage.out
