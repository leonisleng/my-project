.PHONY: all build build-all build-rpc build-scripts run run-rpc test clean docker-build docker-up docker-down lint fmt tidy migrate proto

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

# Build the HTTP server
build:
	@echo "Building $(APP_NAME)..."
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) $(GO) build $(GOFLAGS) -o $(BUILD_DIR)/$(APP_NAME) $(CMD_DIR)
	@echo "Build complete: $(BUILD_DIR)/$(APP_NAME)"

# Build the RPC server
build-rpc:
	@echo "Building $(APP_NAME)-rpc..."
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) $(GO) build $(GOFLAGS) -o $(BUILD_DIR)/$(APP_NAME)-rpc ./cmd/rpc
	@echo "Build complete: $(BUILD_DIR)/$(APP_NAME)-rpc"

# Build the scripts CLI
build-scripts:
	@echo "Building $(APP_NAME)-scripts..."
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) $(GO) build $(GOFLAGS) -o $(BUILD_DIR)/$(APP_NAME)-scripts ./cmd/scripts
	@echo "Build complete: $(BUILD_DIR)/$(APP_NAME)-scripts"

# Build all binaries
build-all: build build-rpc build-scripts
	@echo "All binaries built successfully!"

# Run the HTTP server
run:
	@echo "Running $(APP_NAME)..."
	$(GO) run $(CMD_DIR)/main.go -config configs/config.yaml

# Run the RPC server
run-rpc:
	@echo "Running $(APP_NAME) RPC server..."
	$(GO) run ./cmd/rpc/main.go -config configs/config.yaml

# Run scripts CLI
scripts:
	@echo "Usage: make scripts CMD='<command>'"
	@echo "Example: make scripts CMD='migrate up'"
	@echo "         make scripts CMD='seed all'"
	@echo "         make scripts CMD='user reset-password --username admin'"
ifdef CMD
	$(GO) run ./cmd/scripts/main.go --config configs/config.yaml $(CMD)
endif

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

# Run scripts in Docker container
# Usage: make docker-scripts CMD='migrate up'
docker-scripts:
	@echo "Running scripts in Docker..."
ifdef CMD
	docker-compose run --rm server scripts $(CMD)
else
	@echo "Usage: make docker-scripts CMD='<command>'"
	@echo "Example: make docker-scripts CMD='migrate up'"
	@echo "         make docker-scripts CMD='seed all'"
endif

# Run migration in Docker
docker-migrate:
	docker-compose run --rm server scripts migrate up

# Run seed in Docker
docker-seed:
	docker-compose run --rm server scripts seed all

# Generate swagger docs (requires swag: go install github.com/swaggo/swag/cmd/swag@latest)
swagger:
	@echo "Generating swagger docs..."
	swag init -g cmd/server/main.go -o docs

# Generate wire dependency injection code (requires wire: go install github.com/google/wire/cmd/wire@latest)
wire:
	@echo "Generating wire code..."
	wire ./internal/app

# Generate protobuf code (requires protoc and plugins)
proto:
	@echo "Generating protobuf code..."
	protoc --go_out=. --go_opt=paths=source_relative \
		--go-grpc_out=. --go-grpc_opt=paths=source_relative \
		api/proto/*.proto
	@echo "Protobuf code generated!"

# Generate all (swagger + wire + proto)
generate: swagger wire proto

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
	@echo ""
	@echo "Build:"
	@echo "  all            - Run tidy, lint, and build"
	@echo "  build          - Build the HTTP server"
	@echo "  build-rpc      - Build the RPC server"
	@echo "  build-scripts  - Build the scripts CLI"
	@echo "  build-all      - Build all binaries"
	@echo ""
	@echo "Run:"
	@echo "  run            - Run the HTTP server"
	@echo "  run-rpc        - Run the RPC server"
	@echo "  dev            - Run with hot reload (requires air)"
	@echo "  scripts        - Run scripts CLI (use CMD='...')"
	@echo ""
	@echo "Scripts Examples:"
	@echo "  make scripts CMD='migrate up'              - Run database migration"
	@echo "  make scripts CMD='migrate status'          - Check migration status"
	@echo "  make scripts CMD='seed all'                - Seed all test data"
	@echo "  make scripts CMD='user reset-password --username admin'"
	@echo "  make scripts CMD='cleanup expired-orders --days 7 --dry-run'"
	@echo "  make scripts CMD='cache warmup'            - Warmup cache"
	@echo "  make scripts CMD='report daily'            - Generate daily report"
	@echo ""
	@echo "Test & Quality:"
	@echo "  test           - Run tests"
	@echo "  test-coverage  - Run tests with coverage report"
	@echo "  lint           - Run linter"
	@echo "  fmt            - Format code"
	@echo "  tidy           - Download and tidy dependencies"
	@echo "  clean          - Clean build artifacts"
	@echo ""
	@echo "Docker:"
	@echo "  docker-build   - Build Docker image"
	@echo "  docker-up      - Start services with docker-compose"
	@echo "  docker-down    - Stop services"
	@echo "  docker-logs    - View service logs"
	@echo "  docker-scripts - Run scripts in Docker (use CMD='...')"
	@echo "  docker-migrate - Run database migration in Docker"
	@echo "  docker-seed    - Run data seed in Docker"
	@echo ""
	@echo "Code Generation:"
	@echo "  swagger        - Generate swagger documentation"
	@echo "  wire           - Generate wire dependency injection code"
	@echo "  proto          - Generate protobuf code"
	@echo "  generate       - Generate all (swagger + wire + proto)"
	@echo ""
	@echo "Database:"
	@echo "  migrate-create - Create a new migration file"
	@echo "  migrate-up     - Run database migrations"
	@echo "  migrate-down   - Rollback database migrations"
