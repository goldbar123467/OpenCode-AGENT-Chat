.PHONY: build clean test install run

# Binary name
BINARY=opencode-agent-chat

# Default database path
DB_PATH=$(HOME)/.agent-chat/chat.db

# Build the binary
build:
	go build -o $(BINARY) .

# Clean build artifacts
clean:
	rm -f $(BINARY)
	rm -rf $(HOME)/.agent-chat/

# Run tests
test:
	go test -v ./...

# Run tests with race detector
test-race:
	go test -race -v ./...

# Install the binary to GOPATH/bin
install:
	go install .

# Run the server with default settings
run: build
	./$(BINARY) --db $(DB_PATH)

# Format code
fmt:
	go fmt ./...

# Lint code
lint:
	golangci-lint run

# Update dependencies
deps:
	go mod tidy

# Test MCP server with a simple tool list request
test-mcp: build
	echo '{"jsonrpc":"2.0","id":"1","method":"tools/list","params":{}}' | ./$(BINARY) --db /tmp/test-chat.db

# Show help
help:
	@echo "Available targets:"
	@echo "  build      - Build the binary"
	@echo "  clean      - Remove build artifacts and data"
	@echo "  test       - Run tests"
	@echo "  test-race  - Run tests with race detector"
	@echo "  install    - Install to GOPATH/bin"
	@echo "  run        - Build and run the server"
	@echo "  fmt        - Format code"
	@echo "  lint       - Lint code"
	@echo "  deps       - Update dependencies"
	@echo "  test-mcp   - Test MCP tool listing"
