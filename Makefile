.PHONY: all build run test clean docker-build docker-up docker-down lint fmt tidy migrate

# App info
APP_NAME=my-project
VERSION?=1.0.0
BUILD_TIME=$(shell date +%Y-%m-%d_%H:%M:%S)
GIT_COMMIT=$(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")

# Go related variables
GO=go
GOFLAGS=-ldflags "-X main.Version=$(VERSION) -X main.BuildTime=$(BUILD_TIME) -X main.GitCommit=$(GIT_COMMIT)"
GOOS?=$(shell go env GOOS)
GOARCH?=$(shell go env GOARCH)

# Directories
BUILD_DIR=./build
CMD_DIR=./cmd/server

# Default target
all: tidy lint build

# Build the application
build:
	@echo "Building $(APP_NAME)..."
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) $(GO) build $(GOFLAGS) -o $(BUILD_DIR)/$(APP_NAME) $(CMD_DIR)
	@echo "Build complete: $(BUILD_DIR)/$(APP_NAME)"

# Run the application
run:
	@echo "Running $(APP_NAME)..."
	$(GO) run $(CMD_DIR)/main.go -config configs/config.yaml

# Run with hot reload (requires air: go install github.com/cosmtrek/air@latest)
dev:
	@echo "Running $(APP_NAME) with hot reload..."
	air -c .air.toml

# Run tests
test:
	@echo "Running tests..."
	$(GO) test -v -race -cover ./...

# Run tests with coverage
test-coverage:
	@echo "Running tests with coverage..."
	$(GO) test -v -race -coverprofile=coverage.out ./...
	$(GO) tool cover -html=coverage.out -o coverage.html

# Clean build artifacts
clean:
	@echo "Cleaning..."
	rm -rf $(BUILD_DIR)
	rm -f coverage.out coverage.html

# Run linter (requires golangci-lint)
lint:
	@echo "Running linter..."
	golangci-lint run ./...

# Format code
fmt:
	@echo "Formatting code..."
	$(GO) fmt ./...
	goimports -w .

# Download dependencies
tidy:
	@echo "Tidying dependencies..."
	$(GO) mod tidy
	$(GO) mod download

# Build Docker image
docker-build:
	@echo "Building Docker image..."
	docker build -t $(APP_NAME):$(VERSION) .

# Start all services with docker-compose
docker-up:
	@echo "Starting services..."
	docker-compose up -d

# Stop all services
docker-down:
	@echo "Stopping services..."
	docker-compose down

# View logs
docker-logs:
	docker-compose logs -f

# Generate swagger docs (requires swag: go install github.com/swaggo/swag/cmd/swag@latest)
swagger:
	@echo "Generating swagger docs..."
	swag init -g cmd/server/main.go -o docs

# Generate wire dependency injection code (requires wire: go install github.com/google/wire/cmd/wire@latest)
wire:
	@echo "Generating wire code..."
	wire ./internal/app

# Generate all (swagger + wire)
generate: swagger wire

# Create a new migration file
migrate-create:
	@read -p "Enter migration name: " name; \
	migrate create -ext sql -dir scripts/migrations -seq $$name

# Run database migrations
migrate-up:
	@echo "Running migrations..."
	migrate -path scripts/migrations -database "mysql://root:root@tcp(localhost:3306)/my_project" up

# Rollback database migrations
migrate-down:
	@echo "Rolling back migrations..."
	migrate -path scripts/migrations -database "mysql://root:root@tcp(localhost:3306)/my_project" down 1

# Help
help:
	@echo "Available targets:"
	@echo "  all            - Run tidy, lint, and build"
	@echo "  build          - Build the application"
	@echo "  run            - Run the application"
	@echo "  dev            - Run with hot reload (requires air)"
	@echo "  test           - Run tests"
	@echo "  test-coverage  - Run tests with coverage report"
	@echo "  clean          - Clean build artifacts"
	@echo "  lint           - Run linter"
	@echo "  fmt            - Format code"
	@echo "  tidy           - Download and tidy dependencies"
	@echo "  docker-build   - Build Docker image"
	@echo "  docker-up      - Start services with docker-compose"
	@echo "  docker-down    - Stop services"
	@echo "  docker-logs    - View service logs"
	@echo "  swagger        - Generate swagger documentation"
	@echo "  wire           - Generate wire dependency injection code"
	@echo "  generate       - Generate all (swagger + wire)"
	@echo "  migrate-create - Create a new migration file"
	@echo "  migrate-up     - Run database migrations"
	@echo "  migrate-down   - Rollback database migrations"
