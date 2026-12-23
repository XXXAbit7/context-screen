$ErrorActionPreference = "Stop"
$StartupDir = [Environment]::GetFolderPath("Startup")
$ShortcutPath = Join-Path $StartupDir "AQM-AL00-PC-Monitor.lnk"

if (Test-Path $ShortcutPath) {
  Remove-Item $ShortcutPath -Force
  Write-Host "已移除开机自启快捷方式: $ShortcutPath" -ForegroundColor Green
} else {
  Write-Host "未找到开机自启快捷方式，无需移除。" -ForegroundColor Yellow
}
