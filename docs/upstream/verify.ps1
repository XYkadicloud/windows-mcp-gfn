#!/usr/bin/env pwsh
# Project Verification Script
# Validates the Windows MCP Go project structure and configuration

param(
    [switch]$Verbose = $false
)

$ErrorActionPreference = "Continue"
$script:errors = @()
$script:warnings = @()
$script:checks = 0
$script:passed = 0

function Write-Status {
    param(
        [string]$Message,
        [ValidateSet("Pass", "Fail", "Warn", "Info")]
        [string]$Status = "Info"
    )
    
    $colors = @{
        "Pass" = "Green"
        "Fail" = "Red"
        "Warn" = "Yellow"
        "Info" = "Cyan"
    }
    
    $symbols = @{
        "Pass" = "✅"
        "Fail" = "❌"
        "Warn" = "⚠️"
        "Info" = "ℹ️"
    }
    
    Write-Host "$($symbols[$Status]) " -NoNewline -ForegroundColor $colors[$Status]
    Write-Host $Message
}

function Test-FileExists {
    param([string]$Path, [string]$Description)
    
    $script:checks++
    
    if (Test-Path $Path) {
        if ($Verbose) { Write-Status "$Description exists" "Pass" }
        $script:passed++
        return $true
    } else {
        Write-Status "$Description missing: $Path" "Fail"
        $script:errors += "Missing: $Path"
        return $false
    }
}

function Test-DirectoryExists {
    param([string]$Path, [string]$Description)
    
    $script:checks++
    
    if (Test-Path $Path -PathType Container) {
        if ($Verbose) { Write-Status "$Description exists" "Pass" }
        $script:passed++
        return $true
    } else {
        Write-Status "$Description missing: $Path" "Fail"
        $script:errors += "Missing directory: $Path"
        return $false
    }
}

function Test-GoFile {
    param([string]$Path)
    
    if (Test-FileExists $Path "Go source file") {
        $content = Get-Content $Path -Raw
        
        # Check for package declaration
        if ($content -notmatch "^\s*package\s+\w+") {
            Write-Status "No package declaration in $Path" "Warn"
            $script:warnings += "No package in $Path"
        }
        
        return $true
    }
    return $false
}

Write-Host ""
Write-Host "🔍 Windows MCP Go - Project Verification" -ForegroundColor Cyan
Write-Host "=========================================" -ForegroundColor Cyan
Write-Host ""

# Check current directory
Write-Status "Checking project root..." "Info"
if (-not (Test-Path "go.mod")) {
    Write-Status "Not in project root! Please run from project directory." "Fail"
    exit 1
}

# 1. Check core files
Write-Host ""
Write-Host "📄 Core Files" -ForegroundColor Yellow
Test-FileExists "go.mod" "Go module file"
Test-FileExists "go.sum" "Go dependencies"
Test-FileExists "README.md" "README"
Test-FileExists "LICENSE" "License file"
Test-FileExists ".gitignore" "Git ignore"
Test-FileExists "Makefile" "Makefile"

# 2. Check source code structure
Write-Host ""
Write-Host "🗂️  Source Code Structure" -ForegroundColor Yellow

# cmd directory
Test-DirectoryExists "cmd" "Command directory"
Test-DirectoryExists "cmd/windows-mcp" "Main command"
Test-GoFile "cmd/windows-mcp/main.go"

# internal directory
Test-DirectoryExists "internal" "Internal packages"

# internal/mcp
Test-DirectoryExists "internal/mcp" "MCP package"
Test-GoFile "internal/mcp/server.go"
Test-GoFile "internal/mcp/types.go"

# internal/desktop
Test-DirectoryExists "internal/desktop" "Desktop package"
Test-GoFile "internal/desktop/service.go"
Test-GoFile "internal/desktop/keyboard.go"
Test-GoFile "internal/desktop/screenshot.go"

# internal/uiautomation
Test-DirectoryExists "internal/uiautomation" "UI Automation package"
Test-GoFile "internal/uiautomation/automation.go"

# internal/tools
Test-DirectoryExists "internal/tools" "Tools package"
Test-GoFile "internal/tools/state.go"
Test-GoFile "internal/tools/click.go"
Test-GoFile "internal/tools/type.go"
Test-GoFile "internal/tools/misc.go"
Test-GoFile "internal/tools/app.go"

# 3. Check test files
Write-Host ""
Write-Host "🧪 Test Files" -ForegroundColor Yellow
Test-FileExists "internal/desktop/service_test.go" "Desktop service tests"
Test-FileExists "internal/desktop/screenshot_test.go" "Screenshot tests"
Test-FileExists "internal/tools/tools_test.go" "Tools tests"
Test-FileExists "internal/mcp/server_test.go" "Server tests"

# 4. Check documentation
Write-Host ""
Write-Host "📚 Documentation" -ForegroundColor Yellow
Test-FileExists "README.md" "README"
Test-FileExists "README_zh-CN.md" "Chinese README"
Test-FileExists "QUICKSTART.md" "Quick start guide"
Test-FileExists "BUILD.md" "Build guide"
Test-FileExists "CONTRIBUTING.md" "Contributing guide"
Test-FileExists "EXAMPLES.md" "Examples"
Test-FileExists "IMPLEMENTATION.md" "Implementation details"
Test-FileExists "ARCHITECTURE.md" "Architecture design"
Test-FileExists "DEPLOYMENT.md" "Deployment guide"
Test-FileExists "SECURITY.md" "Security policy"
Test-FileExists "CHANGELOG.md" "Changelog"
Test-FileExists "PROJECT_SUMMARY.md" "Project summary"
Test-FileExists "CHECKLIST.md" "Checklist"

# 5. Check scripts
Write-Host ""
Write-Host "📜 Scripts" -ForegroundColor Yellow
Test-FileExists "quickstart.ps1" "Quick start script"
Test-FileExists "deploy.ps1" "Deployment script"
Test-FileExists "verify.ps1" "Verification script"

# 6. Check CI/CD
Write-Host ""
Write-Host "🔄 CI/CD Configuration" -ForegroundColor Yellow
Test-DirectoryExists ".github" "GitHub directory"
Test-DirectoryExists ".github/workflows" "Workflows directory"
Test-FileExists ".github/workflows/build.yml" "Build workflow"
Test-FileExists ".github/workflows/lint.yml" "Lint workflow"
Test-FileExists ".golangci.yml" "Linter config"

# 7. Check Go environment
Write-Host ""
Write-Host "🔧 Go Environment" -ForegroundColor Yellow

$goVersion = & go version 2>&1
if ($LASTEXITCODE -eq 0) {
    Write-Status "Go is installed: $goVersion" "Pass"
    $script:passed++
    
    # Check version
    if ($goVersion -match "go(\d+)\.(\d+)") {
        $major = [int]$Matches[1]
        $minor = [int]$Matches[2]
        
        if ($major -lt 1 -or ($major -eq 1 -and $minor -lt 21)) {
            Write-Status "Go 1.21+ required, found $major.$minor" "Warn"
            $script:warnings += "Old Go version"
        }
    }
} else {
    Write-Status "Go is not installed" "Fail"
    $script:errors += "Go not installed"
}
$script:checks++

# 8. Check go.mod content
Write-Host ""
Write-Host "📦 Dependencies" -ForegroundColor Yellow

if (Test-Path "go.mod") {
    $gomod = Get-Content "go.mod" -Raw
    
    # Check module name
    if ($gomod -match "module\s+([\w\/\-\.]+)") {
        Write-Status "Module: $($Matches[1])" "Info"
    }
    
    # Check Go version
    if ($gomod -match "go\s+(\d+\.\d+)") {
        Write-Status "Go version: $($Matches[1])" "Info"
    }
    
    # Check required packages
    $requiredPackages = @(
        "golang.org/x/sys/windows",
        "github.com/go-ole/go-ole"
    )
    
    foreach ($pkg in $requiredPackages) {
        $script:checks++
        if ($gomod -match [regex]::Escape($pkg)) {
            if ($Verbose) { Write-Status "Dependency found: $pkg" "Pass" }
            $script:passed++
        } else {
            Write-Status "Missing dependency: $pkg" "Fail"
            $script:errors += "Missing: $pkg"
        }
    }
}

# 9. Try to build
Write-Host ""
Write-Host "🔨 Build Test" -ForegroundColor Yellow

$buildOutput = & go build -o windows-mcp-test.exe ./cmd/windows-mcp 2>&1
$script:checks++

if ($LASTEXITCODE -eq 0) {
    Write-Status "Build successful" "Pass"
    $script:passed++
    
    if (Test-Path "windows-mcp-test.exe") {
        $size = (Get-Item "windows-mcp-test.exe").Length / 1MB
        Write-Status "Binary size: $($size.ToString('0.00')) MB" "Info"
        Remove-Item "windows-mcp-test.exe" -Force
    }
} else {
    Write-Status "Build failed" "Fail"
    $script:errors += "Build failed"
    if ($Verbose) {
        Write-Host $buildOutput
    }
}

# 10. Summary
Write-Host ""
Write-Host "=========================================" -ForegroundColor Cyan
Write-Host "📊 Verification Summary" -ForegroundColor Cyan
Write-Host ""

$passRate = if ($script:checks -gt 0) { 
    [math]::Round(($script:passed / $script:checks) * 100, 2) 
} else { 
    0 
}

Write-Host "Total Checks: " -NoNewline
Write-Host $script:checks -ForegroundColor Cyan

Write-Host "Passed: " -NoNewline
Write-Host $script:passed -ForegroundColor Green

Write-Host "Failed: " -NoNewline
$failCount = $script:checks - $script:passed
Write-Host $failCount -ForegroundColor $(if ($failCount -eq 0) { "Green" } else { "Red" })

Write-Host "Warnings: " -NoNewline
Write-Host $script:warnings.Count -ForegroundColor Yellow

Write-Host "Pass Rate: " -NoNewline
Write-Host "$passRate%" -ForegroundColor $(if ($passRate -ge 90) { "Green" } elseif ($passRate -ge 70) { "Yellow" } else { "Red" })

if ($script:errors.Count -gt 0) {
    Write-Host ""
    Write-Host "❌ Errors:" -ForegroundColor Red
    foreach ($error in $script:errors) {
        Write-Host "   - $error" -ForegroundColor Red
    }
}

if ($script:warnings.Count -gt 0) {
    Write-Host ""
    Write-Host "⚠️  Warnings:" -ForegroundColor Yellow
    foreach ($warning in $script:warnings) {
        Write-Host "   - $warning" -ForegroundColor Yellow
    }
}

Write-Host ""
if ($passRate -eq 100) {
    Write-Host "🎉 Perfect! Project is ready to use." -ForegroundColor Green
} elseif ($passRate -ge 90) {
    Write-Host "✅ Good! Project is mostly complete." -ForegroundColor Green
} elseif ($passRate -ge 70) {
    Write-Host "⚠️  Warning! Some components are missing." -ForegroundColor Yellow
} else {
    Write-Host "❌ Error! Project has significant issues." -ForegroundColor Red
}

Write-Host ""
Write-Host "For more information, see:" -ForegroundColor Gray
Write-Host "  - QUICKSTART.md for getting started" -ForegroundColor Gray
Write-Host "  - BUILD.md for build instructions" -ForegroundColor Gray
Write-Host "  - CHECKLIST.md for complete checklist" -ForegroundColor Gray

# Exit with appropriate code
if ($failCount -eq 0) {
    exit 0
} else {
    exit 1
}
