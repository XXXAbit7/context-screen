#!/usr/bin/env python3
"""Local PC context-aware OLED hardware monitor server for Android USB secondary displays."""

from __future__ import annotations

import argparse
import ctypes
import datetime as dt
import json
import mimetypes
import os
import platform
import re
import shutil
import socket
import subprocess
import sys
import threading
import time
import urllib.parse
import urllib.request
from http import HTTPStatus
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from typing import Any
from urllib.parse import parse_qs, urlparse

import psutil

BASE_DIR = Path(__file__).resolve().parent
STATIC_DIR = BASE_DIR / "static"
CONFIG_FILE = BASE_DIR / "config.json"
LOCATION_FILE = BASE_DIR / "weather_location.json"

SAFE_LOGO_RE = re.compile(r"^[a-z0-9_-]+\.png$")

DEFAULT_CONFIG: dict[str, Any] = {
    "server": {"host": "127.0.0.1", "port": 8765},
    "weather": {"city": ""},
    "ui": {
        "safe_area_left_px": 10,
        "enabled_modes": ["default", "agy", "browser", "ai", "blender", "obs", "game"],
    },
    "agy_lite": {"enabled": True, "url": "", "log_path": ""},
    "blender": {"stats_path": ""},
    "apps": {"extra_games": []},
    "peripherals": {"razer_synapse": True, "jamesdonkey_r2": True},
    "polling": {"gpu_interval_s": 1, "adb_watchdog_s": 3},
}


def _deep_merge(base: dict[str, Any], override: dict[str, Any]) -> dict[str, Any]:
    out = dict(base)
    for k, v in override.items():
        if isinstance(v, dict) and isinstance(out.get(k), dict):
            out[k] = _deep_merge(out[k], v)
        else:
            out[k] = v
    return out


def load_config() -> dict[str, Any]:
    if CONFIG_FILE.is_file():
        try:
            raw = json.loads(CONFIG_FILE.read_text(encoding="utf-8"))
            if isinstance(raw, dict):
                return _deep_merge(DEFAULT_CONFIG, raw)
        except Exception:
            pass
    return _deep_merge(DEFAULT_CONFIG, {})


APP_CONFIG: dict[str, Any] = load_config()

WEEKDAY_ZH = ["星期一", "星期二", "星期三", "星期四", "星期五", "星期六", "星期日"]

WMO_WEATHER_ZH = {
    0: "晴",
    1: "大部晴朗",
    2: "多云",
    3: "阴",
    45: "雾",
    48: "雾凇",
    51: "毛毛雨",
    53: "小雨",
    55: "较强毛毛雨",
    56: "冻毛毛雨",
    57: "较强冻毛毛雨",
    61: "小雨",
    63: "中雨",
    65: "大雨",
    66: "冻雨",
    67: "强冻雨",
    71: "小雪",
    73: "中雪",
    75: "大雪",
    77: "米雪",
    80: "小阵雨",
    81: "阵雨",
    82: "强阵雨",
    85: "小阵雪",
    86: "强阵雪",
    95: "雷暴",
    96: "雷暴伴冰雹",
    99: "强雷暴伴冰雹",
}

WEATHER_DESC_ZH = {
    "sunny": "晴",
    "clear": "晴朗",
    "partly cloudy": "多云",
    "cloudy": "阴",
    "overcast": "阴天",
    "mist": "薄雾",
    "fog": "雾",
    "haze": "霾",
    "patchy rain possible": "局部小雨",
    "patchy rain nearby": "附近有雨",
    "light rain": "小雨",
    "light rain shower": "阵雨",
    "moderate rain": "中雨",
    "heavy rain": "大雨",
    "rain": "雨",
    "drizzle": "毛毛雨",
    "light drizzle": "小毛毛雨",
    "thunderstorm": "雷暴",
    "thundery outbreaks possible": "可能有雷雨",
    "light snow": "小雪",
    "moderate snow": "中雪",
    "heavy snow": "大雪",
    "snow": "雪",
    "sleet": "雨夹雪",
}


def translate_weather(desc: str) -> str:
    if not desc:
        return "未知"
    key = desc.strip().lower()
    if key in WEATHER_DESC_ZH:
        return WEATHER_DESC_ZH[key]
    for k, v in WEATHER_DESC_ZH.items():
        if k in key:
            return v
    return desc


def get_ram_speed_mhz() -> int | None:
    if platform.system() == "Windows":
        try:
            out = subprocess.check_output(
                [
                    "powershell",
                    "-NoProfile",
                    "-Command",
                    "(Get-CimInstance Win32_PhysicalMemory | Select-Object -First 1 -ExpandProperty ConfiguredClockSpeed)",
                ],
                text=True,
                timeout=4,
                creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0),
            ).strip()
            if out:
                return int(float(out))
        except Exception:
            pass
    return None


def get_cpu_brand() -> str:
    if platform.system() == "Windows":
        try:
            out = subprocess.check_output(
                [
                    "powershell",
                    "-NoProfile",
                    "-Command",
                    "(Get-CimInstance Win32_Processor | Select-Object -First 1 -ExpandProperty Name)",
                ],
                text=True,
                timeout=4,
                creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0),
            ).strip()
            if out:
                return out
        except Exception:
            pass
    return platform.processor() or "CPU"


def query_nvidia_gpu() -> dict[str, Any] | None:
    exe = shutil.which("nvidia-smi")
    if not exe:
        return None
    try:
        out = subprocess.check_output(
            [
                exe,
                "--query-gpu=name,utilization.gpu,temperature.gpu,memory.used,memory.total,power.draw,clocks.gr,clocks.mem,fan.speed",
                "--format=csv,noheader,nounits",
            ],
            text=True,
            timeout=2.5,
            creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0),
        ).strip()
        if not out:
            return None
        first_line = out.splitlines()[0]
        parts = [p.strip() for p in first_line.split(",")]
        if len(parts) < 9:
            return None

        def to_float(val: str) -> float | None:
            try:
                return float(val)
            except Exception:
                return None

        clock_mhz = to_float(parts[6])
        vram_used_mb = to_float(parts[3])
        vram_total_mb = to_float(parts[4])
        vram_pct = round(vram_used_mb * 100.0 / vram_total_mb, 1) if (vram_used_mb is not None and vram_total_mb and vram_total_mb > 0) else None
        return {
            "name": parts[0],
            "util": round(to_float(parts[1]) or 0.0, 1),
            "temp": round(to_float(parts[2]) or 0.0, 1) if to_float(parts[2]) is not None else None,
            "power_w": round(to_float(parts[5]) or 0.0, 1) if to_float(parts[5]) is not None else None,
            "clock_mhz": round(clock_mhz, 0) if clock_mhz is not None else None,
            "clock_ghz": round(clock_mhz / 1000.0, 2) if clock_mhz is not None else None,
            "vram_used_gb": round(vram_used_mb / 1024.0, 2) if vram_used_mb is not None else None,
            "vram_total_gb": round(vram_total_mb / 1024.0, 1) if vram_total_mb is not None else None,
            "vram_pct": vram_pct,
        }
    except Exception:
        return None


def _translate_charging(status: str, level: int | None) -> str:
    s = (status or "").strip().lower()
    if s == "off":
        return "已关机"
    if "charging" in s and "not" not in s and "nocharge" not in s:
        return "充电中"
    if "full" in s:
        return "已充满" if (level is not None and level >= 99) else "未充电"
    if s in ("notcharging", "nocharge", "discharge", "discharging"):
        return "使用中"
    return status or "在线"


def query_jamesdonkey_r2_battery() -> dict[str, Any]:
    """Read-only status/battery query for JamesDonkey R2 (prioritize wired PID_4015 over 2.4G PID_4011)."""
    kb = {
        "slot": "keyboard",
        "kind": "键盘",
        "name": "贱驴 R2",
        "level": None,
        "status": "离线",
        "online": False,
        "source": "HID",
    }
    try:
        import hid  # type: ignore

        # Check wired connection (PID_4015) first — display as 100% full when wired
        if hid.enumerate(0x3151, 0x4015):
            kb["level"] = 100
            kb["status"] = "有线连接"
            kb["online"] = True
            kb["source"] = "HID USB"
            return kb

        targets = [
            d for d in hid.enumerate(0x3151, 0x4011)
            if d.get("interface_number") == 2 and d.get("usage_page", 0) >= 0xFF00
        ]
        if not targets:
            return kb

        kb["source"] = "HID 2.4G"
        h = hid.device()
        try:
            h.open_path(targets[0]["path"])
            pkt = [0x00] * 65
            pkt[1] = 0xF7
            h.send_feature_report(pkt)
            time.sleep(0.06)
            resp = h.get_feature_report(0x00, 65)
            if resp and len(resp) >= 6:
                level = int(resp[2])
                if resp[5] == 1 and 1 <= level <= 100:
                    kb["level"] = level
                    kb["online"] = True
                    kb["status"] = "2.4G 在线"
                else:
                    kb["status"] = "休眠/离线"
                    kb["online"] = False
            else:
                kb["status"] = "2.4G 在线"
                kb["online"] = True
        finally:
            h.close()
    except Exception:
        kb["status"] = "未回应"
    return kb


KNOWN_RAZER_DEVICES: dict[int, tuple[str, str]] = {
    1365: ("耳机", "旋风黑鲨 V2 专业版"),
    170: ("鼠标", "巴塞利斯蛇 V3 专业版"),
    171: ("鼠标", "巴塞利斯蛇 V3 专业版"),
}


def _guess_razer_kind(name: str, category: str = "") -> str:
    txt = f"{name} {category}".lower()
    if any(k in txt for k in ("headset", "headphone", "audio", "kraken", "blackshark", "barracuda", "耳机")):
        return "耳机"
    if any(k in txt for k in ("mouse", "basilisk", "viper", "deathadder", "naga", "orochi", "鼠标")):
        return "鼠标"
    if any(k in txt for k in ("keyboard", "huntsman", "blackwidow", "deathstalker", "键盘")):
        return "键盘"
    return "外设"


def query_peripherals_battery(cfg: dict[str, Any] | None = None) -> list[dict[str, Any]]:
    """Auto-discover Razer Synapse 4 devices with powerStatus, plus optional JamesDonkey R2 HID."""
    p_cfg = (cfg or APP_CONFIG).get("peripherals") or {}
    items: list[dict[str, Any]] = []
    razer_devices: dict[int, dict[str, Any]] = {}

    if p_cfg.get("razer_synapse", True):
        log_dir = Path(os.environ.get("LOCALAPPDATA", "")) / "Razer" / "RazerAppEngine" / "User Data" / "Logs"
        if log_dir.is_dir():
            # 1. Auto-discover ALL devices with powerStatus in latest systray logs
            systray_logs = sorted(log_dir.glob("systray_systrayv2*.log"), key=lambda p: p.stat().st_mtime, reverse=True)
            for log_file in systray_logs[:2]:
                try:
                    text = log_file.read_text(encoding="utf-8", errors="ignore")
                    found = False
                    for line in reversed(text.splitlines()):
                        if "powerStatus" not in line or "productId" not in line:
                            continue
                        bracket = line.find("]", 0)
                        start = line.find("[{", bracket if bracket >= 0 else 0)
                        if start < 0:
                            continue
                        try:
                            arr = json.loads(line[start:])
                        except Exception:
                            continue
                        if not isinstance(arr, list):
                            continue
                        for d in arr:
                            if not isinstance(d, dict) or "productId" not in d or not isinstance(d.get("powerStatus"), dict):
                                continue
                            pid = int(d["productId"])
                            # Deduplicate paired dongle/device PID pair (170 & 171)
                            canon_pid = 170 if pid in (170, 171) else pid
                            if canon_pid in razer_devices and razer_devices[canon_pid]["online"]:
                                continue
                            ps = d.get("powerStatus") or {}
                            lvl = ps.get("level")
                            chg = str(ps.get("chargingStatus") or "")
                            raw_name = str(d.get("name") or d.get("productName") or "").strip()
                            raw_cat = str(d.get("category") or d.get("type") or "").strip()
                            if canon_pid in KNOWN_RAZER_DEVICES:
                                kind, disp_name = KNOWN_RAZER_DEVICES[canon_pid]
                            else:
                                disp_name = raw_name or f"Razer #{canon_pid}"
                                kind = _guess_razer_kind(disp_name, raw_cat)
                            is_off = chg.lower() == "off"
                            razer_devices[canon_pid] = {
                                "slot": f"razer_{canon_pid}",
                                "kind": kind,
                                "name": disp_name,
                                "level": None if is_off or lvl is None else int(lvl),
                                "status": "已关机" if is_off else _translate_charging(chg, int(lvl) if lvl is not None else None),
                                "online": (not is_off) and (lvl is not None),
                                "source": "Razer Synapse",
                            }
                        found = True
                        break
                    if found:
                        break
                except Exception:
                    continue

            # 2. Check latest products_<pid>*.log for fresher live BATTERY_CHANGE_EVENT
            for pid, dev in list(razer_devices.items()):
                p_logs = sorted(log_dir.glob(f"products_{pid}*.log"), key=lambda p: p.stat().st_mtime, reverse=True)
                if not p_logs:
                    continue
                try:
                    tail = p_logs[0].read_text(encoding="utf-8", errors="ignore")[-160000:]
                    matches = list(re.finditer(r'"chargingStatus":"([^"]+)","level":(\d+)', tail))
                    if matches:
                        m = matches[-1]
                        chg = m.group(1)
                        lvl = int(m.group(2))
                        if chg.lower() == "off":
                            dev["level"] = None
                            dev["status"] = "已关机"
                            dev["online"] = False
                        else:
                            dev["level"] = lvl
                            dev["status"] = _translate_charging(chg, lvl)
                            dev["online"] = True
                except Exception:
                    continue

        # Sort headset -> mouse -> keyboard -> other
        order_map = {"耳机": 0, "鼠标": 1, "键盘": 2, "外设": 3}
        items.extend(sorted(razer_devices.values(), key=lambda x: (order_map.get(x["kind"], 9), x["name"])))

    if p_cfg.get("jamesdonkey_r2", True):
        kb = query_jamesdonkey_r2_battery()
        # Show keyboard only when detected (wired or 2.4G receiver present)
        if kb.get("online") or kb.get("source") == "HID 2.4G":
            items.append(kb)

    return items


def _translate_agy_status(status: str) -> str:
    s = (status or "").upper()
    if "RUNNING" in s:
        return "运行中"
    if "IDLE" in s:
        return "空闲"
    if "WAITING" in s:
        return "等待中"
    if "ERROR" in s or "FAIL" in s:
        return "异常"
    return "在线"


GAME_PROC_NAMES = {
    "rdr2.exe",
    "monsterhunterworld.exe",
    "project8.exe",       # Deadlock
    "deadcells.exe",
    "tt2.exe",
    "this war of mine.exe",
    "beholder.exe",
    "cyberpunk2077.exe",
    "eldenring.exe",
    "cs2.exe",
    "valorant-win64-shipping.exe",
}
BROWSER_PROC_NAMES = {
    "chrome.exe": "Chrome",
    "msedge.exe": "Edge",
    "firefox.exe": "Firefox",
    "brave.exe": "Brave",
}
CREATIVE_PROC_NAMES = {
    "illustrator.exe": "Illustrator",
    "blender.exe": "Blender",
    "inkscape.exe": "Inkscape",
    "photoshop.exe": "Photoshop",
}
PRESENTMON_EXE = Path(r"C:\Program Files\NVIDIA Corporation\FrameViewSDK\bin\PresentMon_x64.exe")


def get_foreground_app() -> dict[str, Any]:
    """Detect active foreground window process, title, mode & resource usage using Win32 API."""
    if platform.system() != "Windows":
        return {"proc": "", "title": "", "mode": "default", "pid": 0, "app_label": "WIN"}
    try:
        user32 = ctypes.windll.user32
        hwnd = user32.GetForegroundWindow()
        if not hwnd:
            return {"proc": "", "title": "", "mode": "default", "pid": 0, "app_label": "WIN"}
        pid = ctypes.c_ulong(0)
        user32.GetWindowThreadProcessId(hwnd, ctypes.byref(pid))
        buf = ctypes.create_unicode_buffer(256)
        user32.GetWindowTextW(hwnd, buf, 256)
        title = buf.value.strip()[:100]
        proc_name = ""
        exe_path = ""
        proc_mem_mb = 0.0
        if pid.value:
            try:
                p = psutil.Process(pid.value)
                proc_name = p.name()
                try:
                    exe_path = p.exe().lower()
                except Exception:
                    exe_path = ""
                try:
                    proc_mem_mb = round(p.memory_info().rss / (1024 * 1024), 1)
                except Exception:
                    proc_mem_mb = 0.0
            except Exception:
                proc_name = ""
        low = proc_name.lower()
        app_label = proc_name
        extra_games = {str(x).strip().lower() for x in ((APP_CONFIG.get("apps") or {}).get("extra_games") or []) if str(x).strip()}
        if low in ("antigravity.exe", "agy.exe"):
            mode = "agy"
            app_label = "AGY"
        elif low == "illustrator.exe":
            mode = "ai"
            app_label = "Illustrator"
        elif low == "blender.exe":
            mode = "blender"
            app_label = "Blender"
        elif low in ("obs64.exe", "obs32.exe"):
            mode = "obs"
            app_label = "OBS"
        elif low in BROWSER_PROC_NAMES:
            mode = "browser"
            app_label = BROWSER_PROC_NAMES[low]
        elif low in GAME_PROC_NAMES or low in extra_games or ("\\steamapps\\common\\" in exe_path and low not in ("steamwebhelper.exe", "steam.exe")):
            mode = "game"
            app_label = Path(proc_name).stem
        else:
            mode = "default"
            app_label = "WIN"
        enabled_modes = (APP_CONFIG.get("ui") or {}).get("enabled_modes")
        if isinstance(enabled_modes, list) and enabled_modes and mode != "default" and mode not in enabled_modes:
            mode = "default"
            app_label = "WIN"
        return {
            "proc": proc_name,
            "title": title,
            "mode": mode,
            "pid": int(pid.value or 0),
            "app_label": app_label,
            "mem_mb": proc_mem_mb,
        }
    except Exception:
        return {"proc": "", "title": "", "mode": "default", "pid": 0, "app_label": "WIN", "mem_mb": 0.0}


_BROWSER_TAB_CACHE: dict[str, Any] = {"ts": 0.0, "proc": "", "count": None}
_AI_SIZE_CACHE: dict[str, tuple[float, int | None, str | None]] = {}


def get_browser_tabs_count(proc_name: str = "chrome.exe") -> int | None:
    """Count real open tabs in Chrome/Edge via native Windows UIAutomation (cached 3s)."""
    now = time.monotonic()
    target_stem = Path(proc_name or "chrome.exe").stem.lower()
    if target_stem == _BROWSER_TAB_CACHE["proc"] and now - _BROWSER_TAB_CACHE["ts"] < 3.0:
        return _BROWSER_TAB_CACHE["count"]
    ps = (
        "Add-Type -AssemblyName UIAutomationClient,UIAutomationTypes;"
        f"$procs = Get-Process -Name '{target_stem}' -ErrorAction SilentlyContinue | Where-Object {{ $_.MainWindowHandle -ne 0 }};"
        "$total = 0; $found = $false;"
        "foreach ($p in $procs) {"
        "  try {"
        "    $el = [System.Windows.Automation.AutomationElement]::FromHandle($p.MainWindowHandle);"
        "    $cond = New-Object System.Windows.Automation.PropertyCondition([System.Windows.Automation.AutomationElement]::ControlTypeProperty, [System.Windows.Automation.ControlType]::TabItem);"
        "    $tabs = $el.FindAll([System.Windows.Automation.TreeScope]::Descendants, $cond);"
        "    $total += $tabs.Count; $found = $true;"
        "  } catch {}"
        "}"
        "if ($found) { Write-Output $total }"
    )
    cnt: int | None = None
    try:
        out = subprocess.check_output(
            ["powershell", "-NoProfile", "-Command", ps],
            text=True,
            timeout=3.5,
            stderr=subprocess.DEVNULL,
            creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0),
        ).strip()
        if out.isdigit():
            cnt = int(out)
    except Exception:
        cnt = _BROWSER_TAB_CACHE["count"] if target_stem == _BROWSER_TAB_CACHE["proc"] else None
    _BROWSER_TAB_CACHE.update({"ts": now, "proc": target_stem, "count": cnt})
    return cnt


def _lookup_ai_file_size(filename: str) -> tuple[int | None, str | None]:
    """Lookup Illustrator file path/size via Adobe RecentDataCache.log (cached 15s)."""
    if not filename:
        return None, None
    now = time.monotonic()
    cached = _AI_SIZE_CACHE.get(filename)
    if cached and now - cached[0] < 15.0:
        return cached[1], cached[2]
    size_b: int | None = None
    full_path: str | None = None
    try:
        adobe_root = Path.home() / "AppData" / "Roaming" / "Adobe"
        logs = sorted(adobe_root.glob("Adobe Illustrator*/*/x64/RecentDataCache.log"), reverse=True)
        escaped = re.escape(filename)
        pat = re.compile(rf"[A-Za-z]:\\[^\x00-\x1f\"'<>|?*]+?{escaped}", re.IGNORECASE)
        for lg in logs[:2]:
            raw = lg.read_bytes().decode("utf-8", errors="ignore")
            for m in pat.finditer(raw):
                fp = Path(m.group(0))
                if fp.is_file():
                    size_b = int(fp.stat().st_size)
                    full_path = str(fp)
                    break
            if size_b is not None:
                break
    except Exception:
        pass
    _AI_SIZE_CACHE[filename] = (now, size_b, full_path)
    return size_b, full_path


def get_illustrator_doc_info(title: str) -> dict[str, Any]:
    """Parse active Adobe Illustrator document name, format, unsaved state, color/zoom & real file size."""
    t = (title or "").strip()
    if not t:
        return {"filename": "未检测到文档", "format": "--", "size_label": "--", "unsaved": False, "meta": "--", "path": None}
    m = re.match(r"^(.+?)(\*?)\s*@\s*(.+)$", t)
    if m:
        fname = m.group(1).strip()
        unsaved = bool(m.group(2))
        meta = m.group(3).strip()
    else:
        fname = t.rstrip("*").strip()
        unsaved = t.endswith("*")
        meta = ""
    ext = Path(fname).suffix.lstrip(".").upper() or "未保存"
    size_b, fp = _lookup_ai_file_size(fname)
    if size_b is None:
        size_label = "未落盘" if ext == "未保存" else "--"
    elif size_b >= 1024 * 1024:
        size_label = f"{size_b / (1024 * 1024):.2f} MB"
    elif size_b >= 1024:
        size_label = f"{size_b / 1024:.1f} KB"
    else:
        size_label = f"{size_b} B"
    return {
        "filename": fname,
        "format": ext,
        "size_bytes": size_b,
        "size_label": size_label,
        "unsaved": unsaved,
        "meta": meta or "--",
        "path": fp,
    }


def read_blender_stats() -> dict[str, Any]:
    """Read live faces/verts/tris/objects exported by pc_monitor_stats.py inside Blender."""
    cfg_path = str((APP_CONFIG.get("blender") or {}).get("stats_path") or "").strip()
    candidates = [
        Path(cfg_path).expanduser() if cfg_path else None,
        Path.home() / ".pc-monitor" / "blender_stats.json",
        BASE_DIR / "blender_stats.json",
    ]
    bf = next((p for p in candidates if p is not None and p.is_file()), None)
    if bf is None:
        return {"available": False, "file": "未连接", "faces": None, "verts": None, "tris": None, "objects": None, "updated": None}
    try:
        d = json.loads(bf.read_text(encoding="utf-8", errors="ignore"))
        return {
            "available": True,
            "file": str(d.get("file") or "未保存工程"),
            "faces": d.get("faces"),
            "verts": d.get("verts"),
            "tris": d.get("tris"),
            "objects": d.get("objects"),
            "updated": d.get("updated"),
        }
    except Exception:
        return {"available": False, "file": "读取失败", "faces": None, "verts": None, "tris": None, "objects": None, "updated": None}


def get_browser_stats(proc_name: str = "chrome.exe") -> dict[str, Any]:
    """Sum total RAM, process count & open tab count for the active browser (zero history snooping)."""
    target = (proc_name or "chrome.exe").lower()
    if target not in BROWSER_PROC_NAMES:
        target = "chrome.exe"
    total_mb = 0.0
    count = 0
    for p in psutil.process_iter(["name", "memory_info"]):
        try:
            if (p.info.get("name") or "").lower() == target:
                count += 1
                mi = p.info.get("memory_info")
                if mi:
                    total_mb += mi.rss / (1024 * 1024)
        except Exception:
            continue
    return {
        "name": BROWSER_PROC_NAMES.get(target, "Chrome"),
        "proc": target,
        "mem_gb": round(total_mb / 1024.0, 2),
        "mem_mb": round(total_mb, 0),
        "proc_count": count,
        "tabs": get_browser_tabs_count(target),
    }


class FpsTracker:
    """Zero-injection ETW FPS tracker via NVIDIA FrameViewSDK PresentMon_x64.exe (only runs in Game Mode)."""

    def __init__(self) -> None:
        self._lock = threading.Lock()
        self._stop = threading.Event()
        self._target_pid = 0
        self._proc: subprocess.Popen[str] | None = None
        self._reader_thread: threading.Thread | None = None
        self._samples: list[float] = []  # msBetweenPresents
        self._state: dict[str, Any] = {
            "available": PRESENTMON_EXE.is_file(),
            "fps": None,
            "low_1": None,
            "frametime_ms": None,
            "status": "待进入游戏",
        }

    def set_target(self, pid: int, active: bool) -> None:
        if not PRESENTMON_EXE.is_file():
            return
        if not active or pid <= 0:
            if self._target_pid != 0:
                self._stop_proc()
            return
        if pid == self._target_pid and self._proc is not None and self._proc.poll() is None:
            return
        self._stop_proc()
        self._target_pid = pid
        self._stop.clear()
        with self._lock:
            self._samples.clear()
            self._state = {
                "available": True,
                "fps": None,
                "low_1": None,
                "frametime_ms": None,
                "status": "采集中...",
            }
        try:
            self._proc = subprocess.Popen(
                [
                    str(PRESENTMON_EXE),
                    "--process_id",
                    str(pid),
                    "--output_stdout",
                    "--no_console_stats",
                    "--stop_existing_session",
                ],
                stdout=subprocess.PIPE,
                stderr=subprocess.DEVNULL,
                text=True,
                bufsize=1,
                creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0),
            )
            self._reader_thread = threading.Thread(
                target=self._read_loop, args=(self._proc,), name="fps-reader", daemon=True
            )
            self._reader_thread.start()
        except Exception:
            with self._lock:
                self._state["status"] = "需管理员权限"
            self._target_pid = 0

    def _read_loop(self, proc: subprocess.Popen[str]) -> None:
        if not proc.stdout:
            return
        col_idx = -1
        last_calc = time.monotonic()
        try:
            for line in proc.stdout:
                if self._stop.is_set():
                    break
                line = line.strip()
                if not line:
                    continue
                parts = line.split(",")
                if col_idx < 0:
                    for i, name in enumerate(parts):
                        if name.strip().lower() in ("msbetweenpresents", "frametime"):
                            col_idx = i
                            break
                    continue
                if col_idx >= len(parts):
                    continue
                try:
                    ms = float(parts[col_idx])
                    if 0.5 <= ms <= 500.0:
                        with self._lock:
                            self._samples.append(ms)
                            if len(self._samples) > 120:
                                self._samples = self._samples[-120:]
                except Exception:
                    continue
                now = time.monotonic()
                if now - last_calc >= 0.5:
                    last_calc = now
                    with self._lock:
                        arr = list(self._samples)
                    if len(arr) >= 5:
                        avg_ms = sum(arr) / len(arr)
                        fps = 1000.0 / avg_ms if avg_ms > 0 else 0.0
                        s_arr = sorted(arr, reverse=True)
                        p99_ms = s_arr[min(len(s_arr) - 1, max(0, int(len(s_arr) * 0.01)))]
                        low_1 = 1000.0 / p99_ms if p99_ms > 0 else 0.0
                        with self._lock:
                            self._state = {
                                "available": True,
                                "fps": round(fps, 0),
                                "low_1": round(low_1, 0),
                                "frametime_ms": round(avg_ms, 1),
                                "status": "ETW 实时",
                            }
        except Exception:
            pass
        finally:
            with self._lock:
                if self._state.get("fps") is None:
                    self._state["status"] = "无帧数据(可能需管理员)"

    def _stop_proc(self) -> None:
        self._stop.set()
        self._target_pid = 0
        p = self._proc
        self._proc = None
        if p is not None:
            try:
                p.terminate()
                p.wait(timeout=1.0)
            except Exception:
                try:
                    p.kill()
                except Exception:
                    pass
        with self._lock:
            self._samples.clear()
            self._state = {
                "available": PRESENTMON_EXE.is_file(),
                "fps": None,
                "low_1": None,
                "frametime_ms": None,
                "status": "待进入游戏",
            }

    def get(self) -> dict[str, Any]:
        with self._lock:
            return dict(self._state)

    def stop(self) -> None:
        self._stop_proc()


class AgyStatsReader:
    """Read-only loopback reader for agy-lite (https://github.com/XXXAbit7/agy-lite) /api/snapshot."""

    _LISTEN_RE = re.compile(r"listening on (127\.0\.0\.1:\d+)")

    def __init__(self, cfg: dict[str, Any] | None = None) -> None:
        al = (cfg or APP_CONFIG).get("agy_lite") or {}
        self._enabled = bool(al.get("enabled", True))
        self._override_url = str(al.get("url") or "").strip().rstrip("/")
        raw_log = str(al.get("log_path") or "").strip()
        self._log_path = (
            Path(raw_log).expanduser()
            if raw_log
            else Path.home() / ".gemini" / "antigravity" / "sidecar_data" / "agy-lite" / "panel" / "logs" / "sidecar.log"
        )
        self._last_fetch = 0.0
        self._session: dict[str, Any] = {}
        self._usage: dict[str, Any] = {}
        self._quota: dict[str, Any] = {"available": False, "five_hour": None, "weekly": None, "updated_at": None}
        self._source_ok = False
        self._version: str | None = None

    def _discover_base_url(self) -> str | None:
        if self._override_url:
            return self._override_url
        if not self._log_path.is_file():
            return None
        try:
            tail = self._log_path.read_text(encoding="utf-8", errors="ignore")[-8192:]
            matches = self._LISTEN_RE.findall(tail)
            if matches:
                return f"http://{matches[-1]}"
        except Exception:
            pass
        return None

    def _fmt_reset_ms(self, reset_ms: Any, pct: float | None = None) -> str | None:
        if reset_ms is None:
            return "已满额" if (pct is not None and pct >= 99.5) else None
        try:
            target_s = float(reset_ms) / 1000.0
            diff_s = int(target_s - time.time())
            if diff_s <= 0:
                return "即将重置"
            days = diff_s // 86400
            hours = (diff_s % 86400) // 3600
            mins = (diff_s % 3600) // 60
            if days > 0:
                return f"{days}天{hours}时后"
            if hours > 0:
                return f"{hours}时{mins}分后"
            return f"{max(1, mins)}分后"
        except Exception:
            return None

    def _parse_quota(self, q_raw: dict[str, Any], cur_model: str) -> dict[str, Any]:
        groups = q_raw.get("groups") or []
        if not isinstance(groups, list) or not groups:
            return {"available": False, "five_hour": None, "weekly": None, "updated_at": None, "source": "agy-lite"}

        m_low = (cur_model or "").lower()
        chosen = None
        for g in groups:
            gname = str(g.get("name") or "").lower()
            models = [str(x).lower() for x in (g.get("models") or [])]
            if m_low and (
                any(k in m_low for k in ("claude", "gpt", "opus", "sonnet", "haiku")) and ("claude" in gname or "gpt" in gname)
            ):
                chosen = g
                break
            if m_low and "gemini" in m_low and "gemini" in gname:
                chosen = g
                break
            if m_low and any(m_low.split("-")[0] in x for x in models):
                chosen = g
                break
        if chosen is None:
            chosen = groups[0]

        def parse_win(w: Any) -> dict[str, Any] | None:
            if not isinstance(w, dict):
                return None
            pct = w.get("pct")
            frac = w.get("remainingFraction")
            if pct is None and frac is not None:
                try:
                    pct = round(max(0.0, min(1.0, float(frac))) * 100.0, 1)
                except Exception:
                    pct = None
            if pct is None:
                return None
            pct_f = round(max(0.0, min(100.0, float(pct))), 1)
            return {
                "remaining_pct": pct_f,
                "reset_at": self._fmt_reset_ms(w.get("resetMs"), pct_f),
                "group": str(chosen.get("name") or ""),
            }

        fh = parse_win(chosen.get("fiveHour"))
        wk = parse_win(chosen.get("weekly"))
        upd = None
        upd_ms = q_raw.get("updatedAtMs")
        if upd_ms:
            try:
                upd = dt.datetime.fromtimestamp(float(upd_ms) / 1000.0).strftime("%H:%M")
            except Exception:
                upd = None
        return {
            "available": (fh is not None or wk is not None),
            "five_hour": fh,
            "weekly": wk,
            "updated_at": upd,
            "group": str(chosen.get("name") or ""),
            "source": "agy-lite",
        }

    def _fetch_agy_lite(self, now: float) -> None:
        if now - self._last_fetch < 2.5:
            return
        self._last_fetch = now
        if not self._enabled:
            self._source_ok = False
            return
        base = self._discover_base_url()
        if not base:
            self._source_ok = False
            return
        url = f"{base}/api/snapshot"
        try:
            req = urllib.request.Request(url, headers={"User-Agent": "PCContextMonitor/2.0"})
            with urllib.request.urlopen(req, timeout=1.5) as resp:
                d = json.loads(resp.read().decode("utf-8", errors="ignore"))
        except Exception:
            self._source_ok = False
            return

        if not isinstance(d, dict):
            self._source_ok = False
            return
        self._source_ok = True
        self._version = str(d.get("version") or "").strip() or None

        tel = d.get("telemetry") or {}
        prog = d.get("progress") or {}
        totals = d.get("totals") or {}
        settings = d.get("settings") or {}
        phase = prog.get("phase") or {}

        is_running = bool(prog.get("isRunning"))
        is_stuck = bool(prog.get("isStuck"))
        status_label = "停滞" if is_stuck else ("运行中" if is_running else "空闲")

        model = str(tel.get("model") or "未知模型")
        ctx_used = int(tel.get("contextTokens") or 0)
        ctx_max = int(tel.get("contextLimit") or 0)
        ctx_pct = tel.get("contextPct")
        cache_tok = int(tel.get("totalCacheRead") or 0)
        in_tok = int(tel.get("totalUncachedInput") or 0)
        out_tok = int(tel.get("totalOutput") or 0)
        currency = str(settings.get("currency") or "CNY").upper()
        cny_rate = float(settings.get("cnyRate") or 7.25)
        sym = "¥" if currency == "CNY" else "$"
        mult = cny_rate if currency == "CNY" else 1.0

        sess_cost = tel.get("sessionCostUsd")
        today_cost = totals.get("todayCostUsd")
        week_cost = totals.get("weekCostUsd")

        self._session = {
            "model": model,
            "status": status_label,
            "phase": str(phase.get("label") or ""),
            "focus": str(prog.get("focus") or ""),
            "rounds": int(tel.get("userTurnCount") or 0),
            "requests": int(tel.get("plannerStepCount") or 0),
            "tps": round(float(tel.get("lastStepTokPerSec") or tel.get("avgTokPerSec") or 0.0), 1),
            "avg_tps": round(float(tel.get("avgTokPerSec") or 0.0), 1),
            "peak_tps": None,
            "ttft_s": round(float(tel.get("lastLatencySec") or 0.0), 2),
            "cache_hit_pct": round(float(tel.get("lastStepHitRatePct") if tel.get("lastStepHitRatePct") is not None else (tel.get("sessionHitRatePct") or 0.0)), 1),
            "session_cache_hit_pct": round(float(tel.get("sessionHitRatePct") or 0.0), 1),
            "cache_remaining_s": tel.get("cacheRemainingSec"),
            "cache_tokens": cache_tok,
            "input_tokens": in_tok,
            "output_tokens": out_tok,
            "total_tokens": cache_tok + in_tok + out_tok,
            "ctx_used": ctx_used,
            "ctx_max": ctx_max,
            "ctx_remaining": max(0, ctx_max - ctx_used) if ctx_max > 0 else 0,
            "ctx_pct": round(float(ctx_pct), 1) if ctx_pct is not None else None,
            "cost_symbol": sym,
            "session_cost": round(float(sess_cost) * mult, 2) if sess_cost is not None else None,
            "today_cost": round(float(today_cost) * mult, 2) if today_cost is not None else None,
            "week_cost": round(float(week_cost) * mult, 2) if week_cost is not None else None,
            "updated_at": dt.datetime.now().strftime("%H:%M:%S"),
        }

        self._usage = {
            "today_requests": int(totals.get("todaySteps") or 0),
            "week_requests": int(totals.get("weekSteps") or 0),
            "today_cost": round(float(today_cost) * mult, 2) if today_cost is not None else None,
            "week_cost": round(float(week_cost) * mult, 2) if week_cost is not None else None,
            "cost_symbol": sym,
        }

        self._quota = self._parse_quota(d.get("quota") or {}, model)

    def _read_quota_fallback(self) -> dict[str, Any]:
        qf = BASE_DIR / "agy_quota.json"
        if not qf.is_file():
            return {"available": False, "five_hour": None, "weekly": None, "updated_at": None, "source": "agy-lite"}
        try:
            d = json.loads(qf.read_text(encoding="utf-8", errors="ignore"))
            fh = d.get("five_hour")
            wk = d.get("weekly")
            avail = isinstance(fh, dict) or isinstance(wk, dict)
            return {
                "available": avail,
                "five_hour": fh if isinstance(fh, dict) else None,
                "weekly": wk if isinstance(wk, dict) else None,
                "updated_at": str(d.get("updated_at") or "").strip() or None,
                "source": "agy_quota.json",
            }
        except Exception:
            return {"available": False, "five_hour": None, "weekly": None, "updated_at": None, "source": "agy-lite"}

    def get(self) -> dict[str, Any]:
        now = time.monotonic()
        self._fetch_agy_lite(now)
        q = self._quota if self._quota.get("available") else self._read_quota_fallback()
        return {
            "available": bool(self._source_ok or q.get("available")),
            "source": "agy-lite" if self._source_ok else q.get("source", "agy-lite"),
            "plugin_version": self._version,
            "quota_available": bool(q.get("available")),
            "quota": q,
            "session": dict(self._session),
            "usage": dict(self._usage),
        }


class WeatherCollector:
    """Fetches real-time weather by exact phone GPS coordinates via Open-Meteo (no proxy IP guessing)."""

    def __init__(self, city: str = "") -> None:
        self.city = city.strip()
        self._lock = threading.Lock()
        self._wake = threading.Event()
        self._stop = threading.Event()
        self._lat: float | None = None
        self._lon: float | None = None
        self._label: str = ""
        self._load_saved_location()
        self._data: dict[str, Any] = {
            "ok": False,
            "need_location": self._lat is None or self._lon is None,
            "city": self._label or (self.city if self.city else "待手机定位"),
            "lat": self._lat,
            "lon": self._lon,
            "temp_c": None,
            "feels_c": None,
            "humidity": None,
            "wind_kmh": None,
            "desc": "点此开启手机定位" if (self._lat is None or self._lon is None) else "获取中...",
            "high_c": None,
            "low_c": None,
            "updated": None,
            "source": "Open-Meteo",
        }
        self._thread = threading.Thread(target=self._loop, name="weather-collector", daemon=True)

    def _load_saved_location(self) -> None:
        if LOCATION_FILE.is_file():
            try:
                saved = json.loads(LOCATION_FILE.read_text(encoding="utf-8"))
                lat = float(saved["lat"])
                lon = float(saved["lon"])
                if -90 <= lat <= 90 and -180 <= lon <= 180:
                    self._lat = lat
                    self._lon = lon
                    self._label = str(saved.get("label") or "").strip()
            except Exception:
                pass

    def _save_location(self, lat: float, lon: float, label: str) -> None:
        try:
            LOCATION_FILE.write_text(
                json.dumps(
                    {
                        "lat": round(lat, 5),
                        "lon": round(lon, 5),
                        "label": label,
                        "updated": dt.datetime.now().isoformat(timespec="seconds"),
                    },
                    ensure_ascii=False,
                    indent=2,
                ),
                encoding="utf-8",
            )
        except Exception:
            pass

    def set_location(self, lat: float, lon: float, label: str = "") -> dict[str, Any]:
        if not (-90 <= lat <= 90 and -180 <= lon <= 180):
            raise ValueError("经纬度超出有效范围")
        with self._lock:
            self._lat = lat
            self._lon = lon
            self._label = label.strip()
            self._data["need_location"] = False
            self._data["lat"] = round(lat, 5)
            self._data["lon"] = round(lon, 5)
            self._data["city"] = self._label or f"{lat:.2f}, {lon:.2f}"
            self._data["desc"] = "更新中..."
        self._save_location(lat, lon, self._label)
        # Fetch immediately so the caller gets fresh weather right away
        try:
            self._fetch_once()
        except Exception:
            self._wake.set()
        return self.get()

    def set_city(self, city_name: str) -> dict[str, Any]:
        q = city_name.strip()
        if not q:
            raise ValueError("城市名不能为空")
        url = (
            "https://geocoding-api.open-meteo.com/v1/search"
            f"?name={urllib.parse.quote(q)}&count=1&language=zh&format=json"
        )
        req = urllib.request.Request(url, headers={"User-Agent": "PCMonitor/1.0"})
        with urllib.request.urlopen(req, timeout=8) as resp:
            j = json.loads(resp.read().decode("utf-8", errors="replace"))
        results = j.get("results") or []
        if not results:
            raise ValueError(f"未找到城市: {q}")
        r = results[0]
        lat = float(r["latitude"])
        lon = float(r["longitude"])
        name = str(r.get("name") or q).strip()
        admin1 = str(r.get("admin1") or "").strip()
        label = f"{admin1}·{name}" if admin1 and admin1 != name else name
        return self.set_location(lat, lon, label)

    def start(self) -> None:
        self._thread.start()

    def stop(self) -> None:
        self._stop.set()
        self._wake.set()

    def get(self) -> dict[str, Any]:
        with self._lock:
            return dict(self._data)

    def _reverse_geocode(self, lat: float, lon: float) -> str:
        url = (
            f"https://api.bigdatacloud.net/data/reverse-geocode-client"
            f"?latitude={lat:.5f}&longitude={lon:.5f}&localityLanguage=zh"
        )
        req = urllib.request.Request(url, headers={"User-Agent": "PCMonitor/1.0"})
        with urllib.request.urlopen(req, timeout=6) as resp:
            g = json.loads(resp.read().decode("utf-8", errors="replace"))
        city = str(g.get("city") or "").strip()
        locality = str(g.get("locality") or "").strip()
        if city and locality and locality != city:
            return f"{city}·{locality}"
        return city or locality or str(g.get("principalSubdivision") or "").strip() or f"{lat:.2f}, {lon:.2f}"

    def _fetch_once(self) -> None:
        with self._lock:
            lat = self._lat
            lon = self._lon
            label = self._label

        if lat is None or lon is None:
            return

        if not label:
            try:
                label = self._reverse_geocode(lat, lon)
                with self._lock:
                    self._label = label
                self._save_location(lat, lon, label)
            except Exception:
                label = f"{lat:.2f}, {lon:.2f}"

        url = (
            "https://api.open-meteo.com/v1/forecast"
            f"?latitude={lat:.5f}&longitude={lon:.5f}"
            "&current=temperature_2m,relative_humidity_2m,apparent_temperature,weather_code,wind_speed_10m"
            "&daily=temperature_2m_max,temperature_2m_min"
            "&timezone=auto"
        )
        req = urllib.request.Request(url, headers={"User-Agent": "PCMonitor/1.0"})
        with urllib.request.urlopen(req, timeout=8) as resp:
            j = json.loads(resp.read().decode("utf-8", errors="replace"))

        cur = j.get("current") or {}
        daily = j.get("daily") or {}

        def safe_int(v: Any) -> int | None:
            try:
                return int(round(float(v)))
            except Exception:
                return None

        code = safe_int(cur.get("weather_code"))
        highs = daily.get("temperature_2m_max") or []
        lows = daily.get("temperature_2m_min") or []

        payload = {
            "ok": True,
            "need_location": False,
            "city": label,
            "lat": round(lat, 5),
            "lon": round(lon, 5),
            "temp_c": safe_int(cur.get("temperature_2m")),
            "feels_c": safe_int(cur.get("apparent_temperature")),
            "humidity": safe_int(cur.get("relative_humidity_2m")),
            "wind_kmh": safe_int(cur.get("wind_speed_10m")),
            "desc": WMO_WEATHER_ZH.get(code if code is not None else -1, "未知"),
            "high_c": safe_int(highs[0]) if highs else None,
            "low_c": safe_int(lows[0]) if lows else None,
            "updated": dt.datetime.now().strftime("%H:%M"),
            "source": "Open-Meteo (手机定位)",
        }
        with self._lock:
            self._data = payload

    def _loop(self) -> None:
        while not self._stop.is_set():
            self._wake.clear()
            with self._lock:
                has_loc = self._lat is not None and self._lon is not None
            if not has_loc:
                self._wake.wait(30.0)
                continue
            try:
                self._fetch_once()
                wait_s = 600.0  # 10 minutes
            except Exception:
                wait_s = 60.0
            self._wake.wait(wait_s)


class StatsCollector:
    def __init__(self, weather: WeatherCollector, cfg: dict[str, Any] | None = None) -> None:
        self.cfg = cfg or APP_CONFIG
        self.weather = weather
        self.agy = AgyStatsReader(self.cfg)
        self.fps = FpsTracker()
        self.cpu_brand = get_cpu_brand()
        self.ram_speed_mhz = get_ram_speed_mhz()
        self.hostname = socket.gethostname()
        poll_cfg = self.cfg.get("polling") or {}
        self._gpu_interval = max(1, int(poll_cfg.get("gpu_interval_s") or 1))
        self._lock = threading.Lock()
        self._latest: dict[str, Any] = {}
        self._stop = threading.Event()
        self._thread = threading.Thread(target=self._loop, name="stats-collector", daemon=True)

        psutil.cpu_percent(interval=None, percpu=True)
        self._last_net = psutil.net_io_counters()
        self._last_disk = psutil.disk_io_counters()
        self._last_time = time.monotonic()
        self._tick_count = 0
        self._cached_procs: list[dict[str, Any]] = []
        self._cached_disks: list[dict[str, Any]] = []
        self._cached_gpu: dict[str, Any] | None = query_nvidia_gpu()
        self._cached_peripherals: list[dict[str, Any]] = query_peripherals_battery(self.cfg)

    def start(self) -> None:
        self._collect_once()
        self._thread.start()

    def stop(self) -> None:
        self._stop.set()
        self.fps.stop()

    def get(self) -> dict[str, Any]:
        with self._lock:
            snap = dict(self._latest)
        snap["weather"] = self.weather.get()
        return snap

    def _collect_once(self) -> None:
        now = time.monotonic()
        elapsed = max(now - self._last_time, 0.25)

        per_core = psutil.cpu_percent(interval=None, percpu=True)
        cpu_total = round(sum(per_core) / len(per_core), 1) if per_core else 0.0
        cpu_freq = psutil.cpu_freq()
        vm = psutil.virtual_memory()

        net_now = psutil.net_io_counters()
        net_down_bps = max(0.0, (net_now.bytes_recv - self._last_net.bytes_recv) / elapsed)
        net_up_bps = max(0.0, (net_now.bytes_sent - self._last_net.bytes_sent) / elapsed)
        self._last_net = net_now

        disk_now = psutil.disk_io_counters()
        disk_read_bps = 0.0
        disk_write_bps = 0.0
        if disk_now and self._last_disk:
            disk_read_bps = max(0.0, (disk_now.read_bytes - self._last_disk.read_bytes) / elapsed)
            disk_write_bps = max(0.0, (disk_now.write_bytes - self._last_disk.write_bytes) / elapsed)
        self._last_disk = disk_now
        self._last_time = now

        # Query GPU at configured interval
        if self._tick_count % self._gpu_interval == 0:
            gpu = query_nvidia_gpu()
            if gpu is not None or self._tick_count % 5 == 0:
                self._cached_gpu = gpu

        # Query peripheral batteries every 5 seconds (lightweight local log read)
        if self._tick_count % 5 == 0:
            self._cached_peripherals = query_peripherals_battery(self.cfg)

        # Refresh disks every 10s
        if self._tick_count % 10 == 0:
            disks: list[dict[str, Any]] = []
            seen: set[str] = set()
            for part in psutil.disk_partitions(all=False):
                if part.mountpoint in seen:
                    continue
                if "cdrom" in part.opts or part.fstype == "":
                    continue
                try:
                    usage = psutil.disk_usage(part.mountpoint)
                    seen.add(part.mountpoint)
                    disks.append(
                        {
                            "mount": part.mountpoint.rstrip("\\"),
                            "used_gb": round(usage.used / (1024**3), 1),
                            "free_gb": round(usage.free / (1024**3), 1),
                            "total_gb": round(usage.total / (1024**3), 1),
                            "percent": round(usage.percent, 1),
                        }
                    )
                except Exception:
                    continue
            self._cached_disks = disks[:6]

        # Refresh top processes every 4s
        if self._tick_count % 4 == 0:
            procs: list[dict[str, Any]] = []
            for p in psutil.process_iter(["name", "memory_percent", "cpu_percent"]):
                try:
                    info = p.info
                    mem_p = info.get("memory_percent") or 0.0
                    name = info.get("name") or ""
                    if not name or name.lower() in ("system idle process", "system"):
                        continue
                    procs.append(
                        {
                            "name": name,
                            "mem_pct": round(mem_p, 1),
                            "cpu_pct": round(info.get("cpu_percent") or 0.0, 1),
                        }
                    )
                except Exception:
                    continue
            procs.sort(key=lambda x: (x["mem_pct"], x["cpu_pct"]), reverse=True)
            self._cached_procs = procs[:4]

        dt_now = dt.datetime.now()
        boot_time = psutil.boot_time()
        uptime_s = int(max(0, time.time() - boot_time))

        active_app = get_foreground_app()
        # Only launch lightweight ETW PresentMon when a game is actually in the foreground
        self.fps.set_target(int(active_app.get("pid") or 0), active_app.get("mode") == "game")
        browser_info = get_browser_stats(active_app.get("proc", "chrome.exe")) if active_app.get("mode") == "browser" else None
        ai_info = get_illustrator_doc_info(active_app.get("title", "")) if active_app.get("mode") == "ai" else None
        blender_info = read_blender_stats()
        payload = {
            "ts": dt_now.isoformat(timespec="seconds"),
            "clock": dt_now.strftime("%H:%M:%S"),
            "date": dt_now.strftime("%Y年%m月%d日"),
            "date_short": dt_now.strftime("%m-%d"),
            "weekday": WEEKDAY_ZH[dt_now.weekday()],
            "hostname": self.hostname,
            "uptime_s": uptime_s,
            "cpu": {
                "name": self.cpu_brand,
                "percent": cpu_total,
                "freq_mhz": round(cpu_freq.current, 0) if cpu_freq and cpu_freq.current else None,
                "freq_ghz": round((cpu_freq.current / 1000.0), 2) if cpu_freq and cpu_freq.current else None,
                "temp": None,
                "power_w": None,
                "cores_physical": psutil.cpu_count(logical=False) or 0,
                "cores_logical": psutil.cpu_count(logical=True) or 0,
                "per_core": [round(x, 0) for x in per_core],
            },
            "gpu": self._cached_gpu,
            "ram": {
                "percent": round(vm.percent, 1),
                "used_gb": round((vm.total - vm.available) / (1024**3), 1),
                "total_gb": round(vm.total / (1024**3), 1),
                "available_gb": round(vm.available / (1024**3), 1),
                "speed_mhz": self.ram_speed_mhz,
            },
            "net": {
                "down_bps": round(net_down_bps, 0),
                "up_bps": round(net_up_bps, 0),
            },
            "disk": {
                "read_bps": round(disk_read_bps, 0),
                "write_bps": round(disk_write_bps, 0),
                "volumes": self._cached_disks,
            },
            "top_procs": self._cached_procs,
            "peripherals": self._cached_peripherals,
            "active_app": active_app,
            "fps": self.fps.get(),
            "browser": browser_info,
            "ai": ai_info,
            "blender": blender_info,
            "agy": self.agy.get(),
            "weather": self.weather.get(),
            "ui": {
                "safe_area_left_px": int((self.cfg.get("ui") or {}).get("safe_area_left_px", 10)),
                "enabled_modes": (self.cfg.get("ui") or {}).get("enabled_modes", ["default", "agy", "browser", "ai", "blender", "obs", "game"]),
            },
        }
        with self._lock:
            self._latest = payload
        self._tick_count += 1

    def _loop(self) -> None:
        while not self._stop.is_set():
            start = time.monotonic()
            try:
                self._collect_once()
            except Exception:
                pass
            sleep_for = max(0.2, 1.0 - (time.monotonic() - start))
            self._stop.wait(sleep_for)


def make_handler(collector: StatsCollector):
    class MonitorHandler(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"

        def log_message(self, fmt: str, *args: Any) -> None:
            return

        def _send_bytes(
            self,
            body: bytes,
            content_type: str,
            status: int = 200,
            no_cache: bool = True,
        ) -> None:
            self.send_response(status)
            self.send_header("Content-Type", content_type)
            self.send_header("Content-Length", str(len(body)))
            if no_cache:
                self.send_header("Cache-Control", "no-store, no-cache, must-revalidate")
            self.end_headers()
            self.wfile.write(body)

        def _send_json(self, obj: Any, status: int = 200) -> None:
            raw = json.dumps(obj, ensure_ascii=False).encode("utf-8")
            self._send_bytes(raw, "application/json; charset=utf-8", status=status)

        def _serve_file(self, path: Path, content_type: str | None = None, no_cache: bool = True) -> None:
            if not path.is_file():
                self._send_json({"error": "Not found"}, status=404)
                return
            ctype = content_type or mimetypes.guess_type(str(path))[0] or "application/octet-stream"
            self._send_bytes(path.read_bytes(), ctype, status=200, no_cache=no_cache)

        def do_GET(self) -> None:  # noqa: N802
            parsed = urlparse(self.path)
            path = parsed.path

            if path in ("/", "/phone", "/index.html"):
                return self._serve_file(STATIC_DIR / "phone.html", "text/html; charset=utf-8")
            if path == "/favicon.ico":
                self.send_response(HTTPStatus.NO_CONTENT)
                self.end_headers()
                return

            if path == "/api/stats":
                return self._send_json(collector.get())

            if path == "/api/config":
                return self._send_json(collector.cfg)

            if path == "/api/stream":
                self.send_response(HTTPStatus.OK)
                self.send_header("Content-Type", "text/event-stream; charset=utf-8")
                self.send_header("Cache-Control", "no-cache")
                self.send_header("Connection", "keep-alive")
                self.send_header("X-Accel-Buffering", "no")
                self.end_headers()
                try:
                    while True:
                        data = json.dumps(collector.get(), ensure_ascii=False)
                        msg = f"data: {data}\n\n".encode("utf-8")
                        self.wfile.write(msg)
                        self.wfile.flush()
                        time.sleep(1.0)
                except (BrokenPipeError, ConnectionResetError, OSError):
                    return

            if path.startswith("/logos/"):
                name = path[len("/logos/") :]
                if not SAFE_LOGO_RE.match(name):
                    return self._send_json({"error": "Invalid logo"}, status=400)
                return self._serve_file(STATIC_DIR / "logos" / name, "image/png", no_cache=False)

            return self._send_json({"error": "Not found", "path": path}, status=404)

        def do_POST(self) -> None:  # noqa: N802
            parsed = urlparse(self.path)
            path = parsed.path

            if path == "/api/weather/location":
                try:
                    length = int(self.headers.get("Content-Length", "0"))
                    if length <= 0 or length > 8192:
                        return self._send_json({"ok": False, "error": "Invalid body size"}, status=400)
                    body = json.loads(self.rfile.read(length).decode("utf-8"))
                    lat = float(body["lat"])
                    lon = float(body["lon"])
                    label = str(body.get("label") or "")
                    weather_data = collector.weather.set_location(lat, lon, label)
                    return self._send_json({"ok": True, "weather": weather_data})
                except Exception as exc:
                    return self._send_json({"ok": False, "error": str(exc)}, status=400)

            if path == "/api/weather/city":
                try:
                    length = int(self.headers.get("Content-Length", "0"))
                    if length <= 0 or length > 4096:
                        return self._send_json({"ok": False, "error": "Invalid body size"}, status=400)
                    body = json.loads(self.rfile.read(length).decode("utf-8"))
                    city = str(body.get("city") or "")
                    weather_data = collector.weather.set_city(city)
                    return self._send_json({"ok": True, "weather": weather_data})
                except Exception as exc:
                    return self._send_json({"ok": False, "error": str(exc)}, status=400)

            return self._send_json({"error": "Not found"}, status=404)

    return MonitorHandler


class AdbReconnectWatchdog:
    """Automatically restores `adb reverse` and reopens the dashboard after USB unplug/replug."""

    def __init__(self, port: int = 8765, interval_s: float = 3.0) -> None:
        self.port = port
        self.interval_s = max(1.0, float(interval_s))
        local_adb = BASE_DIR / "tools" / "platform-tools" / "adb.exe"
        sys_adb = shutil.which("adb")
        self.adb: Path | None = local_adb if local_adb.is_file() else (Path(sys_adb) if sys_adb else None)
        self._stop = threading.Event()
        self._was_connected = False
        self._thread = threading.Thread(target=self._loop, name="adb-watchdog", daemon=True)

    def start(self) -> None:
        if self.adb is not None and self.adb.is_file():
            self._thread.start()

    def stop(self) -> None:
        self._stop.set()

    def _run(self, *args: str, timeout: float = 5.0) -> str:
        return subprocess.check_output(
            [str(self.adb), *args],
            text=True,
            timeout=timeout,
            stderr=subprocess.DEVNULL,
            creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0),
        )

    def _loop(self) -> None:
        rule = f"tcp:{self.port}"
        while not self._stop.is_set():
            try:
                devs = self._run("devices")
                has_device = any(
                    len(line.split()) >= 2 and line.split()[1] == "device"
                    for line in devs.splitlines()[1:]
                )
                if has_device:
                    rev = self._run("reverse", "--list")
                    has_rev = f"{rule} {rule}" in rev
                    if not has_rev:
                        self._run("reverse", rule, rule)
                        if not self._was_connected:
                            try:
                                self._run("shell", "input", "keyevent", "KEYCODE_WAKEUP")
                                self._run(
                                    "shell",
                                    "am",
                                    "start",
                                    "-a",
                                    "android.intent.action.VIEW",
                                    "-d",
                                    f"http://127.0.0.1:{self.port}/",
                                )
                            except Exception:
                                pass
                    self._was_connected = True
                else:
                    self._was_connected = False
            except Exception:
                pass
            self._stop.wait(self.interval_s)


def main() -> None:
    cfg = load_config()
    srv_cfg = cfg.get("server") or {}
    w_cfg = cfg.get("weather") or {}
    p_cfg = cfg.get("polling") or {}

    parser = argparse.ArgumentParser(description="PC Context Monitor Server (Android USB Secondary Display)")
    parser.add_argument("--host", default=str(srv_cfg.get("host") or "127.0.0.1"), help="Bind host (default: 127.0.0.1 for adb reverse)")
    parser.add_argument("--port", type=int, default=int(srv_cfg.get("port") or 8765), help="Bind port (default: 8765)")
    parser.add_argument("--city", default=os.environ.get("MONITOR_CITY", str(w_cfg.get("city") or "")), help="Optional weather city name")
    args = parser.parse_args()

    weather = WeatherCollector(city=args.city)
    weather.start()
    if args.city and weather.get().get("need_location"):
        try:
            weather.set_city(args.city)
        except Exception:
            pass
    collector = StatsCollector(weather, cfg)
    collector.start()
    adb_watchdog = AdbReconnectWatchdog(port=args.port, interval_s=float(p_cfg.get("adb_watchdog_s") or 3.0))
    adb_watchdog.start()

    server = ThreadingHTTPServer((args.host, args.port), make_handler(collector))
    server.daemon_threads = True

    if sys.stdout is None:
        try:
            sys.stdout = open(BASE_DIR / "server.log", "a", encoding="utf-8", buffering=1)
        except Exception:
            sys.stdout = open(os.devnull, "w", encoding="utf-8")
    if sys.stderr is None:
        try:
            sys.stderr = open(BASE_DIR / "server.err.log", "a", encoding="utf-8", buffering=1)
        except Exception:
            sys.stderr = open(os.devnull, "w", encoding="utf-8")

    print(
        f"PC Context Monitor ready: http://{args.host}:{args.port}/ (agy-lite auto-detect enabled)",
        flush=True,
    )
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        adb_watchdog.stop()
        collector.stop()
        weather.stop()
        server.server_close()


if __name__ == "__main__":
    main()
