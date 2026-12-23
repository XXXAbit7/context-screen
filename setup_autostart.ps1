$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $MyInvocation.MyCommand.Path
$StartScript = Join-Path $Root "start.ps1"
$StartupDir = [Environment]::GetFolderPath("Startup")
$ShortcutPath = Join-Path $StartupDir "AQM-AL00-PC-Monitor.lnk"

$WshShell = New-Object -ComObject WScript.Shell
$Shortcut = $WshShell.CreateShortcut($ShortcutPath)
$Shortcut.TargetPath = "powershell.exe"
$Shortcut.Arguments = "-NoProfile -ExecutionPolicy Bypass -WindowStyle Hidden -File `"$StartScript`" -NoBrowser"
$Shortcut.WorkingDirectory = $Root
$Shortcut.Description = "启动 AQM-AL00 黑底硬件监控副屏服务并连接手机"
$Shortcut.Save()

Write-Host "已开启开机自启！" -ForegroundColor Green
Write-Host "快捷方式位置: $ShortcutPath"
