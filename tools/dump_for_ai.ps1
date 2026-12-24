$ErrorActionPreference = "SilentlyContinue"
$Root = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
$Out = Join-Path $Root "my_pc_info.txt"

$lines = New-Object System.Collections.Generic.List[string]
$lines.Add("=== Context Screen 本机只读诊断报告（可安全发给对话 AI，不含密码/Token/浏览记录） ===")
$lines.Add("生成时间: $(Get-Date -Format 'yyyy-MM-dd HH:mm:ss')")
$lines.Add("")

# 1. Hardware summary
$os = Get-CimInstance Win32_OperatingSystem
$cpu = Get-CimInstance Win32_Processor | Select-Object -First 1
$gpus = Get-CimInstance Win32_VideoController | Select-Object -ExpandProperty Name
$lines.Add("[系统与硬件]")
$lines.Add("OS: $($os.Caption) ($($os.Version))")
$lines.Add("CPU: $($cpu.Name) ($($cpu.NumberOfLogicalProcessors) 逻辑线程)")
$lines.Add("GPU: $($gpus -join ' / ')")
$lines.Add("NVML_DLL: $(Test-Path 'C:\Windows\System32\nvml.dll')")
$lines.Add("PresentMon: $(Test-Path 'C:\Program Files\NVIDIA Corporation\FrameViewSDK\bin\PresentMon_x64.exe')")
$lines.Add("")

# 2. Optional integrations
$agyLog = Join-Path $env:USERPROFILE ".gemini\antigravity\sidecar_data\agy-lite\panel\logs\sidecar.log"
$blDir = Join-Path $env:APPDATA "Blender Foundation\Blender"
$lines.Add("[可选配套组件]")
$lines.Add("agy-lite 日志存在: $(Test-Path $agyLog)")
$lines.Add("Blender 配置目录存在: $(Test-Path $blDir)")
if (Test-Path $blDir) {
  $vers = (Get-ChildItem $blDir -Directory | Select-Object -ExpandProperty Name) -join ", "
  $lines.Add("已检测 Blender 版本: $vers")
}
$lines.Add("")

# 3. Peripheral driver software
$lines.Add("[已安装外设驱动软件检测]")
$drivers = @(
  @{ Name="Razer Synapse 4"; Path="$env:LOCALAPPDATA\Razer\RazerAppEngine\User Data\Logs" },
  @{ Name="Logitech G HUB"; Path="$env:LOCALAPPDATA\LGHUB" },
  @{ Name="SteelSeries GG"; Path="$env:ProgramData\SteelSeries\GG" },
  @{ Name="Corsair iCUE"; Path="$env:APPDATA\Corsair\CUE5" },
  @{ Name="ASUS Armoury Crate"; Path="$env:ProgramData\ASUS\ARMOURY CRATE" }
)
foreach ($drv in $drivers) {
  if (Test-Path $drv.Path) {
    $lines.Add("- $($drv.Name): 已检测到 ($($drv.Path))")
  }
}
$lines.Add("")

# 4. Windows Bluetooth / PnP battery devices
$lines.Add("[Windows 标准蓝牙/PnP 电池设备]")
$btKey = '{104EA319-6EE2-4701-BD47-8DDBF425BBE5} 2'
$foundBt = 0
$devs = Get-PnpDevice -PresentOnly | Where-Object { $_.InstanceId -like 'BTHENUM\*' -or $_.InstanceId -like 'BTHLEDEVICE\*' -or $_.Class -in @('Bluetooth','MEDIA') }
foreach ($d in $devs) {
  $p = Get-PnpDeviceProperty -InstanceId $d.InstanceId -KeyName $btKey
  if ($p -and $null -ne $p.Data) {
    $lines.Add("- $($d.FriendlyName) | 电量: $($p.Data)% | ID: $($d.InstanceId)")
    $foundBt++
  }
}
if ($foundBt -eq 0) { $lines.Add("- (未检测到带标准电池属性的蓝牙设备)") }
$lines.Add("")

# 5. Connected USB HID devices (VID/PID + FriendlyName only, deduplicated)
$lines.Add("[已连接 HID / USB 外设 (仅 VID/PID 与名称)]")
$hids = Get-PnpDevice -PresentOnly | Where-Object { $_.Class -in @('HIDClass','Mouse','Keyboard') -and $_.InstanceId -match 'VID_[0-9A-Fa-f]{4}&PID_[0-9A-Fa-f]{4}' } |
  Sort-Object FriendlyName -Unique
$seenVid = @{}
foreach ($h in $hids) {
  if ($h.InstanceId -match '(VID_[0-9A-Fa-f]{4}&PID_[0-9A-Fa-f]{4})') {
    $vp = $Matches[1]
    $sig = "$vp|$($h.FriendlyName)"
    if (-not $seenVid.ContainsKey($sig)) {
      $seenVid[$sig] = $true
      $lines.Add("- $($h.Class) | $($h.FriendlyName) | $vp")
    }
  }
}
$lines.Add("")

# 6. Active desktop process names (no window titles, no args, privacy-safe)
$lines.Add("[当前正在运行的常见桌面进程名 (不含窗口标题与隐私)]")
$pnames = Get-Process | Where-Object { $_.MainWindowHandle -ne 0 } | Select-Object -ExpandProperty ProcessName -Unique | Sort-Object
$lines.Add(($pnames | ForEach-Object { "$_.exe" }) -join ", ")

$lines -join "`r`n" | Set-Content -Path $Out -Encoding UTF8
Write-Host "已生成安全只读诊断报告: $Out" -ForegroundColor Green
Write-Host "现在可以把 my_pc_info.txt 和 AI_CUSTOMIZE.md 里的模板一起发给任意对话 AI（ChatGPT / DeepSeek / 豆包 / Claude）！" -ForegroundColor Cyan
