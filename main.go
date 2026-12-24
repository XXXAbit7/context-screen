package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

//go:embed static/phone.html static/logos/*.png
var staticFS embed.FS

var weekdayZH = []string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}

func exeBaseDir() string {
	exe, err := os.Executable()
	if err != nil {
		d, _ := os.Getwd()
		return d
	}
	return filepath.Dir(exe)
}

type StatsPayload struct {
	TS          string           `json:"ts"`
	Clock       string           `json:"clock"`
	Date        string           `json:"date"`
	DateShort   string           `json:"date_short"`
	Weekday     string           `json:"weekday"`
	Hostname    string           `json:"hostname"`
	UptimeS     uint64           `json:"uptime_s"`
	CPU         CPUInfo          `json:"cpu"`
	GPU         *GPUInfo         `json:"gpu"`
	RAM         RAMInfo          `json:"ram"`
	Net         map[string]any   `json:"net"`
	Disk        map[string]any   `json:"disk"`
	TopProcs    []ProcStat       `json:"top_procs"`
	Peripherals []PeripheralItem `json:"peripherals"`
	ActiveApp   ActiveApp        `json:"active_app"`
	FPS         FPSState         `json:"fps"`
	Browser     map[string]any   `json:"browser"`
	AI          map[string]any   `json:"ai"`
	Blender     map[string]any   `json:"blender"`
	Agy         AgyStats         `json:"agy"`
	Weather     WeatherData      `json:"weather"`
	UI          map[string]any   `json:"ui"`
}

func main() {
	debug.SetGCPercent(25)
	debug.SetMemoryLimit(24 << 20)
	baseDir := exeBaseDir()
	cfg := loadConfig(baseDir)

	host := flag.String("host", cfg.Server.Host, "Bind host")
	port := flag.Int("port", cfg.Server.Port, "Bind port")
	city := flag.String("city", cfg.Weather.City, "Optional weather city name")
	flag.Parse()

	hostname, _ := os.Hostname()
	cpuBrand := getCPUBrand()
	ramSpeed := getRAMSpeed()
	nvml := newNVMLReader()
	weather := newWeatherCollector(baseDir, *city)
	weather.start()
	agy := newAgyLiteReader(cfg.AgyLite)
	fps := newFPSTracker()
	defer fps.stop()

	stopCh := make(chan struct{})
	defer close(stopCh)
	startADBWatchdog(baseDir, *port, cfg.Polling.ADBWatchdogS, stopCh)

	var (
		mu         sync.RWMutex
		latest     StatsPayload
		cachedDisk []DiskVolume
		cachedProc []ProcStat
		cachedBr   map[string]struct {
			MB    float64
			Count int
		}
		cachedGPU    *GPUInfo
		cachedPeriph []PeripheralItem
	)

	collect := func(tick int) {
		now := time.Now()
		cpuPct := getCPUPercent()
		ram := getRAM(ramSpeed)
		netDown, netUp := getNetRates()

		if tick%cfg.Polling.GPUIntervalS == 0 {
			cachedGPU = nvml.query()
		}
		if tick%5 == 0 {
			cachedPeriph = queryPeripherals(cfg.Peripherals)
		}
		if tick%10 == 0 {
			cachedDisk = getDiskVolumes()
		}
		if tick%4 == 0 {
			cachedProc, cachedBr = snapshotProcs(ram.TotalGB)
		}

		active := getForegroundApp(cfg)
		fps.setTarget(active.PID, active.Mode == "game")

		var brInfo map[string]any
		if active.Mode == "browser" {
			low := strings.ToLower(active.Proc)
			e := cachedBr[low]
			brInfo = map[string]any{
				"name":       browserProcs[low],
				"proc":       low,
				"mem_gb":     math.Round(e.MB/1024*100) / 100,
				"mem_mb":     math.Round(e.MB),
				"proc_count": e.Count,
				"tabs":       getBrowserTabsCount(low),
			}
		}
		var aiInfo map[string]any
		if active.Mode == "ai" {
			aiInfo = getIllustratorInfo(active.Title)
		}
		payload := StatsPayload{
			TS:        now.Format("2006-01-02T15:04:05"),
			Clock:     now.Format("15:04:05"),
			Date:      now.Format("2006年01月02日"),
			DateShort: now.Format("01-02"),
			Weekday:   weekdayZH[int(now.Weekday())],
			Hostname:  hostname,
			UptimeS:   getUptimeS(),
			CPU: CPUInfo{
				Name: cpuBrand, Percent: cpuPct, CoresPhysical: logicalCPUs() / 2, CoresLogical: logicalCPUs(),
			},
			GPU: cachedGPU,
			RAM: ram,
			Net: map[string]any{"down_bps": netDown, "up_bps": netUp},
			Disk: map[string]any{
				"read_bps": 0, "write_bps": 0, "volumes": cachedDisk,
			},
			TopProcs:    cachedProc,
			Peripherals: cachedPeriph,
			ActiveApp:   active,
			FPS:         fps.get(),
			Browser:     brInfo,
			AI:          aiInfo,
			Blender:     readBlenderStats(cfg.Blender),
			Agy:         agy.get(),
			Weather:     weather.get(),
			UI: map[string]any{
				"safe_area_left_px": cfg.UI.SafeAreaLeftPx,
				"enabled_modes":     cfg.UI.EnabledModes,
			},
		}
		mu.Lock()
		latest = payload
		mu.Unlock()
	}

	collect(0)
	go func() {
		tick := 1
		t := time.NewTicker(1 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-t.C:
				collect(tick)
				tick++
			}
		}
	}()

	mux := http.NewServeMux()
	phoneHTML, _ := staticFS.ReadFile("static/phone.html")
	logosSub, _ := fs.Sub(staticFS, "static/logos")
	logosHandler := http.StripPrefix("/logos/", http.FileServer(http.FS(logosSub)))

	servePhone := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(phoneHTML)
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/phone" || r.URL.Path == "/index.html" {
			servePhone(w, r)
			return
		}
		http.NotFound(w, r)
	})
	mux.Handle("/logos/", logosHandler)
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/api/stats", func(w http.ResponseWriter, r *http.Request) {
		mu.RLock()
		p := latest
		mu.RUnlock()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(p)
	})
	mux.HandleFunc("/api/config", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(cfg)
	})
	mux.HandleFunc("/api/stream", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")
		fl, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", 500)
			return
		}
		t := time.NewTicker(1 * time.Second)
		defer t.Stop()
		send := func() bool {
			mu.RLock()
			b, err := json.Marshal(latest)
			mu.RUnlock()
			if err != nil {
				return true
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
				return false
			}
			fl.Flush()
			return true
		}
		if !send() {
			return
		}
		for {
			select {
			case <-r.Context().Done():
				return
			case <-t.C:
				if !send() {
					return
				}
			}
		}
	})
	mux.HandleFunc("/api/weather/location", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Lat   float64 `json:"lat"`
			Lon   float64 `json:"lon"`
			Label string  `json:"label"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(400)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if err := weather.setLocation(body.Lat, body.Lon, body.Label); err != nil {
			w.WriteHeader(400)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "weather": weather.get()})
	})
	mux.HandleFunc("/api/weather/city", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			City string `json:"city"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(400)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if err := weather.setCity(body.City); err != nil {
			w.WriteHeader(400)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "weather": weather.get()})
	})

	addr := fmt.Sprintf("%s:%d", *host, *port)
	srv := &http.Server{Addr: addr, Handler: mux}
	_ = srv.ListenAndServe()
}
