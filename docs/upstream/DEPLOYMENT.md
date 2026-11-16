# Windows MCP Go 部署指南

本指南详细说明如何在不同环境中部署 Windows MCP Go。

## 📦 部署方式

### 1. 本地开发部署

适用于：开发和测试

```bash
# 克隆项目
git clone https://github.com/difyz9/windows-mcp-go.git
cd windows-mcp-go

# 安装依赖
go mod download

# 编译
go build -o windows-mcp.exe ./cmd/windows-mcp

# 运行
./windows-mcp.exe
```

### 2. 生产部署（单机）

适用于：个人使用或单用户环境

#### 步骤 1: 编译优化版本

```bash
# Windows AMD64
go build -ldflags="-s -w -X main.Version=1.0.0" -o windows-mcp.exe ./cmd/windows-mcp

# 验证文件大小
dir windows-mcp.exe
```

#### 步骤 2: 放置到合适位置

```powershell
# 创建程序目录
New-Item -ItemType Directory -Path "C:\Program Files\WindowsMCP"

# 复制可执行文件
Copy-Item windows-mcp.exe "C:\Program Files\WindowsMCP\"

# 添加到 PATH（可选）
[Environment]::SetEnvironmentVariable(
    "Path",
    [Environment]::GetEnvironmentVariable("Path", "Machine") + ";C:\Program Files\WindowsMCP",
    "Machine"
)
```

#### 步骤 3: 配置 Claude Desktop

编辑 `%APPDATA%\Claude\claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "windows-mcp": {
      "command": "C:\\Program Files\\WindowsMCP\\windows-mcp.exe",
      "args": []
    }
  }
}
```

### 3. 多用户部署

适用于：共享计算机或团队环境

#### 使用网络共享

```powershell
# 在服务器上
New-Item -ItemType Directory -Path "\\server\share\WindowsMCP"
Copy-Item windows-mcp.exe "\\server\share\WindowsMCP\"

# 客户端配置
{
  "mcpServers": {
    "windows-mcp": {
      "command": "\\\\server\\share\\WindowsMCP\\windows-mcp.exe",
      "args": []
    }
  }
}
```

### 4. 企业部署

适用于：大规模企业环境

#### 使用 MSI 安装包

```powershell
# 安装 WiX Toolset
# https://wixtoolset.org/

# 创建 MSI 配置（Product.wxs）
<?xml version="1.0" encoding="UTF-8"?>
<Wix xmlns="http://schemas.microsoft.com/wix/2006/wi">
  <Product Id="*" Name="Windows MCP Go" Language="1033" 
           Version="1.0.0.0" Manufacturer="Your Company" 
           UpgradeCode="PUT-GUID-HERE">
    <Package InstallerVersion="200" Compressed="yes" 
             InstallScope="perMachine" />
    
    <MajorUpgrade DowngradeErrorMessage="A newer version is already installed." />
    <MediaTemplate EmbedCab="yes" />

    <Feature Id="ProductFeature" Title="Windows MCP Go" Level="1">
      <ComponentGroupRef Id="ProductComponents" />
    </Feature>

    <Directory Id="TARGETDIR" Name="SourceDir">
      <Directory Id="ProgramFilesFolder">
        <Directory Id="INSTALLFOLDER" Name="WindowsMCP" />
      </Directory>
    </Directory>

    <ComponentGroup Id="ProductComponents" Directory="INSTALLFOLDER">
      <Component Id="ProductComponent">
        <File Id="WindowsMcpExe" Source="windows-mcp.exe" 
              KeyPath="yes" Checksum="yes" />
      </Component>
    </ComponentGroup>
  </Product>
</Wix>

# 编译 MSI
candle Product.wxs
light -out WindowsMCP.msi Product.wixobj
```

#### 使用组策略部署

1. **创建共享文件夹**
   ```powershell
   New-Item -ItemType Directory -Path "\\domain\SYSVOL\domain\Policies\Software\WindowsMCP"
   Copy-Item WindowsMCP.msi "\\domain\SYSVOL\domain\Policies\Software\WindowsMCP\"
   ```

2. **创建 GPO**
   - 打开组策略管理控制台
   - 创建新 GPO
   - 计算机配置 → 策略 → 软件设置 → 软件安装
   - 新建 → 包 → 选择 WindowsMCP.msi

3. **应用到组织单位**
   - 链接 GPO 到目标 OU
   - 强制更新：`gpupdate /force`

### 5. 容器化部署（实验性）

适用于：需要隔离的环境

#### Windows Container

```dockerfile
# Dockerfile
FROM mcr.microsoft.com/windows/servercore:ltsc2022

WORKDIR /app

COPY windows-mcp.exe .

EXPOSE 8000

CMD ["windows-mcp.exe", "-transport", "sse", "-host", "0.0.0.0", "-port", "8000"]
```

```powershell
# 构建镜像
docker build -t windows-mcp:latest .

# 运行容器
docker run -d -p 8000:8000 --name windows-mcp windows-mcp:latest
```

## 🔒 安全部署

### 1. 最小权限原则

```powershell
# 创建受限用户
New-LocalUser -Name "MCPService" -NoPassword
Add-LocalGroupMember -Group "Users" -Member "MCPService"

# 设置文件权限
icacls "C:\Program Files\WindowsMCP" /grant "MCPService:(RX)"

# 运行服务
runas /user:MCPService "C:\Program Files\WindowsMCP\windows-mcp.exe"
```

### 2. Windows 服务部署

使用 [NSSM](https://nssm.cc/) 创建 Windows 服务：

```powershell
# 下载 NSSM
# https://nssm.cc/download

# 安装服务
nssm install WindowsMCP "C:\Program Files\WindowsMCP\windows-mcp.exe"
nssm set WindowsMCP AppParameters "-transport sse -host 127.0.0.1 -port 8000"
nssm set WindowsMCP AppDirectory "C:\Program Files\WindowsMCP"
nssm set WindowsMCP Description "Windows MCP Go Service"
nssm set WindowsMCP Start SERVICE_AUTO_START

# 启动服务
nssm start WindowsMCP

# 查看状态
nssm status WindowsMCP
```

### 3. 防火墙配置

```powershell
# 允许入站连接（仅在 SSE 模式需要）
New-NetFirewallRule -DisplayName "Windows MCP" `
                    -Direction Inbound `
                    -Program "C:\Program Files\WindowsMCP\windows-mcp.exe" `
                    -Action Allow `
                    -Protocol TCP `
                    -LocalPort 8000

# 仅允许本地连接
New-NetFirewallRule -DisplayName "Windows MCP Local" `
                    -Direction Inbound `
                    -Program "C:\Program Files\WindowsMCP\windows-mcp.exe" `
                    -Action Allow `
                    -Protocol TCP `
                    -LocalPort 8000 `
                    -RemoteAddress 127.0.0.1
```

### 4. HTTPS 反向代理

使用 [Caddy](https://caddyserver.com/):

```
# Caddyfile
mcp.yourdomain.com {
    reverse_proxy localhost:8000
    
    basicauth {
        user $2a$14$...hashed_password...
    }
    
    tls {
        protocols tls1.2 tls1.3
    }
}
```

```powershell
# 运行 Caddy
caddy run
```

## 📊 监控和日志

### 1. 日志配置

修改程序添加日志支持：

```go
// 在 main.go 中添加
var logFile = flag.String("log", "", "Log file path")

func main() {
    flag.Parse()
    
    if *logFile != "" {
        f, err := os.OpenFile(*logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
        if err != nil {
            log.Fatal(err)
        }
        defer f.Close()
        log.SetOutput(f)
    }
    
    // ... rest of main
}
```

运行时指定日志文件：

```powershell
windows-mcp.exe -log "C:\Logs\windows-mcp.log"
```

### 2. Windows 事件日志

使用 [golang.org/x/sys/windows/svc/eventlog](https://pkg.go.dev/golang.org/x/sys/windows/svc/eventlog):

```go
import "golang.org/x/sys/windows/svc/eventlog"

func main() {
    elog, err := eventlog.Open("WindowsMCP")
    if err != nil {
        return
    }
    defer elog.Close()
    
    elog.Info(1, "Windows MCP started")
    // ...
}
```

### 3. 性能监控

使用 Windows 性能计数器：

```powershell
# 查看进程性能
Get-Counter -Counter "\Process(windows-mcp)\% Processor Time"
Get-Counter -Counter "\Process(windows-mcp)\Working Set"

# 持续监控
Get-Counter -Counter "\Process(windows-mcp)\*" -Continuous
```

## 🔄 更新和维护

### 1. 手动更新

```powershell
# 停止服务
nssm stop WindowsMCP

# 备份当前版本
Copy-Item "C:\Program Files\WindowsMCP\windows-mcp.exe" `
          "C:\Program Files\WindowsMCP\windows-mcp.exe.bak"

# 更新文件
Copy-Item windows-mcp.exe "C:\Program Files\WindowsMCP\"

# 启动服务
nssm start WindowsMCP
```

### 2. 自动更新脚本

```powershell
# update.ps1
param(
    [string]$Version = "latest"
)

$InstallPath = "C:\Program Files\WindowsMCP"
$BackupPath = "$InstallPath\backups"
$DownloadUrl = "https://github.com/difyz9/windows-mcp-go/releases/download/$Version/windows-mcp.exe"

# 创建备份目录
New-Item -ItemType Directory -Force -Path $BackupPath | Out-Null

# 停止服务
Write-Host "Stopping service..."
nssm stop WindowsMCP

# 备份当前版本
Write-Host "Backing up current version..."
$timestamp = Get-Date -Format "yyyyMMdd_HHmmss"
Copy-Item "$InstallPath\windows-mcp.exe" "$BackupPath\windows-mcp_$timestamp.exe"

# 下载新版本
Write-Host "Downloading version $Version..."
Invoke-WebRequest -Uri $DownloadUrl -OutFile "$InstallPath\windows-mcp.exe"

# 启动服务
Write-Host "Starting service..."
nssm start WindowsMCP

Write-Host "Update completed successfully!"
```

### 3. 回滚

```powershell
# rollback.ps1
$InstallPath = "C:\Program Files\WindowsMCP"
$BackupPath = "$InstallPath\backups"

# 停止服务
nssm stop WindowsMCP

# 获取最新备份
$latestBackup = Get-ChildItem $BackupPath | Sort-Object LastWriteTime -Descending | Select-Object -First 1

# 恢复备份
Copy-Item $latestBackup.FullName "$InstallPath\windows-mcp.exe" -Force

# 启动服务
nssm start WindowsMCP

Write-Host "Rollback completed!"
```

## 🚀 云部署

### AWS EC2 Windows

```powershell
# 用户数据脚本
<powershell>
# 下载安装包
Invoke-WebRequest -Uri "https://github.com/difyz9/windows-mcp-go/releases/latest/download/windows-mcp.exe" -OutFile "C:\windows-mcp.exe"

# 配置防火墙
New-NetFirewallRule -DisplayName "Windows MCP" -Direction Inbound -Action Allow -Protocol TCP -LocalPort 8000

# 运行
Start-Process -FilePath "C:\windows-mcp.exe" -ArgumentList "-transport","sse","-host","0.0.0.0","-port","8000"
</powershell>
```

### Azure VM

使用 Custom Script Extension:

```json
{
  "fileUris": ["https://github.com/difyz9/windows-mcp-go/releases/latest/download/windows-mcp.exe"],
  "commandToExecute": "powershell -ExecutionPolicy Unrestricted -File setup.ps1"
}
```

## 📋 部署检查清单

- [ ] Go 1.21+ 已安装
- [ ] 防火墙规则已配置
- [ ] 用户权限已设置
- [ ] 日志目录已创建
- [ ] 备份策略已制定
- [ ] 监控已配置
- [ ] 文档已准备
- [ ] 测试已完成
- [ ] 回滚计划已准备
- [ ] 团队已培训

## 🆘 故障排查

### 服务无法启动

```powershell
# 检查事件日志
Get-EventLog -LogName Application -Source "WindowsMCP" -Newest 10

# 检查端口占用
netstat -ano | findstr :8000

# 手动运行测试
C:\Program Files\WindowsMCP\windows-mcp.exe -transport sse -port 8001
```

### 性能问题

```powershell
# 检查资源使用
Get-Process windows-mcp | Select-Object CPU,WorkingSet,Threads

# 启用性能分析
windows-mcp.exe -cpuprofile cpu.prof -memprofile mem.prof

# 分析结果
go tool pprof cpu.prof
```

### 连接问题

```powershell
# 测试连接
Test-NetConnection -ComputerName localhost -Port 8000

# 检查服务状态
nssm status WindowsMCP

# 查看日志
Get-Content "C:\Logs\windows-mcp.log" -Tail 50
```

---

更多信息请参考 [README.md](README.md) 和 [SECURITY.md](SECURITY.md)
