package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	k32      = syscall.NewLazyDLL("kernel32.dll")
	u32      = syscall.NewLazyDLL("user32.dll")
	psapi    = syscall.NewLazyDLL("psapi.dll")
	iphlpapi = syscall.NewLazyDLL("iphlpapi.dll")
	hidDLL   = syscall.NewLazyDLL("hid.dll")
	setupAPI = syscall.NewLazyDLL("setupapi.dll")

	pGlobalMemoryStatusEx      = k32.NewProc("GlobalMemoryStatusEx")
	pGetSystemTimes            = k32.NewProc("GetSystemTimes")
	pGetTickCount64            = k32.NewProc("GetTickCount64")
	pGetLogicalDrives          = k32.NewProc("GetLogicalDrives")
	pGetDiskFreeSpaceExW       = k32.NewProc("GetDiskFreeSpaceExW")
	pGetDriveTypeW             = k32.NewProc("GetDriveTypeW")
	pCreateToolhelp32Snapshot  = k32.NewProc("CreateToolhelp32Snapshot")
	pProcess32FirstW           = k32.NewProc("Process32FirstW")
	pProcess32NextW            = k32.NewProc("Process32NextW")
	pOpenProcess               = k32.NewProc("OpenProcess")
	pCloseHandle               = k32.NewProc("CloseHandle")
	pQueryFullProcessImageName = k32.NewProc("QueryFullProcessImageNameW")
	pGetForegroundWindow       = u32.NewProc("GetForegroundWindow")
	pGetWindowThreadProcessId  = u32.NewProc("GetWindowThreadProcessId")
	pGetWindowTextW            = u32.NewProc("GetWindowTextW")
	pGetProcessMemoryInfo      = psapi.NewProc("GetProcessMemoryInfo")
	pGetIfTable                = iphlpapi.NewProc("GetIfTable")
	pHidDGetHidGuid            = hidDLL.NewProc("HidD_GetHidGuid")
	pHidDGetAttributes         = hidDLL.NewProc("HidD_GetAttributes")
	pSetupDiGetClassDevsW      = setupAPI.NewProc("SetupDiGetClassDevsW")
	pSetupDiEnumDeviceIfaces   = setupAPI.NewProc("SetupDiEnumDeviceInterfaces")
	pSetupDiGetDeviceIfaceDetW = setupAPI.NewProc("SetupDiGetDeviceInterfaceDetailW")
	pSetupDiDestroyDevInfoList = setupAPI.NewProc("SetupDiDestroyDeviceInfoList")
)

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

type fileTime struct {
	Low  uint32
	High uint32
}

func (f fileTime) u64() uint64 { return uint64(f.High)<<32 | uint64(f.Low) }

type procMemoryCounters struct {
	CB                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

type processEntry32W struct {
	Size            uint32
	Usage           uint32
	ProcessID       uint32
	DefaultHeapID   uintptr
	ModuleID        uint32
	Threads         uint32
	ParentProcessID uint32
	PriClassBase    int32
	Flags           uint32
	ExeFile         [260]uint16
}

type DiskVolume struct {
	Mount   string  `json:"mount"`
	UsedGB  float64 `json:"used_gb"`
	FreeGB  float64 `json:"free_gb"`
	TotalGB float64 `json:"total_gb"`
	Percent float64 `json:"percent"`
}

type ProcStat struct {
	Name   string  `json:"name"`
	MemPct float64 `json:"mem_pct"`
	CPUPct float64 `json:"cpu_pct"`
}

type ActiveApp struct {
	Proc     string  `json:"proc"`
	Title    string  `json:"title"`
	Mode     string  `json:"mode"`
	PID      int     `json:"pid"`
	AppLabel string  `json:"app_label"`
	MemMB    float64 `json:"mem_mb"`
}

type GPUInfo struct {
	Name        string   `json:"name"`
	Util        float64  `json:"util"`
	Temp        *float64 `json:"temp"`
	PowerW      *float64 `json:"power_w"`
	ClockMHz    *float64 `json:"clock_mhz"`
	ClockGHz    *float64 `json:"clock_ghz"`
	VRAMUsedGB  *float64 `json:"vram_used_gb"`
	VRAMTotalGB *float64 `json:"vram_total_gb"`
	VRAMPct     *float64 `json:"vram_pct"`
}

type RAMInfo struct {
	Percent     float64 `json:"percent"`
	UsedGB      float64 `json:"used_gb"`
	TotalGB     float64 `json:"total_gb"`
	AvailableGB float64 `json:"available_gb"`
	SpeedMHz    *int    `json:"speed_mhz"`
}

type CPUInfo struct {
	Name          string   `json:"name"`
	Percent       float64  `json:"percent"`
	FreqMHz       *float64 `json:"freq_mhz"`
	FreqGHz       *float64 `json:"freq_ghz"`
	Temp          *float64 `json:"temp"`
	PowerW        *float64 `json:"power_w"`
	CoresPhysical int      `json:"cores_physical"`
	CoresLogical  int      `json:"cores_logical"`
}

var (
	lastIdle   uint64
	lastKernel uint64
	lastUser   uint64
	lastNetIn  uint64
	lastNetOut uint64
	lastNetTs  time.Time
)

func getCPUPercent() float64 {
	var idle, kernel, user fileTime
	r, _, _ := pGetSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	if r == 0 {
		return 0
	}
	i, k, u := idle.u64(), kernel.u64(), user.u64()
	if lastKernel == 0 && lastUser == 0 {
		lastIdle, lastKernel, lastUser = i, k, u
		return 0
	}
	di, dk, du := i-lastIdle, k-lastKernel, u-lastUser
	lastIdle, lastKernel, lastUser = i, k, u
	total := dk + du
	if total == 0 {
		return 0
	}
	busy := float64(total-di) * 100.0 / float64(total)
	if busy < 0 {
		busy = 0
	}
	if busy > 100 {
		busy = 100
	}
	return math.Round(busy*10) / 10
}

func getRAM(speedMHz *int) RAMInfo {
	var m memoryStatusEx
	m.Length = uint32(unsafe.Sizeof(m))
	_, _, _ = pGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m)))
	tot := float64(m.TotalPhys) / (1024 * 1024 * 1024)
	avail := float64(m.AvailPhys) / (1024 * 1024 * 1024)
	used := tot - avail
	return RAMInfo{
		Percent:     float64(m.MemoryLoad),
		UsedGB:      math.Round(used*10) / 10,
		TotalGB:     math.Round(tot*10) / 10,
		AvailableGB: math.Round(avail*10) / 10,
		SpeedMHz:    speedMHz,
	}
}

func getUptimeS() uint64 {
	ms, _, _ := pGetTickCount64.Call()
	return uint64(ms) / 1000
}

func getDiskVolumes() []DiskVolume {
	mask, _, _ := pGetLogicalDrives.Call()
	vols := make([]DiskVolume, 0, 4)
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		drive := fmt.Sprintf("%c:\\", 'A'+i)
		p, _ := syscall.UTF16PtrFromString(drive)
		dt, _, _ := pGetDriveTypeW.Call(uintptr(unsafe.Pointer(p)))
		if dt != 3 { // DRIVE_FIXED
			continue
		}
		var freeBytes, totalBytes, totalFree uint64
		r, _, _ := pGetDiskFreeSpaceExW.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&freeBytes)), uintptr(unsafe.Pointer(&totalBytes)), uintptr(unsafe.Pointer(&totalFree)))
		if r == 0 || totalBytes == 0 {
			continue
		}
		used := float64(totalBytes-totalFree) / (1024 * 1024 * 1024)
		free := float64(totalFree) / (1024 * 1024 * 1024)
		tot := float64(totalBytes) / (1024 * 1024 * 1024)
		pct := float64(totalBytes-totalFree) * 100.0 / float64(totalBytes)
		vols = append(vols, DiskVolume{
			Mount:   fmt.Sprintf("%c:", 'A'+i),
			UsedGB:  math.Round(used*10) / 10,
			FreeGB:  math.Round(free*10) / 10,
			TotalGB: math.Round(tot*10) / 10,
			Percent: math.Round(pct*10) / 10,
		})
		if len(vols) >= 6 {
			break
		}
	}
	return vols
}

func getNetRates() (float64, float64) {
	var size uint32
	_, _, _ = pGetIfTable.Call(0, uintptr(unsafe.Pointer(&size)), 0)
	if size < 4 {
		return 0, 0
	}
	buf := make([]byte, size)
	r, _, _ := pGetIfTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0)
	if r != 0 {
		return 0, 0
	}
	num := binary.LittleEndian.Uint32(buf[0:4])
	// MIB_IFROW size on Windows = 860 bytes (dwType at 516, dwInOctets at 552, dwOutOctets at 576)
	const rowSize = 860
	var inSum, outSum uint64
	for i := uint32(0); i < num; i++ {
		off := 4 + int(i)*rowSize
		if off+rowSize > len(buf) {
			break
		}
		ifType := binary.LittleEndian.Uint32(buf[off+516 : off+520])
		if ifType == 24 { // MIB_IF_TYPE_LOOPBACK
			continue
		}
		inSum += uint64(binary.LittleEndian.Uint32(buf[off+552 : off+556]))
		outSum += uint64(binary.LittleEndian.Uint32(buf[off+576 : off+580]))
	}
	now := time.Now()
	if lastNetTs.IsZero() {
		lastNetIn, lastNetOut, lastNetTs = inSum, outSum, now
		return 0, 0
	}
	dt := now.Sub(lastNetTs).Seconds()
	if dt < 0.2 {
		dt = 0.2
	}
	var down, up float64
	if inSum >= lastNetIn {
		down = float64(inSum-lastNetIn) / dt
	}
	if outSum >= lastNetOut {
		up = float64(outSum-lastNetOut) / dt
	}
	lastNetIn, lastNetOut, lastNetTs = inSum, outSum, now
	return math.Round(down), math.Round(up)
}

func getProcMemMB(pid uint32) float64 {
	const PROCESS_QUERY_LIMITED_INFORMATION = 0x1000
	const PROCESS_VM_READ = 0x0010
	h, _, _ := pOpenProcess.Call(PROCESS_QUERY_LIMITED_INFORMATION|PROCESS_VM_READ, 0, uintptr(pid))
	if h == 0 {
		h, _, _ = pOpenProcess.Call(PROCESS_QUERY_LIMITED_INFORMATION, 0, uintptr(pid))
		if h == 0 {
			return 0
		}
	}
	defer pCloseHandle.Call(h)
	var pmc procMemoryCounters
	pmc.CB = uint32(unsafe.Sizeof(pmc))
	r, _, _ := pGetProcessMemoryInfo.Call(h, uintptr(unsafe.Pointer(&pmc)), uintptr(pmc.CB))
	if r == 0 {
		return 0
	}
	return float64(pmc.WorkingSetSize) / (1024 * 1024)
}

func getProcExePath(pid uint32) string {
	h, _, _ := pOpenProcess.Call(0x1000, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer pCloseHandle.Call(h)
	var buf [520]uint16
	sz := uint32(len(buf))
	r, _, _ := pQueryFullProcessImageName.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&sz)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:sz])
}

func snapshotProcs(totalRAMGB float64) ([]ProcStat, map[string]struct {
	MB    float64
	Count int
}) {
	snap, _, _ := pCreateToolhelp32Snapshot.Call(0x2, 0)
	if snap == uintptr(syscall.InvalidHandle) || snap == 0 {
		return nil, nil
	}
	defer pCloseHandle.Call(snap)
	var pe processEntry32W
	pe.Size = uint32(unsafe.Sizeof(pe))
	r, _, _ := pProcess32FirstW.Call(snap, uintptr(unsafe.Pointer(&pe)))
	if r == 0 {
		return nil, nil
	}
	totals := map[string]float64{}
	brMap := map[string]struct {
		MB    float64
		Count int
	}{}
	for r != 0 {
		name := syscall.UTF16ToString(pe.ExeFile[:])
		low := strings.ToLower(name)
		if low != "" && low != "system idle process" && low != "system" {
			mb := getProcMemMB(pe.ProcessID)
			totals[name] += mb
			if _, ok := browserProcs[low]; ok {
				e := brMap[low]
				e.MB += mb
				e.Count++
				brMap[low] = e
			}
		}
		r, _, _ = pProcess32NextW.Call(snap, uintptr(unsafe.Pointer(&pe)))
	}
	list := make([]ProcStat, 0, len(totals))
	denom := totalRAMGB * 1024
	if denom <= 0 {
		denom = 1
	}
	for n, mb := range totals {
		list = append(list, ProcStat{Name: n, MemPct: math.Round(mb*1000/denom) / 10})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].MemPct > list[j].MemPct })
	if len(list) > 4 {
		list = list[:4]
	}
	return list, brMap
}

var (
	browserProcs = map[string]string{
		"chrome.exe":  "Chrome",
		"msedge.exe":  "Edge",
		"firefox.exe": "Firefox",
		"brave.exe":   "Brave",
	}
	gameProcs = map[string]bool{
		"rdr2.exe": true, "monsterhunterworld.exe": true, "project8.exe": true,
		"deadcells.exe": true, "tt2.exe": true, "this war of mine.exe": true,
		"beholder.exe": true, "cyberpunk2077.exe": true, "eldenring.exe": true,
		"cs2.exe": true, "valorant-win64-shipping.exe": true,
	}
)

func getForegroundApp(cfg AppConfig) ActiveApp {
	hwnd, _, _ := pGetForegroundWindow.Call()
	if hwnd == 0 {
		return ActiveApp{Mode: "default", AppLabel: "WIN"}
	}
	var pid uint32
	_, _, _ = pGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	var tbuf [256]uint16
	_, _, _ = pGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&tbuf[0])), 256)
	title := strings.TrimSpace(syscall.UTF16ToString(tbuf[:]))
	if len([]rune(title)) > 100 {
		title = string([]rune(title)[:100])
	}
	exePath := getProcExePath(pid)
	proc := filepath.Base(exePath)
	low := strings.ToLower(proc)
	lowPath := strings.ToLower(exePath)
	memMB := math.Round(getProcMemMB(pid)*10) / 10

	extra := map[string]bool{}
	for _, g := range cfg.Apps.ExtraGames {
		extra[strings.ToLower(strings.TrimSpace(g))] = true
	}
	mode, label := "default", "WIN"
	switch {
	case low == "antigravity.exe" || low == "agy.exe":
		mode, label = "agy", "AGY"
	case low == "illustrator.exe":
		mode, label = "ai", "Illustrator"
	case low == "blender.exe":
		mode, label = "blender", "Blender"
	case low == "obs64.exe" || low == "obs32.exe":
		mode, label = "obs", "OBS"
	case browserProcs[low] != "":
		mode, label = "browser", browserProcs[low]
	case gameProcs[low] || extra[low] || (strings.Contains(lowPath, `\steamapps\common\`) && low != "steamwebhelper.exe" && low != "steam.exe"):
		mode, label = "game", strings.TrimSuffix(proc, filepath.Ext(proc))
	}
	enabled := false
	for _, m := range cfg.UI.EnabledModes {
		if m == mode {
			enabled = true
			break
		}
	}
	if mode != "default" && !enabled {
		mode, label = "default", "WIN"
	}
	return ActiveApp{Proc: proc, Title: title, Mode: mode, PID: int(pid), AppLabel: label, MemMB: memMB}
}

func getCPUBrand() string {
	cmd := exec.Command("powershell", "-NoProfile", "-Command", "(Get-CimInstance Win32_Processor | Select-Object -First 1 -ExpandProperty Name)")
	hideWindow(cmd)
	b, err := cmd.Output()
	if err == nil {
		if s := strings.TrimSpace(string(b)); s != "" {
			return s
		}
	}
	return "CPU"
}

func getRAMSpeed() *int {
	cmd := exec.Command("powershell", "-NoProfile", "-Command", "(Get-CimInstance Win32_PhysicalMemory | Select-Object -First 1 -ExpandProperty ConfiguredClockSpeed)")
	hideWindow(cmd)
	b, err := cmd.Output()
	if err == nil {
		if n, err2 := strconv.Atoi(strings.TrimSpace(string(b))); err2 == nil && n > 0 {
			return &n
		}
	}
	return nil
}

// ---------------- Direct NVML GPU (zero subprocess, ~0% CPU!) ----------------

type nvmlUtil struct {
	GPU uint32
	Mem uint32
}

type nvmlMem struct {
	Total uint64
	Free  uint64
	Used  uint64
}

type NVMLReader struct {
	ok         bool
	dev        uintptr
	name       string
	pUtil      *syscall.LazyProc
	pTemp      *syscall.LazyProc
	pPower     *syscall.LazyProc
	pClock     *syscall.LazyProc
	pMem       *syscall.LazyProc
	nvidiaSmi  string
}

func newNVMLReader() *NVMLReader {
	nr := &NVMLReader{}
	if p, err := exec.LookPath("nvidia-smi"); err == nil {
		nr.nvidiaSmi = p
	}
	nvml := syscall.NewLazyDLL("nvml.dll")
	if err := nvml.Load(); err != nil {
		return nr
	}
	pInit := nvml.NewProc("nvmlInit_v2")
	pGet := nvml.NewProc("nvmlDeviceGetHandleByIndex_v2")
	pName := nvml.NewProc("nvmlDeviceGetName")
	r, _, _ := pInit.Call()
	if r != 0 {
		return nr
	}
	var dev uintptr
	r, _, _ = pGet.Call(0, uintptr(unsafe.Pointer(&dev)))
	if r != 0 || dev == 0 {
		return nr
	}
	var nbuf [96]byte
	_, _, _ = pName.Call(dev, uintptr(unsafe.Pointer(&nbuf[0])), uintptr(len(nbuf)))
	name := strings.TrimRight(string(nbuf[:]), "\x00")
	nr.ok = true
	nr.dev = dev
	nr.name = name
	nr.pUtil = nvml.NewProc("nvmlDeviceGetUtilizationRates")
	nr.pTemp = nvml.NewProc("nvmlDeviceGetTemperature")
	nr.pPower = nvml.NewProc("nvmlDeviceGetPowerUsage")
	nr.pClock = nvml.NewProc("nvmlDeviceGetClockInfo")
	nr.pMem = nvml.NewProc("nvmlDeviceGetMemoryInfo")
	return nr
}

func (n *NVMLReader) query() *GPUInfo {
	if n.ok {
		var u nvmlUtil
		var temp, pwr, clk uint32
		var mem nvmlMem
		_, _, _ = n.pUtil.Call(n.dev, uintptr(unsafe.Pointer(&u)))
		rT, _, _ := n.pTemp.Call(n.dev, 0, uintptr(unsafe.Pointer(&temp)))
		rP, _, _ := n.pPower.Call(n.dev, uintptr(unsafe.Pointer(&pwr)))
		rC, _, _ := n.pClock.Call(n.dev, 0, uintptr(unsafe.Pointer(&clk)))
		rM, _, _ := n.pMem.Call(n.dev, uintptr(unsafe.Pointer(&mem)))
		info := &GPUInfo{Name: n.name, Util: float64(u.GPU)}
		if rT == 0 {
			tf := float64(temp)
			info.Temp = &tf
		}
		if rP == 0 {
			pw := math.Round(float64(pwr)/100.0) / 10
			info.PowerW = &pw
		}
		if rC == 0 {
			cm := float64(clk)
			cg := math.Round(cm/10.0) / 100
			info.ClockMHz, info.ClockGHz = &cm, &cg
		}
		if rM == 0 && mem.Total > 0 {
			vu := math.Round(float64(mem.Used)/(1024*1024*1024)*100) / 100
			vt := math.Round(float64(mem.Total)/(1024*1024*1024)*10) / 10
			vp := math.Round(float64(mem.Used)*1000/float64(mem.Total)) / 10
			info.VRAMUsedGB, info.VRAMTotalGB, info.VRAMPct = &vu, &vt, &vp
		}
		return info
	}
	if n.nvidiaSmi == "" {
		return nil
	}
	cmd := exec.Command(n.nvidiaSmi, "--query-gpu=name,utilization.gpu,temperature.gpu,memory.used,memory.total,power.draw,clocks.gr", "--format=csv,noheader,nounits")
	hideWindow(cmd)
	b, err := cmd.Output()
	if err != nil {
		return nil
	}
	parts := strings.Split(strings.TrimSpace(strings.Split(string(b), "\n")[0]), ",")
	if len(parts) < 7 {
		return nil
	}
	pf := func(i int) *float64 {
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[i]), 64)
		if err != nil {
			return nil
		}
		return &v
	}
	info := &GPUInfo{Name: strings.TrimSpace(parts[0])}
	if u := pf(1); u != nil {
		info.Util = *u
	}
	info.Temp = pf(2)
	vu, vt := pf(3), pf(4)
	if vu != nil && vt != nil && *vt > 0 {
		ug := math.Round(*vu/1024*100) / 100
		tg := math.Round(*vt/1024*10) / 10
		vp := math.Round(*vu*1000/(*vt)) / 10
		info.VRAMUsedGB, info.VRAMTotalGB, info.VRAMPct = &ug, &tg, &vp
	}
	info.PowerW = pf(5)
	if cm := pf(6); cm != nil {
		cg := math.Round(*cm/10) / 100
		info.ClockMHz, info.ClockGHz = cm, &cg
	}
	return info
}

// ---------------- JamesDonkey R2 HID Presence Check ----------------

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type spDeviceInterfaceData struct {
	CBSize   uint32
	IfGUID   guid
	Flags    uint32
	Reserved uintptr
}

type hiddAttributes struct {
	Size      uint32
	VendorID  uint16
	ProductID uint16
	Version   uint16
}

func queryJamesDonkeyR2() *PeripheralItem {
	var hidGUID guid
	_, _, _ = pHidDGetHidGuid.Call(uintptr(unsafe.Pointer(&hidGUID)))
	// DIGCF_PRESENT | DIGCF_DEVICEINTERFACE = 0x12
	devInfo, _, _ := pSetupDiGetClassDevsW.Call(uintptr(unsafe.Pointer(&hidGUID)), 0, 0, 0x12)
	if devInfo == uintptr(syscall.InvalidHandle) || devInfo == 0 {
		return nil
	}
	defer pSetupDiDestroyDevInfoList.Call(devInfo)
	var wired, wireless bool
	var data spDeviceInterfaceData
	data.CBSize = uint32(unsafe.Sizeof(data))
	for idx := uint32(0); ; idx++ {
		r, _, _ := pSetupDiEnumDeviceIfaces.Call(devInfo, 0, uintptr(unsafe.Pointer(&hidGUID)), uintptr(idx), uintptr(unsafe.Pointer(&data)))
		if r == 0 {
			break
		}
		var req uint32
		_, _, _ = pSetupDiGetDeviceIfaceDetW.Call(devInfo, uintptr(unsafe.Pointer(&data)), 0, 0, uintptr(unsafe.Pointer(&req)), 0)
		if req < 8 || req > 4096 {
			continue
		}
		buf := make([]byte, req)
		// SP_DEVICE_INTERFACE_DETAIL_DATA_W.cbSize on amd64 = 8
		binary.LittleEndian.PutUint32(buf[0:4], 8)
		r2, _, _ := pSetupDiGetDeviceIfaceDetW.Call(devInfo, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&buf[0])), uintptr(req), 0, 0)
		if r2 == 0 {
			continue
		}
		pathPtr := (*uint16)(unsafe.Pointer(&buf[4]))
		h, err := syscall.CreateFile(pathPtr, 0, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
		if err != nil || h == syscall.InvalidHandle {
			continue
		}
		var attr hiddAttributes
		attr.Size = uint32(unsafe.Sizeof(attr))
		r3, _, _ := pHidDGetAttributes.Call(uintptr(h), uintptr(unsafe.Pointer(&attr)))
		_ = syscall.CloseHandle(h)
		if r3 != 0 && attr.VendorID == 0x3151 {
			if attr.ProductID == 0x4015 {
				wired = true
				break
			}
			if attr.ProductID == 0x4011 {
				wireless = true
			}
		}
	}
	if wired {
		lvl := 100
		return &PeripheralItem{Slot: "keyboard", Kind: "键盘", Name: "贱驴 R2", Level: &lvl, Status: "有线连接", Online: true, Source: "HID USB"}
	}
	if wireless {
		return &PeripheralItem{Slot: "keyboard", Kind: "键盘", Name: "贱驴 R2", Level: nil, Status: "2.4G 在线", Online: true, Source: "HID 2.4G"}
	}
	return nil
}

// ---------------- PresentMon ETW FPS Tracker ----------------

const presentMonExe = `C:\Program Files\NVIDIA Corporation\FrameViewSDK\bin\PresentMon_x64.exe`

type FPSState struct {
	Available   bool     `json:"available"`
	FPS         *float64 `json:"fps"`
	Low1        *float64 `json:"low_1"`
	FrametimeMs *float64 `json:"frametime_ms"`
	Status      string   `json:"status"`
}

type FPSTracker struct {
	mu      sync.Mutex
	avail   bool
	pid     int
	cmd     *exec.Cmd
	samples []float64
	state   FPSState
}

func newFPSTracker() *FPSTracker {
	_, err := os.Stat(presentMonExe)
	avail := err == nil
	return &FPSTracker{avail: avail, state: FPSState{Available: avail, Status: "待进入游戏"}}
}

func (ft *FPSTracker) setTarget(pid int, active bool) {
	if !ft.avail {
		return
	}
	ft.mu.Lock()
	defer ft.mu.Unlock()
	if !active || pid <= 0 {
		if ft.cmd != nil {
			_ = ft.cmd.Process.Kill()
			ft.cmd = nil
			ft.pid = 0
			ft.samples = nil
			ft.state = FPSState{Available: true, Status: "待进入游戏"}
		}
		return
	}
	if ft.pid == pid && ft.cmd != nil {
		return
	}
	if ft.cmd != nil {
		_ = ft.cmd.Process.Kill()
	}
	cmd := exec.Command(presentMonExe, "--process_id", strconv.Itoa(pid), "--output_stdout", "--no_console_stats", "--stop_existing_session")
	hideWindow(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		ft.state.Status = "需管理员权限"
		return
	}
	if err := cmd.Start(); err != nil {
		ft.state.Status = "需管理员权限"
		return
	}
	ft.cmd = cmd
	ft.pid = pid
	ft.samples = nil
	ft.state = FPSState{Available: true, Status: "采集中..."}
	go func(c *exec.Cmd) {
		sc := bufio.NewScanner(stdout)
		col := -1
		last := time.Now()
		for sc.Scan() {
			parts := strings.Split(strings.TrimSpace(sc.Text()), ",")
			if col < 0 {
				for i, nm := range parts {
					low := strings.ToLower(strings.TrimSpace(nm))
					if low == "msbetweenpresents" || low == "frametime" {
						col = i
						break
					}
				}
				continue
			}
			if col >= len(parts) {
				continue
			}
			ms, err := strconv.ParseFloat(strings.TrimSpace(parts[col]), 64)
			if err != nil || ms < 0.5 || ms > 500 {
				continue
			}
			ft.mu.Lock()
			ft.samples = append(ft.samples, ms)
			if len(ft.samples) > 120 {
				ft.samples = ft.samples[len(ft.samples)-120:]
			}
			if time.Since(last) >= 500*time.Millisecond && len(ft.samples) >= 5 {
				last = time.Now()
				var sum float64
				cp := append([]float64(nil), ft.samples...)
				for _, v := range cp {
					sum += v
				}
				avg := sum / float64(len(cp))
				sort.Slice(cp, func(i, j int) bool { return cp[i] > cp[j] })
				idx := int(float64(len(cp)) * 0.01)
				if idx >= len(cp) {
					idx = len(cp) - 1
				}
				fps := math.Round(1000.0 / avg)
				l1 := math.Round(1000.0 / cp[idx])
				am := math.Round(avg*10) / 10
				ft.state = FPSState{Available: true, FPS: &fps, Low1: &l1, FrametimeMs: &am, Status: "ETW 实时"}
			}
			ft.mu.Unlock()
		}
	}(cmd)
}

func (ft *FPSTracker) get() FPSState {
	ft.mu.Lock()
	defer ft.mu.Unlock()
	return ft.state
}

func (ft *FPSTracker) stop() {
	ft.setTarget(0, false)
}

func logicalCPUs() int { return runtime.NumCPU() }
