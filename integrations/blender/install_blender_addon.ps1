$ErrorActionPreference = "Stop"
$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$Src = Join-Path $ScriptDir "pc_monitor_stats.py"
$BlenderRoot = Join-Path $env:APPDATA "Blender Foundation\Blender"

if (-not (Test-Path $BlenderRoot)) {
  Write-Host "[提示] 未检测到 Blender 配置目录: $BlenderRoot" -ForegroundColor Yellow
  exit 0
}

$Versions = Get-ChildItem -Path $BlenderRoot -Directory | Sort-Object Name
if (-not $Versions) {
  Write-Host "[提示] 未检测到已安装的 Blender 版本。" -ForegroundColor Yellow
  exit 0
}

$Installed = 0
foreach ($ver in $Versions) {
  $StartupDir = Join-Path $ver.FullName "scripts\startup"
  New-Item -ItemType Directory -Path $StartupDir -Force | Out-Null
  $Dst = Join-Path $StartupDir "pc_monitor_stats.py"
  Copy-Item -Path $Src -Destination $Dst -Force
  Write-Host "[完成] 已安装到 Blender $($ver.Name): $Dst" -ForegroundColor Green
  $Installed++
}

Write-Host "共安装 $Installed 个 Blender 版本。重启 Blender 后自动生效。" -ForegroundColor Cyan
