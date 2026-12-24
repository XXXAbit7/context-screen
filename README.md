<div align="center">
  <h1>情境副屏 · Context Screen</h1>
  <p>
    <strong>把闲置安卓手机变成会「随软件自动变形」的 USB 纯黑 OLED 情境副屏</strong><br />
    <em>Zero-driver, context-aware USB secondary monitor for spare Android OLED phones</em>
  </p>
  <p>
    <img src="https://img.shields.io/badge/platform-Windows%20%2B%20Android-38BDF8?style=flat-square" alt="Platform Windows + Android" />
    <img src="https://img.shields.io/badge/python-%3E%3D3.10-34D399?style=flat-square" alt="Python >= 3.10" />
    <img src="https://img.shields.io/badge/connection-USB%20adb%20reverse-6366F1?style=flat-square" alt="USB adb reverse" />
    <img src="https://img.shields.io/badge/driver-Zero%20Kernel%20Driver-22C55E?style=flat-square" alt="Zero Kernel Driver" />
    <img src="https://img.shields.io/badge/license-MIT-F59E0B?style=flat-square" alt="MIT License" />
  </p>
  <p>
    <a href="https://github.com/XXXAbit7/context-screen/releases/latest"><strong>下载免安装版</strong></a> ·
    <a href="#手机端准备推荐必看">手机端准备</a> ·
    <a href="#核心亮点">核心亮点</a> ·
    <a href="#小白-5-分钟上手小教程">上手小教程</a> ·
    <a href="#配套插件-agy-lite必须看">配套插件 Agy Lite</a> ·
    <a href="#7-大自动切换模式">7 大模式</a> ·
    <a href="./AI_CUSTOMIZE.md"><strong>AI 自定义模板</strong></a> ·
    <a href="#配置文件-configjson">配置说明</a>
  </p>
</div>

---

## 📦 直接下载免安装完整包（最推荐 · 双击即用）

> **[➡️ 点击前往 Releases 下载 `ContextScreen-v1.0.1-win64.zip`](https://github.com/XXXAbit7/context-screen/releases/latest)**（仅 `10.6 MB`）

- **已内置 `adb.exe`**（无需单独安装 Android Platform Tools）
- **无需装 Python、无需装 Go、无黑框弹窗**
- **用法**：下载解压 → 手机开「USB 调试」插线 → **双击 `context-screen.exe`** 即可静默启动并在手机自动打开监控面板！

---

## 手机端准备（推荐必看）

把闲置旧安卓机改造成一块「**无边框、无广告、不卡顿**」的纯黑副屏，建议先花 3 分钟做这三步：

### 1. 手机浏览器推荐：**Via 浏览器**（极简轻巧、原生全屏）
- 本项目实机使用的是 **Via 浏览器**（包名 `mark.via.gp`，仅几 MB、零广告、极低内存占用，非常适合老旧安卓机）。
- 安装后建议在 Via 内完成以下设置：
  1. **打开全屏模式**：底部菜单 **`≡` → 设置 → 通用 / 界面 → 全屏模式**（或直接打开 `http://127.0.0.1:8765/` 后在菜单中开启 **全屏**，自动隐藏地址栏与底部工具栏）。
  2. **锁定横屏显示**：菜单 **`≡` → 设置 → 通用 → 屏幕方向 → 横屏**（或在手机下拉控制中心关闭自动旋转并横屏）。
  3. **保持常亮**：前端已内置 `Screen Wake Lock` 请求；若旧系统仍自动息屏，可在 **开发者选项 → 不锁定屏幕（充电时保持唤醒）** 打开。
  4. **添加到桌面（可选）**：打开 `http://127.0.0.1:8765/` 后菜单选择 **添加到主页**，以后点击图标即可直接进入。

### 2. 用 **搞机工具箱网页版** 精简手机 & 隐藏状态栏（免装客户端）
> 🔗 **搞机工具箱网页版（WebADB）**：**[https://czjam.github.io/gjgjxweb/](https://czjam.github.io/gjgjxweb/)**（作者：晨钟酱Official，基于 Chromium WebUSB 直连手机，零安装）

1. **连接手机**：用 **Chrome / Edge** 打开 [https://czjam.github.io/gjgjxweb/](https://czjam.github.io/gjgjxweb/) → 手机开启「开发者选项 → **USB 调试**」→ 插线后点网页 **`连接设备`** → 手机勾选「始终允许」并确定。
2. **精简/卸载系统默认无用软件（释放内存与后台）**：
   - 进入左侧 **`软件管理`**。
   - 选中平时副屏用不到的预装软件或系统臃肿应用，建议优先选择 **`冻结 / 停用`**（桌面上消失且不占后台，随时可点 **`启用`** 恢复）；确认不需要再点 **`卸载`** 或 **`保留数据卸载`**。
   - ⚠️ **安全提醒**：切勿卸载/停用 **系统桌面、输入法、Android System WebView、系统设置** 以及你正在使用的 **Via 浏览器**。
3. **隐藏顶部状态栏与底部导航栏（沉浸全屏）**：
   - 进入左侧 **`系统界面`**。
   - 开启 **`沉浸模式`**（隐藏状态栏 / 导航栏），或按需使用 **`状态栏图标隐藏`**（如隐藏蓝牙、闹钟、通知图标），让副屏真正贴边纯黑无干扰。
   - 等价 ADB 命令行备选（不想开网页时可用）：
     ```powershell
     # 开启全局沉浸模式（隐藏状态栏 + 导航栏）
     adb shell settings put global policy_control immersive.full=*

     # 随时恢复正常显示
     adb shell settings put global policy_control null
     ```

---

## 核心亮点

与传统「只显示 CPU/GPU 温度」的静态副屏不同，本项目会**实时感知 Windows 前台窗口并自动变形**：

- **置顶常驻信息栏**：无论切到什么模式，顶部永远保留**时间 + 日期 + 动态应用 Logo + 实时天气**（Open-Meteo，无编造数据）。
- **7 大软件情境模式自动切换**：点击顶部 Logo 也可手动锁定/循环切换模式。
- **零内核驱动、零注入**：纯用户态运行，不装 `WinRing0`/`PawnIO` 等驱动，不注入游戏进程；FPS 通过官方 NVIDIA FrameViewSDK `PresentMon_x64.exe` ETW 零侵入采集。
- **USB `adb reverse` 直连 + 拔插自动重连**：不依赖 Wi-Fi、不暴露局域网端口；内置 `AdbReconnectWatchdog`，手机拔插后几秒内自动恢复转发并拉起面板。
- **OLED 纯黑极简 + 超低开销**：自带微距像素偏移防烧屏与屏幕常亮。现已提供 **Go 零依赖单文件后端**（直连 `nvml.dll`，无黑框、免装 Python），实测整机 CPU 仅 **`~0.1%`**、物理内存 **`~48 MB`**（含 `adb.exe` 共 `~64 MB`）。
- **外设电量探测（诚实说明）**：**Windows 标准蓝牙设备**（蓝牙耳机/手柄等）与 **雷蛇 Razer Synapse 4** 无线设备均自动探测；**贱驴 R2** 精确适配有线/2.4G；**罗技 / 赛睿 / ROG / 雷柏等私有 2.4G 暂未内置**，可用 **`导出本机信息给AI.bat`** + [AI_CUSTOMIZE.md](./AI_CUSTOMIZE.md) 一键让任意对话 AI 帮你的设备加适配器。

---

## 一行代码快速安装（推荐）

打开 Windows **PowerShell**，直接粘贴运行这一行（自动下载到 `%USERPROFILE%\context-screen`、创建虚拟环境、安装依赖、配置 Blender 导出插件，并以 **`pythonw.exe` 无黑框静默启动**）：

```powershell
irm https://raw.githubusercontent.com/XXXAbit7/context-screen/main/one-line-install.ps1 | iex
```

> 首次使用记得在手机上开启「USB 调试」；如需显示 Antigravity 额度，请配套安装 **[Agy Lite](https://github.com/XXXAbit7/agy-lite)**。

---

## Go 单文件构建（免装 Python，强烈推荐）

本项目已提供**零第三方依赖**的 Go 后端（`go.mod` / `main.go` / `sys_win.go` / `integrations.go` / `config.go`），前端 `static/phone.html` 与透明 PNG Logo 全部通过 `//go:embed` 内嵌进单个 `.exe`，且直连 **`nvml.dll`**（无 `nvidia-smi` 子进程、无黑框）：

```powershell
# 编译无窗口单文件 context-screen.exe（不要加 -s -w，避免部分杀软误报）
go build -ldflags "-H windowsgui" -o context-screen.exe .

# 运行（start.ps1 会自动优先启动 context-screen.exe）
powershell -ExecutionPolicy Bypass -File .\start.ps1
```

| 版本 | 物理内存 (RSS, 含 `adb.exe`) | 整机 CPU（32 线程） | 依赖 |
| :--- | :---: | :---: | :--- |
| **Go 单文件版** | **`64.3 MB`**（主进程 `47.9 MB`） | **`~0.12%`** | **零依赖、无黑框、直连 NVML** |
| Python 原版 (`server.py`) | `76.0 MB`（主进程 `51.7 MB`） | `~0.73%` | 需 Python + `psutil` + `hidapi` |

---

## 小白 5 分钟上手小教程

只需要 **1 台 Windows 电脑 + 1 部闲置安卓手机 + 1 根数据线**，不用同 Wi-Fi，不用装驱动：

### 第 1 步：打开手机「USB 调试」
1. 打开手机 **设置 → 关于手机**，连续点击 **版本号** 7 次开启开发者选项。
2. 返回 **设置 → 系统和更新 / 更多设置 → 开发者选项**，打开 **USB 调试**。
3. 用数据线连上电脑，手机弹出「允许 USB 调试吗？」时勾选 **始终允许** 并点 **确定**。

### 第 2 步：安装电脑端依赖
1. 确认已安装 **Python 3.10+** 与 **ADB**（推荐终端一行命令安装 ADB：`winget install Google.PlatformTools`）。
2. 解压或 `git clone` 本仓库后，直接双击运行 **`install.bat`**（会自动建虚拟环境、装依赖、生成 `config.json`，并自动安装 Blender 导出插件）。

### 第 3 步：启动并拉起手机副屏
在仓库目录运行：
```powershell
powershell -ExecutionPolicy Bypass -File .\start.ps1
```
手机会自动唤醒并打开纯黑 OLED 监控面板。建议在手机浏览器里把屏幕**横屏 + 全屏**，放在显示器下方当常驻副屏。

### 第 4 步：配合 `agy-lite` 显示 AGY 额度（强烈推荐）
去 **[https://github.com/XXXAbit7/agy-lite](https://github.com/XXXAbit7/agy-lite)** 按说明安装并重启 Antigravity，本项目会自动读取其本机快照端口，切到 Antigravity 时立即显示 **5 小时额度、周额度、重置倒计时、TPS 与费用**。

### 第 5 步：日常使用小技巧
- **手动切模式 / 锁定模式**：直接点手机顶部中间的 **应用 Logo** 或右上角 **`自动 · XXX` 徽章**，即可循环切换或锁定某个视图。
- **改天气城市 & 水滴屏边距**：用记事本打开生成的 `config.json`，修改 `"city"` 和 `"safe_area_left_px"`（如 `8`、`10`、`20`），重启服务并刷新手机即可。
- **拔插自动重连**：USB 拔插后后台几秒会自动重连；如未自动打开，双击 **`重连手机.bat`**。
- **开机自启**：双击 **`开启开机自启.bat`** 即可随 Windows 静默启动，想取消双击 **`取消开机自启.bat`**。

---

## 用 AI 自定义（加新模式 / 适配你的外设 / 改 UI）

想自己让 AI 帮你新增软件模式（如 VS Code、PR、Figma）、适配你自己的无线键鼠耳机（如罗技、赛睿、雷柏、蓝牙耳机）、或调整排版配色？

> 🔗 **直接打开 👉 [`AI_CUSTOMIZE.md`](./AI_CUSTOMIZE.md)**（用网页版对话 AI 也可先双击 **`导出本机信息给AI.bat`** 生成隐私安全的 `my_pc_info.txt`，再连同模板丢给 ChatGPT / DeepSeek / 豆包 / Claude 即可）。

---

## 配套插件：Agy Lite（强烈推荐）

Antigravity（AGY）模式的所有实时数据——**5 小时额度剩余、周额度剩余、重置倒计时、TPS 速率、上下文窗口占用、Prompt Cache 命中率、本会话费用与任务阶段**——均直接通过本机回环接口只读读取自开源插件 **[Agy Lite](https://github.com/XXXAbit7/agy-lite)**：

> 🔗 **Agy Lite 插件仓库**：**[https://github.com/XXXAbit7/agy-lite](https://github.com/XXXAbit7/agy-lite)**

### 配合使用步骤
1. 先按 [Agy Lite 官方文档](https://github.com/XXXAbit7/agy-lite) 安装并启动 `agy-lite`（Windows + Antigravity 2.0，需 Node.js >= 22.5，零 npm 依赖）。
2. 启动本项目 `server.py`——**无需任何额外配置**，后端会自动从 `~/.gemini/antigravity/sidecar_data/agy-lite/panel/logs/sidecar.log` 探测 `agy-lite` 的本机监听端口并拉取 `/api/snapshot`。
3. 如未安装 `agy-lite`，其他 6 个硬件/软件模式仍可正常独立运行；AGY 额度卡片会提示安装并启动 `agy-lite`。

---

## 7 大自动切换模式

| 模式 | 触发进程 / 识别方式 | 副屏核心显示内容 |
| :--- | :--- | :--- |
| **硬件总览** (`default`) | 桌面 / 其他软件 | 3×3 对齐网格：`CPU`（频率/G/温度/功耗）、`GPU`（频率/G/温度/功耗）、`RAM`（占用/总量/可用/频率）、`C:/D:` 磁盘与读写速率、网络上下行与 Top 3 进程、外设电量 |
| **Antigravity** (`agy`) | `Antigravity.exe` / `agy.exe` | 实时 `TPS`、均速、费用、耗时、轮/步、阶段徽章、上下文窗口、缓存命中率、**5 小时额度剩余 + 重置倒计时**、**周额度剩余 + 重置倒计时**（由 [Agy Lite](https://github.com/XXXAbit7/agy-lite) 提供） |
| **浏览器** (`browser`) | `chrome.exe` / `msedge.exe` / `firefox.exe` / `brave.exe` | 页面标题、**真实打开标签页数量**（Windows UIAutomation）、浏览器总内存与进程数、网络速率 Hero、CPU/RAM/GPU 负载、外设电量 |
| **Adobe Illustrator** (`ai`) | `Illustrator.exe` | 当前文档名 + 未保存 `*`、**文件格式**（`AI`/`SVG`/`PDF` 等）、**真实文件大小**（MB/KB）、缩放/色彩模式、自身内存、GPU 加速与显存、磁盘读写、外设电量（无网络卡片） |
| **Blender** (`blender`) | `blender.exe` | **面数（Faces）、顶点数（Verts）**、三角面/物体数/工程名、**显存（VRAM）**、**内存（RAM）**、GPU 渲染功耗与频率、磁盘写入、外设电量 |
| **OBS Studio** (`obs`) | `obs64.exe` / `obs32.exe` | 运行状态、自身内存、**上行/下行带宽**、GPU 编码负载/温度/功耗/显存、`C:/D:` 录制剩余空间与写入速率、RAM 与 CPU 频率、外设电量 |
| **游戏模式** (`game`) | 常见游戏 + `\steamapps\common\` + `config.json` 自定义 | **实时 `FPS` / `1% Low` / 帧生成耗时 ms**（PresentMon ETW）、GPU 核心参数 Hero、CPU/RAM、网络速率、外设电量 |

---

## 工作原理

```mermaid
flowchart LR
  subgraph PC["Windows 电脑 (127.0.0.1:8765)"]
    A["server.py (psutil / nvidia-smi / Win32)"]
    B["Agy Lite Sidecar<br/>(/api/snapshot)"]
    C["Blender Exporter<br/>(~/.pc-monitor/blender_stats.json)"]
    D["PresentMon_x64.exe<br/>(仅游戏前台按需启动)"]
    E["Razer Synapse 日志 / HID"]
  end
  B -->|"本机回环只读"| A
  C -->|"每 2s 写入"| A
  D -->|"ETW 零注入"| A
  E -->|"自动探测"| A
  A -->|"SSE / USB adb reverse"| F["旧安卓手机浏览器<br/>(纯黑 OLED 界面)"]
```

---

## 快速开始

### 1. 环境要求
- **Windows 10 / 11** + **Python 3.10+**
- **Android 手机**（开启「开发者选项 → USB 调试」，用数据线连接电脑）
- **ADB 工具**：`winget install Google.PlatformTools`，或自行下载放到 `tools/platform-tools/adb.exe`
- **（可选，强烈推荐）** 安装 **[Agy Lite](https://github.com/XXXAbit7/agy-lite)** 以启用 AGY 实时额度与会话监控
- **（可选）** NVIDIA **FrameViewSDK**（提供 `PresentMon_x64.exe` 以启用游戏 FPS 监控）

### 2. 一键安装
双击 **`install.bat`**，或在 PowerShell 中运行：
```powershell
powershell -ExecutionPolicy Bypass -File .\setup.ps1
```
该脚本会自动：
1. 创建 `.venv` 并安装 `requirements.txt`（`psutil`、`hidapi`）。
2. 从 `config.example.json` 生成本地 `config.json`。
3. 检查 `adb` 是否可用。
4. 自动探测所有已安装的 Blender 版本并安装只读统计导出脚本 `pc_monitor_stats.py`（重启 Blender 生效）。

### 3. 启动并拉起手机
```powershell
powershell -ExecutionPolicy Bypass -File .\start.ps1
```
- 首次连接时，请在手机屏幕勾选「始终允许 USB 调试」并点「确定」。
- 手机断开重连时，可直接双击 **`重连手机.bat`**（后台守护通常会自动重连）。
- 需要开机自启可双击 **`开启开机自启.bat`**，取消双击 **`取消开机自启.bat`**。

---

## 配置文件 `config.json`

`config.json` 已被 `.gitignore` 忽略，首次安装时从 `config.example.json` 自动生成：

```json
{
  "server": { "host": "127.0.0.1", "port": 8765 },
  "weather": { "city": "" },
  "ui": {
    "safe_area_left_px": 10,
    "enabled_modes": ["default", "agy", "browser", "ai", "blender", "obs", "game"]
  },
  "agy_lite": {
    "enabled": true,
    "url": "",
    "log_path": ""
  },
  "blender": { "stats_path": "" },
  "apps": { "extra_games": [] },
  "peripherals": {
    "razer_synapse": true,
    "jamesdonkey_r2": true
  },
  "polling": {
    "gpu_interval_s": 1,
    "adb_watchdog_s": 3
  }
}
```

| 字段 | 说明 |
| :--- | :--- |
| `weather.city` | 天气城市名（如 `"临夏市"`、`"Beijing"`），留空则可在手机端点击天气卡片定位 |
| `ui.safe_area_left_px` | 左侧避让边距（像素），适配水滴屏/挖孔屏前摄 |
| `ui.enabled_modes` | 启用的情境模式列表，不需要的模式可从数组中移除 |
| `agy_lite.url` | 留空时自动从 `sidecar.log` 探测 [Agy Lite](https://github.com/XXXAbit7/agy-lite) 端口；也可手动指定如 `"http://127.0.0.1:10630"` |
| `blender.stats_path` | 留空时自动读取 `~/.pc-monitor/blender_stats.json` |
| `apps.extra_games` | 额外要识别为游戏模式的进程名列表（如 `["mygame.exe"]`） |
| `polling.gpu_interval_s` | `nvidia-smi` 轮询间隔（秒），调大为 `2` 可进一步降低 CPU 占用 |
| `polling.adb_watchdog_s` | ADB 拔插重连检查间隔（秒），调大为 `6` 可进一步降低开销 |

---

## 安全与隐私

- **100% 本机回环**：默认仅绑定 `127.0.0.1:8765`，不监听局域网或公网。
- **不读取凭证/Token**：对接 [Agy Lite](https://github.com/XXXAbit7/agy-lite) 仅通过公开的本机 `/api/snapshot` 只读接口，不读取 Antigravity CSRF token 或内部 RPC。
- **不修改外设配置 / 不注入游戏**：键盘电量仅发送只读 `HID 0xF7` 查询；FPS 使用官方 ETW `PresentMon_x64.exe`。
- **零隐私上报**：除天气查询请求 `Open-Meteo` 外无任何外部联网行为。

---

## 常见问题

**Q：AGY 模式里 5 小时额度和周额度显示 `--`？**  
请确认已安装并启动 **[Agy Lite](https://github.com/XXXAbit7/agy-lite)**，且其左侧 CDP 连接指示灯为绿色（能够获取全模型额度）。

**Q：Blender 模式没有显示面数和顶点数？**  
运行 `integrations\blender\install_blender_addon.ps1`，然后重启 Blender 即可自动向 `~/.pc-monitor/blender_stats.json` 导出统计数据。

**Q：游戏模式没有显示 FPS？**  
本机需安装 NVIDIA FrameViewSDK（`C:\Program Files\NVIDIA Corporation\FrameViewSDK\bin\PresentMon_x64.exe`）。部分受保护游戏可能需要以管理员权限启动 `server.py`。

**Q：手机不是水滴屏，或者边距太宽/太窄？**  
修改 `config.json` 中的 `ui.safe_area_left_px` 后刷新手机页面即可。

---

## 目录结构

```text
.
├── server.py                             # 后端主服务 (HTTP + SSE + 硬件/应用/外设采集)
├── static/
│   ├── phone.html                        # 纯黑 OLED 情境副屏前端
│   └── logos/                            # 透明 128×128 应用图标 (Chrome/AI/Blender/OBS/Steam)
├── integrations/blender/
│   ├── pc_monitor_stats.py               # Blender 只读面数/顶点导出脚本 (3.x/4.x/5.x)
│   └── install_blender_addon.ps1         # 自动探测所有 Blender 版本并安装
├── config.example.json                   # 通用配置模板
├── requirements.txt                      # Python 依赖 (psutil, hidapi)
├── install.bat / setup.ps1               # 一键环境安装脚本
├── start.ps1 / connect_phone.ps1         # 启动与手机连接脚本
├── 开启开机自启.bat / 取消开机自启.bat / 重连手机.bat
└── LICENSE                               # MIT
```

## License

[MIT](./LICENSE)
