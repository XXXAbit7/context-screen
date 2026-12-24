param(
  [int]$Port = 8765,
  [switch]$NoBrowser
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $MyInvocation.MyCommand.Path
$GoExe = Join-Path $Root "context-screen.exe"
$PythonW = Join-Path $Root ".venv\Scripts\pythonw.exe"
$Python = if (Test-Path $PythonW) { $PythonW } else { Join-Path $Root ".venv\Scripts\python.exe" }
$Server = Join-Path $Root "server.py"
$Connect = Join-Path $Root "connect_phone.ps1"

# Avoid duplicate server instances on the same port
$existing = Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue | Select-Object -First 1
if (-not $existing) {
  if (Test-Path $GoExe) {
    Write-Host "启动 Go 单文件监控服务 (端口 $Port，无黑框静默模式)..." -ForegroundColor Cyan
    $proc = Start-Process -FilePath $GoExe `
      -ArgumentList @("-host", "127.0.0.1", "-port", "$Port") `
      -WorkingDirectory $Root `
      -PassThru
  } elseif (Test-Path $Python) {
    Write-Host "启动 Python 监控服务 (端口 $Port，无黑框静默模式)..." -ForegroundColor Cyan
    $proc = Start-Process -FilePath $Python `
      -ArgumentList @("`"$Server`"", "--host", "127.0.0.1", "--port", "$Port") `
      -WorkingDirectory $Root `
      -WindowStyle Hidden `
      -PassThru
  } else {
    Write-Host "[错误] 未找到 context-screen.exe 或虚拟环境 Python: $Python" -ForegroundColor Red
    Write-Host "请先运行 install.bat / setup.ps1 或使用 Go 编译: go build -ldflags `"-H windowsgui`" -o context-screen.exe ." -ForegroundColor Yellow
    exit 1
  }
  Start-Sleep -Seconds 2
  if ($proc.HasExited) {
    Write-Host "[错误] 服务启动失败。" -ForegroundColor Red
    exit 1
  }
  Write-Host "服务已静默运行 (PID=$($proc.Id))。" -ForegroundColor Green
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
