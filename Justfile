golangci_version := "v2.16.0"
goreleaser_version := "v2.20.6"

golangci := "go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@" + golangci_version
goreleaser := "go run github.com/goreleaser/goreleaser/v2@" + goreleaser_version

version := `git describe --tags --always --dirty 2>/dev/null || echo dev`

# List the recipes
default:
    @just --list

# Build bin/cot-lite
build:
    go build -trimpath -ldflags "-X github.com/cot-intelligence/cli/internal/buildinfo.version={{version}}" -o bin/cot-lite ./cmd/cot-lite

# Run cot from source, e.g. `just run version`
run *args:
    go run ./cmd/cot-lite {{args}}

# Run the tests with the race detector
test:
    go test -race ./...

# Write coverage.out and print a summary
cover:
    go test -coverprofile=coverage.out ./...
    go tool cover -func=coverage.out

# Format the code
fmt:
    {{golangci}} fmt

# Lint the code
lint:
    {{golangci}} run

# Fail if go.mod or go.sum is out of date
tidy-check:
    go mod tidy -diff

# Everything CI runs
check: tidy-check lint test build

# Build release archives into dist/ without publishing
snapshot:
    {{goreleaser}} release --snapshot --clean
