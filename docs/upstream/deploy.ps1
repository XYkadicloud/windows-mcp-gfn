#!/usr/bin/env pwsh
# Deployment Helper Script for Windows MCP Go

param(
    [Parameter(Mandatory=$false)]
    [ValidateSet("local", "service", "portable")]
    [string]$Type = "local",
    
    [Parameter(Mandatory=$false)]
    [string]$InstallPath = "C:\Program Files\WindowsMCP",
    
    [Parameter(Mandatory=$false)]
    [switch]$Uninstall = $false,
    
    [Parameter(Mandatory=$false)]
    [switch]$NoService = $false
)

$ErrorActionPreference = "Stop"

function Write-ColorOutput {
    param(
        [string]$Message,
        [string]$Color = "White"
    )
    Write-Host $Message -ForegroundColor $Color
}

function Test-Administrator {
    $currentUser = New-Object Security.Principal.WindowsPrincipal([Security.Principal.WindowsIdentity]::GetCurrent())
    return $currentUser.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
}

function Install-Local {
    Write-ColorOutput "📦 Installing Windows MCP (Local Mode)" "Cyan"
    
    # Check if binary exists
    if (-not (Test-Path "windows-mcp.exe")) {
        Write-ColorOutput "❌ windows-mcp.exe not found!" "Red"
        Write-ColorOutput "Please run: go build -ldflags='-s -w' -o windows-mcp.exe ./cmd/windows-mcp" "Yellow"
        exit 1
    }
    
    # Create installation directory
    Write-ColorOutput "Creating installation directory: $InstallPath" "Yellow"
    New-Item -ItemType Directory -Force -Path $InstallPath | Out-Null
    
    # Copy files
    Write-ColorOutput "Copying files..." "Yellow"
    Copy-Item "windows-mcp.exe" "$InstallPath\" -Force
    Copy-Item "README.md" "$InstallPath\" -Force -ErrorAction SilentlyContinue
    Copy-Item "LICENSE" "$InstallPath\" -Force -ErrorAction SilentlyContinue
    
    # Add to PATH
    Write-ColorOutput "Adding to PATH..." "Yellow"
    $currentPath = [Environment]::GetEnvironmentVariable("Path", "Machine")
    if ($currentPath -notlike "*$InstallPath*") {
        [Environment]::SetEnvironmentVariable(
            "Path",
            "$currentPath;$InstallPath",
            "Machine"
        )
        Write-ColorOutput "✅ Added to PATH" "Green"
    } else {
        Write-ColorOutput "⚠️  Already in PATH" "Yellow"
    }
    
    # Configure Claude Desktop
    $claudeConfigPath = "$env:APPDATA\Claude\claude_desktop_config.json"
    if (Test-Path $claudeConfigPath) {
        Write-ColorOutput "Found Claude Desktop config" "Yellow"
        Write-ColorOutput "Add this to your config:" "Cyan"
        $configSnippet = @"
{
  "mcpServers": {
    "windows-mcp": {
      "command": "$InstallPath\\windows-mcp.exe",
      "args": []
    }
  }
}
"@
        Write-ColorOutput $configSnippet "Gray"
    }
    
    Write-ColorOutput "`n✅ Installation complete!" "Green"
    Write-ColorOutput "Run: windows-mcp.exe -version" "Cyan"
}

function Install-Service {
    Write-ColorOutput "🔧 Installing Windows MCP as Service" "Cyan"
    
    if (-not (Test-Administrator)) {
        Write-ColorOutput "❌ Administrator privileges required!" "Red"
        Write-ColorOutput "Please run PowerShell as Administrator" "Yellow"
        exit 1
    }
    
    # Check if NSSM is available
    $nssmPath = (Get-Command nssm -ErrorAction SilentlyContinue).Source
    if (-not $nssmPath) {
        Write-ColorOutput "❌ NSSM not found!" "Red"
        Write-ColorOutput "Download from: https://nssm.cc/download" "Yellow"
        exit 1
    }
    
    # Install locally first
    Install-Local
    
    # Install service
    Write-ColorOutput "Installing Windows service..." "Yellow"
    
    # Remove existing service if present
    $serviceExists = Get-Service -Name "WindowsMCP" -ErrorAction SilentlyContinue
    if ($serviceExists) {
        Write-ColorOutput "Removing existing service..." "Yellow"
        & nssm stop WindowsMCP
        & nssm remove WindowsMCP confirm
    }
    
    # Install new service
    & nssm install WindowsMCP "$InstallPath\windows-mcp.exe"
    & nssm set WindowsMCP AppDirectory $InstallPath
    & nssm set WindowsMCP Description "Windows MCP Go - Model Context Protocol Server"
    & nssm set WindowsMCP Start SERVICE_AUTO_START
    & nssm set WindowsMCP AppStdout "$InstallPath\stdout.log"
    & nssm set WindowsMCP AppStderr "$InstallPath\stderr.log"
    
    # Start service
    Write-ColorOutput "Starting service..." "Yellow"
    & nssm start WindowsMCP
    
    Start-Sleep -Seconds 2
    
    $service = Get-Service -Name "WindowsMCP"
    if ($service.Status -eq "Running") {
        Write-ColorOutput "✅ Service installed and started!" "Green"
    } else {
        Write-ColorOutput "⚠️  Service installed but not running" "Yellow"
        Write-ColorOutput "Check logs: $InstallPath\stderr.log" "Cyan"
    }
}

function Install-Portable {
    Write-ColorOutput "💼 Creating Portable Package" "Cyan"
    
    $portableDir = "WindowsMCP-Portable"
    
    # Check if binary exists
    if (-not (Test-Path "windows-mcp.exe")) {
        Write-ColorOutput "❌ windows-mcp.exe not found!" "Red"
        exit 1
    }
    
    # Create portable directory
    Write-ColorOutput "Creating portable package..." "Yellow"
    New-Item -ItemType Directory -Force -Path $portableDir | Out-Null
    
    # Copy files
    Copy-Item "windows-mcp.exe" "$portableDir\" -Force
    Copy-Item "README.md" "$portableDir\" -Force -ErrorAction SilentlyContinue
    Copy-Item "LICENSE" "$portableDir\" -Force -ErrorAction SilentlyContinue
    Copy-Item "QUICKSTART.md" "$portableDir\" -Force -ErrorAction SilentlyContinue
    
    # Create launcher script
    $launcherScript = @"
@echo off
echo Starting Windows MCP...
windows-mcp.exe
pause
"@
    $launcherScript | Out-File -FilePath "$portableDir\start.bat" -Encoding ASCII
    
    # Create config template
    $configTemplate = @"
{
  "mcpServers": {
    "windows-mcp": {
      "command": "PATH_TO_PORTABLE\\windows-mcp.exe",
      "args": []
    }
  }
}
"@
    $configTemplate | Out-File -FilePath "$portableDir\claude_config.json" -Encoding UTF8
    
    # Create ZIP
    Write-ColorOutput "Creating ZIP archive..." "Yellow"
    $zipPath = "WindowsMCP-Portable.zip"
    if (Test-Path $zipPath) {
        Remove-Item $zipPath -Force
    }
    Compress-Archive -Path $portableDir -DestinationPath $zipPath -Force
    
    # Cleanup
    Remove-Item $portableDir -Recurse -Force
    
    Write-ColorOutput "`n✅ Portable package created: $zipPath" "Green"
    Write-ColorOutput "Extract and run start.bat" "Cyan"
}

function Uninstall-All {
    Write-ColorOutput "🗑️  Uninstalling Windows MCP" "Cyan"
    
    if (-not (Test-Administrator)) {
        Write-ColorOutput "⚠️  Administrator privileges recommended" "Yellow"
    }
    
    # Stop and remove service
    $serviceExists = Get-Service -Name "WindowsMCP" -ErrorAction SilentlyContinue
    if ($serviceExists) {
        Write-ColorOutput "Removing service..." "Yellow"
        $nssmPath = (Get-Command nssm -ErrorAction SilentlyContinue).Source
        if ($nssmPath) {
            & nssm stop WindowsMCP
            & nssm remove WindowsMCP confirm
            Write-ColorOutput "✅ Service removed" "Green"
        }
    }
    
    # Remove from PATH
    Write-ColorOutput "Removing from PATH..." "Yellow"
    $currentPath = [Environment]::GetEnvironmentVariable("Path", "Machine")
    if ($currentPath -like "*$InstallPath*") {
        $newPath = ($currentPath.Split(';') | Where-Object { $_ -notlike "*$InstallPath*" }) -join ';'
        [Environment]::SetEnvironmentVariable("Path", $newPath, "Machine")
        Write-ColorOutput "✅ Removed from PATH" "Green"
    }
    
    # Remove files
    if (Test-Path $InstallPath) {
        Write-ColorOutput "Removing files..." "Yellow"
        Remove-Item $InstallPath -Recurse -Force
        Write-ColorOutput "✅ Files removed" "Green"
    }
    
    Write-ColorOutput "`n✅ Uninstallation complete!" "Green"
}

# Main execution
Write-ColorOutput "`n🚀 Windows MCP Go - Deployment Script" "Cyan"
Write-ColorOutput "========================================`n" "Cyan"

if ($Uninstall) {
    Uninstall-All
} else {
    switch ($Type) {
        "local" {
            if ($NoService) {
                Install-Local
            } else {
                Install-Service
            }
        }
        "service" {
            Install-Service
        }
        "portable" {
            Install-Portable
        }
    }
}

Write-ColorOutput "`n========================================" "Cyan"
Write-ColorOutput "For more information, see DEPLOYMENT.md" "Gray"
