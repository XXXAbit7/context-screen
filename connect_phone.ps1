param(
  [int]$Port = 8765
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $MyInvocation.MyCommand.Path
$AdbLocal = Join-Path $Root "tools\platform-tools\adb.exe"
$Adb = if (Test-Path $AdbLocal) { $AdbLocal } else { (Get-Command adb -ErrorAction SilentlyContinue).Source }

if (-not $Adb) {
  Write-Host "[错误] 未找到 ADB。请安装 Android Platform Tools (winget install Google.PlatformTools) 或放入 tools\platform-tools\adb.exe" -ForegroundColor Red
  exit 1
}

Write-Host "[1/3] 检查已连接的 Android 设备..." -ForegroundColor Cyan
& $Adb start-server | Out-Null
$devices = & $Adb devices -l
Write-Host ($devices -join "`n")

if ($devices -match "unauthorized") {
  Write-Host "[提示] 请在手机屏幕上勾选「始终允许」并点击「确定」！" -ForegroundColor Yellow
  exit 2
}

if (-not ($devices -match "\bdevice\b")) {
  Write-Host "[提示] 未检测到可用设备，请确认 USB 线连接及 USB 调试已开启。" -ForegroundColor Yellow
  exit 3
}

Write-Host "[2/3] 配置 USB 端口转发 (tcp:$Port -> tcp:$Port)..." -ForegroundColor Cyan
& $Adb reverse "tcp:$Port" "tcp:$Port"

Write-Host "[3/3] 唤醒手机并打开黑底监控面板..." -ForegroundColor Cyan
& $Adb shell input keyevent KEYCODE_WAKEUP | Out-Null
& $Adb shell am start -a android.intent.action.VIEW -d "http://127.0.0.1:$Port/" | Out-Null

Write-Host "完成！手机监控页: http://127.0.0.1:$Port/" -ForegroundColor Green
