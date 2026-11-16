#!/usr/bin/env pwsh
# Quick Start Script for Windows MCP Go

Write-Host "🚀 Windows MCP Go - Quick Start Script" -ForegroundColor Cyan
Write-Host ""

# Check Go installation
Write-Host "📦 Checking Go installation..." -ForegroundColor Yellow
$goVersion = & go version 2>&1
if ($LASTEXITCODE -ne 0) {
    Write-Host "❌ Go is not installed!" -ForegroundColor Red
    Write-Host "Please install Go from https://golang.org/dl/" -ForegroundColor Red
    exit 1
}
Write-Host "✅ $goVersion" -ForegroundColor Green

# Check Go version (need 1.21+)
$versionMatch = $goVersion -match "go(\d+)\.(\d+)"
if ($versionMatch) {
    $major = [int]$Matches[1]
    $minor = [int]$Matches[2]
    
    if ($major -lt 1 -or ($major -eq 1 -and $minor -lt 21)) {
        Write-Host "❌ Go 1.21 or later is required!" -ForegroundColor Red
        Write-Host "Current version: $goVersion" -ForegroundColor Red
        Write-Host "Please upgrade from https://golang.org/dl/" -ForegroundColor Red
        exit 1
    }
}

Write-Host ""
Write-Host "📥 Downloading dependencies..." -ForegroundColor Yellow
go mod download
if ($LASTEXITCODE -ne 0) {
    Write-Host "❌ Failed to download dependencies!" -ForegroundColor Red
    exit 1
}
Write-Host "✅ Dependencies downloaded" -ForegroundColor Green

Write-Host ""
Write-Host "🔨 Building Windows MCP..." -ForegroundColor Yellow
go build -ldflags="-s -w" -o windows-mcp.exe ./cmd/windows-mcp
if ($LASTEXITCODE -ne 0) {
    Write-Host "❌ Build failed!" -ForegroundColor Red
    exit 1
}
Write-Host "✅ Build successful: windows-mcp.exe" -ForegroundColor Green

# Get file size
$fileSize = (Get-Item windows-mcp.exe).Length / 1MB
Write-Host "📦 Binary size: $($fileSize.ToString('0.00')) MB" -ForegroundColor Cyan

Write-Host ""
Write-Host "🧪 Running basic tests..." -ForegroundColor Yellow
go test -short ./...
if ($LASTEXITCODE -ne 0) {
    Write-Host "⚠️  Some tests failed, but the binary is built" -ForegroundColor Yellow
} else {
    Write-Host "✅ All tests passed" -ForegroundColor Green
}

Write-Host ""
Write-Host "✅ Quick start completed!" -ForegroundColor Green
Write-Host ""
Write-Host "📋 Next steps:" -ForegroundColor Cyan
Write-Host "  1. Test the binary:" -ForegroundColor White
Write-Host "     .\windows-mcp.exe -version" -ForegroundColor Gray
Write-Host ""
Write-Host "  2. Configure Claude Desktop:" -ForegroundColor White
Write-Host "     Edit: %APPDATA%\Claude\claude_desktop_config.json" -ForegroundColor Gray
Write-Host '     Add: {"mcpServers": {"windows-mcp": {"command": "PATH\TO\windows-mcp.exe"}}}' -ForegroundColor Gray
Write-Host ""
Write-Host "  3. Read documentation:" -ForegroundColor White
Write-Host "     - README.md for overview" -ForegroundColor Gray
Write-Host "     - EXAMPLES.md for usage examples" -ForegroundColor Gray
Write-Host "     - BUILD.md for advanced build options" -ForegroundColor Gray
Write-Host ""
Write-Host "  4. Run in standalone mode:" -ForegroundColor White
Write-Host "     .\windows-mcp.exe -transport sse -port 8000" -ForegroundColor Gray
Write-Host ""

# Check if Claude Desktop config exists
$claudeConfigPath = "$env:APPDATA\Claude\claude_desktop_config.json"
if (Test-Path $claudeConfigPath) {
    Write-Host "💡 Found Claude Desktop config: $claudeConfigPath" -ForegroundColor Yellow
    Write-Host "   You can now add Windows MCP to your configuration" -ForegroundColor Yellow
} else {
    Write-Host "💡 Claude Desktop not found" -ForegroundColor Yellow
    Write-Host "   Install from: https://claude.ai/desktop" -ForegroundColor Yellow
}

Write-Host ""
Write-Host "🎉 Enjoy Windows MCP Go!" -ForegroundColor Cyan
