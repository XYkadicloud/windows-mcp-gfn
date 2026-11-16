# Makefile for Windows MCP Go

# 变量定义
BINARY_NAME=windows-mcp.exe
VERSION=0.1.0
BUILD_DIR=bin
MAIN_PATH=./cmd/windows-mcp

# Go 参数
GOBASE=$(shell pwd)
GOBIN=$(GOBASE)/$(BUILD_DIR)
GOCMD=go
GOBUILD=$(GOCMD) build
GOCLEAN=$(GOCMD) clean
GOTEST=$(GOCMD) test
GOGET=$(GOCMD) get
GOMOD=$(GOCMD) mod

# 构建标志
LDFLAGS=-ldflags "-s -w -X main.version=$(VERSION)"

# 默认目标
.PHONY: all
all: clean build

# 构建
.PHONY: build
build:
	@echo "Building $(BINARY_NAME)..."
	@mkdir -p $(BUILD_DIR)
	$(GOBUILD) $(LDFLAGS) -o $(GOBIN)/$(BINARY_NAME) $(MAIN_PATH)
	@echo "Build complete: $(GOBIN)/$(BINARY_NAME)"

# 开发构建（包含调试信息）
.PHONY: build-dev
build-dev:
	@echo "Building $(BINARY_NAME) (dev mode)..."
	@mkdir -p $(BUILD_DIR)
	$(GOBUILD) -o $(GOBIN)/$(BINARY_NAME) $(MAIN_PATH)
	@echo "Dev build complete: $(GOBIN)/$(BINARY_NAME)"

# 运行
.PHONY: run
run: build
	@echo "Running $(BINARY_NAME)..."
	@$(GOBIN)/$(BINARY_NAME)

# 测试
.PHONY: test
test:
	@echo "Running tests..."
	$(GOTEST) -v -short ./...

# 完整测试（包括交互式测试）
.PHONY: test-all
test-all:
	@echo "Running all tests..."
	$(GOTEST) -v ./...

# 测试覆盖率
.PHONY: test-cover
test-cover:
	@echo "Running tests with coverage..."
	$(GOTEST) -cover -coverprofile=coverage.out ./...
	$(GOCMD) tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

# 基准测试
.PHONY: bench
bench:
	@echo "Running benchmarks..."
	$(GOTEST) -bench=. -benchmem ./internal/desktop

# 清理
.PHONY: clean
clean:
	@echo "Cleaning..."
	$(GOCLEAN)
	@if exist $(BUILD_DIR) rmdir /s /q $(BUILD_DIR)
	@if exist coverage.out del coverage.out
	@if exist coverage.html del coverage.html
	@echo "Clean complete"

# 依赖管理
.PHONY: deps
deps:
	@echo "Downloading dependencies..."
	$(GOMOD) download
	$(GOMOD) tidy

# 更新依赖
.PHONY: deps-update
deps-update:
	@echo "Updating dependencies..."
	$(GOGET) -u ./...
	$(GOMOD) tidy

# 代码检查
.PHONY: lint
lint:
	@echo "Running linter..."
	@golangci-lint run

# 格式化代码
.PHONY: fmt
fmt:
	@echo "Formatting code..."
	$(GOCMD) fmt ./...

# 生成文档
.PHONY: doc
doc:
	@echo "Generating documentation..."
	@godoc -http=:6060

# 安装到系统
.PHONY: install
install: build
	@echo "Installing to system..."
	@copy $(GOBIN)\$(BINARY_NAME) $(GOPATH)\bin\$(BINARY_NAME)
	@echo "Installed to $(GOPATH)\bin\$(BINARY_NAME)"

# 创建发布包
.PHONY: release
release: clean
	@echo "Creating release build..."
	@mkdir -p $(BUILD_DIR)
	$(GOBUILD) $(LDFLAGS) -o $(GOBIN)/$(BINARY_NAME) $(MAIN_PATH)
	@echo "Compressing with UPX..."
	@upx --best $(GOBIN)/$(BINARY_NAME) || echo "UPX not found, skipping compression"
	@echo "Creating release package..."
	@powershell Compress-Archive -Path $(GOBIN)/$(BINARY_NAME),README.md,LICENSE -DestinationPath $(BUILD_DIR)/windows-mcp-$(VERSION)-windows-amd64.zip -Force
	@echo "Release package: $(BUILD_DIR)/windows-mcp-$(VERSION)-windows-amd64.zip"

# 交叉编译（32位）
.PHONY: build-x86
build-x86:
	@echo "Building for Windows x86..."
	@mkdir -p $(BUILD_DIR)
	@set GOARCH=386&& $(GOBUILD) $(LDFLAGS) -o $(GOBIN)/windows-mcp-x86.exe $(MAIN_PATH)
	@echo "Build complete: $(GOBIN)/windows-mcp-x86.exe"

# 交叉编译（ARM64）
.PHONY: build-arm64
build-arm64:
	@echo "Building for Windows ARM64..."
	@mkdir -p $(BUILD_DIR)
	@set GOARCH=arm64&& $(GOBUILD) $(LDFLAGS) -o $(GOBIN)/windows-mcp-arm64.exe $(MAIN_PATH)
	@echo "Build complete: $(GOBIN)/windows-mcp-arm64.exe"

# 构建所有架构
.PHONY: build-all
build-all: build build-x86 build-arm64

# 帮助信息
.PHONY: help
help:
	@echo "Windows MCP Go - Makefile"
	@echo ""
	@echo "Usage:"
	@echo "  make [target]"
	@echo ""
	@echo "Targets:"
	@echo "  all          - Clean and build (default)"
	@echo "  build        - Build release version"
	@echo "  build-dev    - Build development version with debug info"
	@echo "  run          - Build and run"
	@echo "  test         - Run short tests"
	@echo "  test-all     - Run all tests including interactive ones"
	@echo "  test-cover   - Run tests with coverage report"
	@echo "  bench        - Run benchmarks"
	@echo "  clean        - Remove build artifacts"
	@echo "  deps         - Download dependencies"
	@echo "  deps-update  - Update dependencies"
	@echo "  lint         - Run linter"
	@echo "  fmt          - Format code"
	@echo "  install      - Install to system"
	@echo "  release      - Create release package"
	@echo "  build-x86    - Build for Windows x86"
	@echo "  build-arm64  - Build for Windows ARM64"
	@echo "  build-all    - Build for all architectures"
	@echo ""
	@echo "Variables:"
	@echo "  VERSION=$(VERSION)"
	@echo "  BUILD_DIR=$(BUILD_DIR)"
