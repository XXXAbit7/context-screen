$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $MyInvocation.MyCommand.Path
$VenvDir = Join-Path $Root ".venv"
$PythonExe = Join-Path $VenvDir "Scripts\python.exe"

Write-Host "[1/4] 检查 Python 环境..." -ForegroundColor Cyan
if (-not (Test-Path $PythonExe)) {
  $sysPy = Get-Command python -ErrorAction SilentlyContinue
  if (-not $sysPy) {
    Write-Host "[错误] 未检测到 Python，请先安装 Python 3.10+ (winget install Python.Python.3.12)" -ForegroundColor Red
    exit 1
  }
  & $sysPy.Source -m venv $VenvDir
}

Write-Host "[2/4] 安装依赖 (psutil, hidapi)..." -ForegroundColor Cyan
& $PythonExe -m pip install --upgrade pip -q
& $PythonExe -m pip install -r (Join-Path $Root "requirements.txt")

Write-Host "[3/4] 初始化配置文件..." -ForegroundColor Cyan
$Cfg = Join-Path $Root "config.json"
$CfgExample = Join-Path $Root "config.example.json"
if (-not (Test-Path $Cfg) -and (Test-Path $CfgExample)) {
  Copy-Item $CfgExample $Cfg
  Write-Host "已生成 config.json（可按需修改天气城市、水滴屏边距与启用模式）" -ForegroundColor Green
}

Write-Host "[4/4] 检查可选组件 (ADB / Blender 插件)..." -ForegroundColor Cyan
$AdbLocal = Join-Path $Root "tools\platform-tools\adb.exe"
$AdbSys = Get-Command adb -ErrorAction SilentlyContinue
if (-not (Test-Path $AdbLocal) -and -not $AdbSys) {
  Write-Host "[提示] 未检测到 adb。请执行: winget install Google.PlatformTools 或将 platform-tools 放入 tools\platform-tools\" -ForegroundColor Yellow
} else {
  Write-Host "ADB 已就绪。" -ForegroundColor Green
}

$BlenderInstaller = Join-Path $Root "integrations\blender\install_blender_addon.ps1"
if (Test-Path $BlenderInstaller) {
  & $BlenderInstaller
}

Write-Host "`n安装完成！运行以下命令启动并拉起手机:" -ForegroundColor Green
Write-Host "  powershell -ExecutionPolicy Bypass -File .\start.ps1" -ForegroundColor White
