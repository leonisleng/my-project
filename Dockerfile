# Build stage
FROM golang:1.21-alpine AS builder

# Set environment variables
ENV CGO_ENABLED=0 \
    GOOS=linux \
    GOARCH=amd64

# Install git and ca-certificates (needed for fetching dependencies)
RUN apk add --no-cache git ca-certificates tzdata

# Set working directory
WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download

# Copy source code
COPY . .

# Build all binaries
RUN go build -ldflags="-s -w" -o /app/bin/server ./cmd/server && \
    go build -ldflags="-s -w" -o /app/bin/rpc ./cmd/rpc && \
    go build -ldflags="-s -w" -o /app/bin/scripts ./cmd/scripts

# Runtime stage
FROM alpine:3.18

# Install ca-certificates and timezone data
RUN apk add --no-cache ca-certificates tzdata

# Set timezone
ENV TZ=Asia/Shanghai

# Create non-root user
RUN adduser -D -g '' appuser

# Set working directory
WORKDIR /app

# Copy all binaries from builder
COPY --from=builder /app/bin/ ./bin/

# Copy config files
COPY configs/ ./configs/

# Copy entrypoint script
COPY docker-entrypoint.sh ./
RUN chmod +x docker-entrypoint.sh

# Create logs directory
RUN mkdir -p logs && chown -R appuser:appuser /app

# Switch to non-root user
USER appuser

# Expose ports (HTTP and RPC)
EXPOSE 8080 9080

# Health check (only for server mode)
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:8080/health || exit 1

# Use entrypoint script
ENTRYPOINT ["./docker-entrypoint.sh"]

# Default: run HTTP server
CMD ["server"]
