# AI Job Application Bot - Makefile

.PHONY: build run test test-cover clean deps tidy vet fmt lint help

# Default target
.DEFAULT_GOAL := help

# Build the binary
build:
	@echo "Building..."
	go build -o ai-job-bot ./cmd/bot

# Run the bot
run: build
	@echo "Running bot..."
	./ai-job-bot -config config.yaml

# Run unit tests
test:
	@echo "Running tests..."
	go test ./...

# Run tests with coverage
test-cover:
	@echo "Running tests with coverage..."
	go test -cover ./...

# Run tests with verbose output
test-verbose:
	@echo "Running tests (verbose)..."
	go test -v ./...

# Clean build artifacts
clean:
	@echo "Cleaning..."
	rm -f ai-job-bot
	rm -f coverage.out

# Download dependencies
deps:
	@echo "Downloading dependencies..."
	go mod download

# Tidy dependencies
tidy:
	@echo "Tidying dependencies..."
	go mod tidy

# Run go vet
vet:
	@echo "Running go vet..."
	go vet ./...

# Format code
fmt:
	@echo "Formatting code..."
	go fmt ./...

# Run linter (requires golangci-lint)
lint:
	@echo "Running linter..."
	golangci-lint run

# Run all checks
check: fmt vet test

# Show help
help:
	@echo "AI Job Application Bot - Make Targets"
	@echo ""
	@echo "  build         Build the binary"
	@echo "  run           Build and run the bot"
	@echo "  test          Run unit tests"
	@echo "  test-cover    Run tests with coverage"
	@echo "  test-verbose  Run tests with verbose output"
	@echo "  clean         Clean build artifacts"
	@echo "  deps          Download dependencies"
	@echo "  tidy          Tidy dependencies"
	@echo "  vet           Run go vet"
	@echo "  fmt           Format code"
	@echo "  lint          Run linter (requires golangci-lint)"
	@echo "  check         Run fmt, vet, and test"
	@echo "  help          Show this help"