param(
  [int]$Port = 8765,
  [switch]$NoBrowser
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $MyInvocation.MyCommand.Path
$Python = Join-Path $Root ".venv\Scripts\python.exe"
$Server = Join-Path $Root "server.py"
$Connect = Join-Path $Root "connect_phone.ps1"

if (-not (Test-Path $Python)) {
  Write-Host "[错误] 未找到虚拟环境 Python: $Python" -ForegroundColor Red
  exit 1
}

# Avoid duplicate server instances on the same port
$existing = Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue | Select-Object -First 1
if (-not $existing) {
  $logFile = Join-Path $Root "server.log"
  $errFile = Join-Path $Root "server.err.log"
  Write-Host "启动本地监控服务 (端口 $Port)..." -ForegroundColor Cyan
  $proc = Start-Process -FilePath $Python `
    -ArgumentList @($Server, "--host", "127.0.0.1", "--port", "$Port") `
    -WorkingDirectory $Root `
    -RedirectStandardOutput $logFile `
    -RedirectStandardError $errFile `
    -PassThru -WindowStyle Hidden
  Start-Sleep -Seconds 2

  if ($proc.HasExited) {
    Write-Host "[错误] 服务启动失败，请查看 server.err.log" -ForegroundColor Red
    Get-Content $errFile -Tail 20
    exit 1
  }
  Write-Host "服务已运行 (PID=$($proc.Id))。" -ForegroundColor Green
} else {
  Write-Host "服务已在端口 $Port 运行中 (PID=$($existing.OwningProcess))。" -ForegroundColor Green
}

if (Test-Path $Connect) {
  try {
    & $Connect -Port $Port
  } catch {
    Write-Host "[提示] 手机自动拉起跳过: $_" -ForegroundColor Yellow
  }
}

if (-not $NoBrowser) {
  Start-Process "http://127.0.0.1:$Port/"
}
