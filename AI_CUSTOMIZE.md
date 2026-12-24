# AI 自定义改造指南（AI_CUSTOMIZE.md）

想用 **Antigravity / Cursor / Claude / ChatGPT** 帮自己改 UI、加新软件模式、或者适配你自己的无线键鼠耳机？
**直接把下面的文件清单 + 对应提示词模板发给 AI 即可。**

---

## 一、先看清：什么需求丢什么文件给 AI？

> **💡 如果你用的是网页版/手机版对话 AI（ChatGPT / DeepSeek / 豆包 / Claude 等，无法直接扫描你电脑）**：  
> 先双击项目根目录下的 **`导出本机信息给AI.bat`**，2 秒后会生成一份**不含任何密码、Token、浏览记录的只读 `my_pc_info.txt`**（内含你的外设 VID/PID、蓝牙电量设备、驱动软件与进程名）。  
> 然后把 **`my_pc_info.txt` + 下表对应的文件 + 提示词模板** 一起发给 AI 即可！

| 你想改什么 | 丢给 AI 的文件 | 改完是否需要重编 `.exe` |
| :--- | :--- | :---: |
| **只改城市 / 边距 / 启用模式 / 游戏列表 / 轮询间隔** | `config.json`（不需要改代码） | 否（重启即可） |
| **改 UI 配色 / 字号 / 卡片文字 / 布局** | `static/phone.html` | Go 版需重编；Python 版刷新即生效 |
| **新增一个软件自动切换模式（如 VS Code / PR / Photoshop）** | `static/phone.html` + `integrations.go` + `sys_win.go` + `main.go`（如用 Python 则改 `server.py`） | 是 |
| **适配你自己的无线鼠标 / 键盘 / 耳机电量** | `integrations.go`（或 Python 版 `server.py`）+ 你本机设备信息 | 是 |
| **替换 / 新增顶部应用 Logo** | `static/logos/<name>.png`（建议 `128×128` 透明 PNG）+ `static/phone.html` | 是 |

---

## 二、外设电量真实兼容说明（诚实清单）

目前**不是所有品牌外设都能自动识别**，真实支持情况如下：

| 品牌 / 设备 | 当前支持情况 | 说明 |
| :--- | :---: | :--- |
| **标准蓝牙设备**（蓝牙耳机、手柄、部分蓝牙鼠键） | ✅ 自动探测 | Go 版通过 Windows PnP 标准电池属性自动读取（每 15s 缓存一次） |
| **雷蛇 Razer Synapse 4 无线设备** | ✅ 自动探测 | 自动扫描 Synapse 4 日志中**所有**带 `powerStatus` 的设备（不写死型号/PID）；非预设型号会显示日志英文名或 `Razer #<pid>` |
| **贱驴 R2（`VID_3151`）** | ⚠️ 仅此型号 | 有线 `PID_4015` 显示 `100% / 有线连接`；2.4G `PID_4011`：Python 版走只读 `HID 0xF7` 查电量，Go 版目前检测在线状态 |
| **罗技 / 赛睿 / ROG / 雷柏 / VGN / ATK / 蓝牙耳机等** | ❌ 暂未内置 | 若本机无上述设备，外设卡片会显示 `未检测到支持的无线外设`；请用下方 **模板 2** 让 AI 为你的设备加适配器 |

---

## 三、直接复制给 AI 的提示词模板

### 模板 1：新增一个软件情境模式（例：VS Code / Premiere / Figma）

```text
我用的是开源项目 context-screen（情境副屏）。
请帮我新增一个前台软件自动切换模式，要求如下：

1. 目标软件名称：<例如：VS Code>
2. 进程名：<例如：Code.exe>
3. 顶部模式标签与颜色：<例如：VSCode / #3b82f6>
4. 需要展示的参数（保持 3×2 卡片网格，共 6 张卡片）：
   - <卡片1：例如 当前工作区/文件名（从窗口标题提取）>
   - <卡片2：例如 自身内存占用>
   - <卡片3：CPU / 频率>
   - <卡片4：内存占用>
   - <卡片5：GPU / 显存>
   - <卡片6：保留外设电量卡片>

修改约束：
- Row 1（时间 + 动态 Logo + 天气）必须永远置顶常驻，不要删改。
- Go 后端请改 sys_win.go（getForegroundApp 加进程映射）、integrations.go（如需新采集函数）、main.go（把字段塞进 StatsPayload）。
- 前端 static/phone.html：新增 <div class="mode-grid hidden" id="mode-<key>">，并在 MODE_LABELS、applyMode()、renderStats() 中接入。
- 仅使用只读、零内核驱动、零注入方式；无法读取的指标写 "--"，严禁编造假数据。
- 注意 applyMode() 使用 lastIconKey 缓存判断，不要每秒重写 iconEl.innerHTML。
- 改完后告诉我如何用 go build -ldflags "-H windowsgui" -o context-screen.exe . 重新编译。
```

### 模板 2：适配你自己的无线鼠标 / 键盘 / 耳机电量

```text
我用的是开源项目 context-screen（情境副屏），我的外设不是雷蛇也不是贱驴 R2，请帮我新增只读电量读取适配器。

我的设备清单：
- 耳机：<品牌型号，例如：HyperX Cloud III Wireless / 罗技 G Pro X 2>
- 鼠标：<品牌型号，例如：罗技 GPW 3 / 雷柏 VT9 Pro>
- 键盘：<品牌型号，例如：VGN S99 / ATK>
- 我电脑上装的驱动软件：<例如：Logitech G HUB / SteelSeries GG / 无>

要求：
1. 先在本机只读排查这些设备是否有可用的本地日志、Windows 蓝牙电池属性或公开只读 HID 协议（严禁写配置、严禁装内核驱动）。
2. 在 integrations.go（或 Python 版 server.py）中按以下统一 JSON 结构输出每个设备：
   {
     "slot": "unique_id",
     "kind": "耳机 | 鼠标 | 键盘 | 外设",
     "name": "显示名称",
     "level": 0-100 或 null,
     "status": "充电中 | 使用中 | 有线连接 | 离线",
     "online": true/false,
     "source": "来源简称"
   }
3. 有线连接时若无法读真实电量，可按需返回 level: 100 / status: "有线连接"；读取不到时如实返回 level: null，不要编造电量。
4. 改完后先验证 /api/stats 的 peripherals 字段返回正确，再帮我重编 context-screen.exe。
```

### 模板 3：微调 UI 字体 / 配色 / 间距 / 卡片文案

```text
请帮我修改 context-screen（情境副屏）的 static/phone.html，要求：
- <例如：把 AGY 模式里的「费用」换成「今日费用」，并把大字号再放大 2px>
- <例如：把整体主色调改成琥珀橙色 / 把显卡温度颜色阈值调低>

约束：
- 保持纯黑 OLED 背景（#000000）与 3×3 网格对齐，避免横向溢出或文字被裁切。
- Row 1 顶部时间与天气栏必须永远置顶常驻。
- 左侧水滴屏避让边距由后端 config.json 的 ui.safe_area_left_px 控制，不要硬编码覆盖。
- 改完后如果我用的是 Go 单文件版，提醒我重编 context-screen.exe（不要加 -s -w）。
```

### 模板 4：改完代码后重新编译并重启

```powershell
# 1. 先停掉正在运行的旧进程
Stop-Process -Name "context-screen" -Force -ErrorAction SilentlyContinue

# 2. 重新编译无窗口单文件（不要加 -s -w，避免部分杀软误报）
go build -ldflags "-H windowsgui" -o context-screen.exe .

# 3. 静默启动
powershell -ExecutionPolicy Bypass -File .\start.ps1 -NoBrowser
```

---

## 四、给 AI 的通用开发规范（可一并粘贴）

- **单文件内嵌**：Go 版使用 `//go:embed static/phone.html static/logos/*.png`，新增静态 Logo 必须放在 `static/logos/` 下并重新编译。
- **不改核心安全边界**：仅绑定 `127.0.0.1`、不提取用户凭证/Token、不注入游戏进程、不安装内核驱动。
- **共享组件不误删**：`static/phone.html` 中的 `diskHtml` 被 `OBS` 与 `Illustrator` 模式共用，`renderPeriphList()` 被所有模式共用，删改某个模式前务必搜索引用。
