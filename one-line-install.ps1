# 情境副屏 (Context Screen) — Windows 一行代码安装脚本
# 用法: irm https://raw.githubusercontent.com/XXXAbit7/context-screen/main/one-line-install.ps1 | iex

$ErrorActionPreference = "Stop"
$RepoUrl = "https://github.com/XXXAbit7/context-screen.git"
$ZipUrl  = "https://github.com/XXXAbit7/context-screen/archive/refs/heads/main.zip"
$TargetDir = Join-Path $env:USERPROFILE "context-screen"

Write-Host "=== 情境副屏 · Context Screen 一键安装 ===" -ForegroundColor Cyan

# 1. Check Python
$py = Get-Command python -ErrorAction SilentlyContinue
if (-not $py) {
  Write-Host "[错误] 未检测到 Python，请先运行:" -ForegroundColor Red
  Write-Host "  winget install Python.Python.3.12" -ForegroundColor Yellow
  exit 1
}

# 2. Download or update repo
if (Test-Path (Join-Path $TargetDir "server.py")) {
  Write-Host "[1/3] 检测到已有安装目录: $TargetDir" -ForegroundColor Green
  if ((Get-Command git -ErrorAction SilentlyContinue) -and (Test-Path (Join-Path $TargetDir ".git"))) {
    Write-Host "正在拉取最新代码..." -ForegroundColor Cyan
    git -C $TargetDir pull --ff-only
  }
} else {
  Write-Host "[1/3] 正在下载源码到 $TargetDir ..." -ForegroundColor Cyan
  if (Get-Command git -ErrorAction SilentlyContinue) {
    git clone --depth 1 $RepoUrl $TargetDir
  } else {
    $tmpZip = Join-Path $env:TEMP "context-screen-main.zip"
    $tmpExt = Join-Path $env:TEMP "context-screen-extract"
    if (Test-Path $tmpExt) { Remove-Item -Recurse -Force $tmpExt }
    Invoke-WebRequest -Uri $ZipUrl -OutFile $tmpZip -UseBasicParsing
    Expand-Archive -Path $tmpZip -DestinationPath $tmpExt -Force
    $inner = Get-ChildItem -Path $tmpExt -Directory | Select-Object -First 1
    Move-Item -Path $inner.FullName -Destination $TargetDir -Force
    Remove-Item -Force $tmpZip -ErrorAction SilentlyContinue
    Remove-Item -Recurse -Force $tmpExt -ErrorAction SilentlyContinue
  }
}

# 3. Install venv, deps, config & Blender exporter
Write-Host "[2/3] 安装依赖并初始化配置..." -ForegroundColor Cyan
& powershell -NoProfile -ExecutionPolicy Bypass -File (Join-Path $TargetDir "setup.ps1")

# 4. Launch silently via pythonw.exe (zero console window)
Write-Host "[3/3] 无黑框静默启动服务..." -ForegroundColor Cyan
& powershell -NoProfile -ExecutionPolicy Bypass -File (Join-Path $TargetDir "start.ps1") -NoBrowser

Write-Host "`n安装完成！目录: $TargetDir" -ForegroundColor Green
Write-Host "  • 若需显示 Antigravity 5h/周额度，请配套安装 agy-lite:" -ForegroundColor White
Write-Host "    https://github.com/XXXAbit7/agy-lite" -ForegroundColor Cyan
Write-Host "  • 如需开机静默自启，双击目录中的「开启开机自启.bat」" -ForegroundColor White
