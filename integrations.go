package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var wmoWeatherZH = map[int]string{
	0: "晴", 1: "大部晴朗", 2: "多云", 3: "阴", 45: "雾", 48: "雾凇",
	51: "毛毛雨", 53: "小雨", 55: "较强毛毛雨", 56: "冻毛毛雨", 57: "较强冻毛毛雨",
	61: "小雨", 63: "中雨", 65: "大雨", 66: "冻雨", 67: "强冻雨",
	71: "小雪", 73: "中雪", 75: "大雪", 77: "米雪",
	80: "小阵雨", 81: "阵雨", 82: "强阵雨", 85: "小阵雪", 86: "强阵雪",
	95: "雷暴", 96: "雷暴伴冰雹", 99: "强雷暴伴冰雹",
}

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

// ---------------- Weather ----------------

type savedLocation struct {
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
	Label   string  `json:"label"`
	Updated string  `json:"updated"`
}

type WeatherData struct {
	OK           bool     `json:"ok"`
	NeedLocation bool     `json:"need_location"`
	City         string   `json:"city"`
	Lat          *float64 `json:"lat"`
	Lon          *float64 `json:"lon"`
	TempC        *int     `json:"temp_c"`
	FeelsC       *int     `json:"feels_c"`
	Humidity     *int     `json:"humidity"`
	WindKMH      *int     `json:"wind_kmh"`
	Desc         string   `json:"desc"`
	HighC        *int     `json:"high_c"`
	LowC         *int     `json:"low_c"`
	Updated      *string  `json:"updated"`
	Source       string   `json:"source"`
}

type WeatherCollector struct {
	mu      sync.RWMutex
	locFile string
	city    string
	lat     float64
	lon     float64
	hasLoc  bool
	label   string
	data    WeatherData
	wake    chan struct{}
	stop    chan struct{}
	client  *http.Client
}

func newWeatherCollector(baseDir, city string) *WeatherCollector {
	wc := &WeatherCollector{
		locFile: filepath.Join(baseDir, "weather_location.json"),
		city:    strings.TrimSpace(city),
		wake:    make(chan struct{}, 1),
		stop:    make(chan struct{}),
		client:  &http.Client{Timeout: 8 * time.Second},
	}
	if b, err := os.ReadFile(wc.locFile); err == nil {
		var s savedLocation
		if json.Unmarshal(b, &s) == nil && s.Lat >= -90 && s.Lat <= 90 && s.Lon >= -180 && s.Lon <= 180 {
			wc.lat, wc.lon, wc.label, wc.hasLoc = s.Lat, s.Lon, strings.TrimSpace(s.Label), true
		}
	}
	cityLabel := wc.label
	if cityLabel == "" {
		if wc.city != "" {
			cityLabel = wc.city
		} else {
			cityLabel = "待定位"
		}
	}
	desc := "获取中..."
	if !wc.hasLoc {
		desc = "点此定位"
	}
	wc.data = WeatherData{
		OK: false, NeedLocation: !wc.hasLoc, City: cityLabel, Desc: desc, Source: "Open-Meteo",
	}
	if wc.hasLoc {
		la, lo := wc.lat, wc.lon
		wc.data.Lat, wc.data.Lon = &la, &lo
	}
	return wc
}

func (wc *WeatherCollector) start() {
	if !wc.hasLoc && wc.city != "" {
		go func() {
			_ = wc.setCity(wc.city)
		}()
	}
	go wc.loop()
}

func (wc *WeatherCollector) get() WeatherData {
	wc.mu.RLock()
	defer wc.mu.RUnlock()
	return wc.data
}

func (wc *WeatherCollector) saveLoc(lat, lon float64, label string) {
	b, _ := json.MarshalIndent(savedLocation{
		Lat: math.Round(lat*1e5) / 1e5, Lon: math.Round(lon*1e5) / 1e5,
		Label: label, Updated: time.Now().Format("2006-01-02T15:04:05"),
	}, "", "  ")
	_ = os.WriteFile(wc.locFile, b, 0644)
}

func (wc *WeatherCollector) setLocation(lat, lon float64, label string) error {
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return fmt.Errorf("invalid coordinates")
	}
	label = strings.TrimSpace(label)
	wc.mu.Lock()
	wc.lat, wc.lon, wc.label, wc.hasLoc = lat, lon, label, true
	wc.data.NeedLocation = false
	wc.data.City = label
	wc.mu.Unlock()
	wc.saveLoc(lat, lon, label)
	_ = wc.fetchOnce()
	select {
	case wc.wake <- struct{}{}:
	default:
	}
	return nil
}

func (wc *WeatherCollector) setCity(q string) error {
	q = strings.TrimSpace(q)
	if q == "" {
		return fmt.Errorf("empty city")
	}
	u := "https://geocoding-api.open-meteo.com/v1/search?name=" + url.QueryEscape(q) + "&count=1&language=zh&format=json"
	resp, err := wc.client.Get(u)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var j struct {
		Results []struct {
			Name   string  `json:"name"`
			Admin1 string  `json:"admin1"`
			Lat    float64 `json:"latitude"`
			Lon    float64 `json:"longitude"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&j); err != nil || len(j.Results) == 0 {
		return fmt.Errorf("city not found")
	}
	r := j.Results[0]
	label := r.Name
	if r.Admin1 != "" && r.Admin1 != r.Name {
		label = r.Admin1 + "·" + r.Name
	}
	return wc.setLocation(r.Lat, r.Lon, label)
}

func (wc *WeatherCollector) fetchOnce() error {
	wc.mu.RLock()
	has, lat, lon, label := wc.hasLoc, wc.lat, wc.lon, wc.label
	wc.mu.RUnlock()
	if !has {
		return nil
	}
	u := fmt.Sprintf("https://api.open-meteo.com/v1/forecast?latitude=%.5f&longitude=%.5f&current=temperature_2m,relative_humidity_2m,apparent_temperature,weather_code,wind_speed_10m&daily=temperature_2m_max,temperature_2m_min&timezone=auto", lat, lon)
	resp, err := wc.client.Get(u)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var j struct {
		Current struct {
			Temp     float64 `json:"temperature_2m"`
			Humidity float64 `json:"relative_humidity_2m"`
			Feels    float64 `json:"apparent_temperature"`
			Code     int     `json:"weather_code"`
			Wind     float64 `json:"wind_speed_10m"`
		} `json:"current"`
		Daily struct {
			Max []float64 `json:"temperature_2m_max"`
			Min []float64 `json:"temperature_2m_min"`
		} `json:"daily"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&j); err != nil {
		return err
	}
	t := int(math.Round(j.Current.Temp))
	f := int(math.Round(j.Current.Feels))
	h := int(math.Round(j.Current.Humidity))
	w := int(math.Round(j.Current.Wind))
	upd := time.Now().Format("15:04")
	la, lo := math.Round(lat*1e5)/1e5, math.Round(lon*1e5)/1e5
	desc := wmoWeatherZH[j.Current.Code]
	if desc == "" {
		desc = "未知"
	}
	d := WeatherData{
		OK: true, NeedLocation: false, City: label, Lat: &la, Lon: &lo,
		TempC: &t, FeelsC: &f, Humidity: &h, WindKMH: &w, Desc: desc, Updated: &upd, Source: "Open-Meteo",
	}
	if len(j.Daily.Max) > 0 {
		hi := int(math.Round(j.Daily.Max[0]))
		d.HighC = &hi
	}
	if len(j.Daily.Min) > 0 {
		lw := int(math.Round(j.Daily.Min[0]))
		d.LowC = &lw
	}
	wc.mu.Lock()
	wc.data = d
	wc.mu.Unlock()
	return nil
}

func (wc *WeatherCollector) loop() {
	for {
		wait := 10 * time.Minute
		if wc.hasLoc {
			if err := wc.fetchOnce(); err != nil {
				wait = time.Minute
			}
		} else {
			wait = 30 * time.Second
		}
		select {
		case <-wc.stop:
			return
		case <-wc.wake:
		case <-time.After(wait):
		}
	}
}

// ---------------- Agy Lite Reader ----------------

var reAgyListen = regexp.MustCompile(`listening on (127\.0\.0\.1:\d+)`)

type AgyQuotaWin struct {
	RemainingPct float64 `json:"remaining_pct"`
	ResetAt      *string `json:"reset_at"`
	Group        string  `json:"group"`
}

type AgyQuota struct {
	Available bool         `json:"available"`
	FiveHour  *AgyQuotaWin `json:"five_hour"`
	Weekly    *AgyQuotaWin `json:"weekly"`
	UpdatedAt *string      `json:"updated_at"`
	Group     string       `json:"group"`
	Source    string       `json:"source"`
}

type AgyStats struct {
	Available      bool           `json:"available"`
	Source         string         `json:"source"`
	PluginVersion  string         `json:"plugin_version,omitempty"`
	QuotaAvailable bool           `json:"quota_available"`
	Quota          AgyQuota       `json:"quota"`
	Session        map[string]any `json:"session"`
	Usage          map[string]any `json:"usage"`
}

type AgyLiteReader struct {
	enabled     bool
	overrideURL string
	logPath     string
	client      *http.Client
	lastFetch   time.Time
	cached      AgyStats
}

func newAgyLiteReader(cfg AgyLiteCfg) *AgyLiteReader {
	home, _ := os.UserHomeDir()
	lp := strings.TrimSpace(cfg.LogPath)
	if lp == "" {
		lp = filepath.Join(home, ".gemini", "antigravity", "sidecar_data", "agy-lite", "panel", "logs", "sidecar.log")
	}
	return &AgyLiteReader{
		enabled:     cfg.Enabled,
		overrideURL: strings.TrimRight(strings.TrimSpace(cfg.URL), "/"),
		logPath:     lp,
		client:      &http.Client{Timeout: 1500 * time.Millisecond},
		cached:      AgyStats{Source: "agy-lite", Quota: AgyQuota{Source: "agy-lite"}, Session: map[string]any{}, Usage: map[string]any{}},
	}
}

func (r *AgyLiteReader) discoverURL() string {
	if r.overrideURL != "" {
		return r.overrideURL
	}
	b, err := os.ReadFile(r.logPath)
	if err != nil {
		return ""
	}
	if len(b) > 8192 {
		b = b[len(b)-8192:]
	}
	ms := reAgyListen.FindAllStringSubmatch(string(b), -1)
	if len(ms) == 0 {
		return ""
	}
	return "http://" + ms[len(ms)-1][1]
}

func fmtResetMs(resetMs *float64, pct float64) *string {
	if resetMs == nil {
		if pct >= 99.5 {
			s := "已满额"
			return &s
		}
		return nil
	}
	diff := int64(*resetMs/1000.0) - time.Now().Unix()
	if diff <= 0 {
		s := "即将重置"
		return &s
	}
	d := diff / 86400
	h := (diff % 86400) / 3600
	m := (diff % 3600) / 60
	var out string
	if d > 0 {
		out = fmt.Sprintf("%d天%d时后", d, h)
	} else if h > 0 {
		out = fmt.Sprintf("%d时%d分后", h, m)
	} else {
		if m < 1 {
			m = 1
		}
		out = fmt.Sprintf("%d分后", m)
	}
	return &out
}

func (r *AgyLiteReader) get() AgyStats {
	if !r.enabled {
		return r.cached
	}
	if time.Since(r.lastFetch) < 2500*time.Millisecond {
		return r.cached
	}
	r.lastFetch = time.Now()
	base := r.discoverURL()
	if base == "" {
		return r.cached
	}
	resp, err := r.client.Get(base + "/api/snapshot")
	if err != nil {
		return r.cached
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return r.cached
	}
	var raw map[string]any
	if json.Unmarshal(body, &raw) != nil {
		return r.cached
	}
	tel, _ := raw["telemetry"].(map[string]any)
	prog, _ := raw["progress"].(map[string]any)
	totals, _ := raw["totals"].(map[string]any)
	settings, _ := raw["settings"].(map[string]any)
	phase, _ := prog["phase"].(map[string]any)

	asF := func(m map[string]any, k string) float64 {
		if m == nil {
			return 0
		}
		if v, ok := m[k].(float64); ok {
			return v
		}
		return 0
	}
	asS := func(m map[string]any, k string) string {
		if m == nil {
			return ""
		}
		if v, ok := m[k].(string); ok {
			return v
		}
		return ""
	}
	isRun, _ := prog["isRunning"].(bool)
	isStuck, _ := prog["isStuck"].(bool)
	st := "空闲"
	if isStuck {
		st = "停滞"
	} else if isRun {
		st = "运行中"
	}
	model := asS(tel, "model")
	if model == "" {
		model = "未知模型"
	}
	currency := strings.ToUpper(asS(settings, "currency"))
	if currency == "" {
		currency = "CNY"
	}
	rate := asF(settings, "cnyRate")
	if rate <= 0 {
		rate = 7.25
	}
	sym, mult := "$", 1.0
	if currency == "CNY" {
		sym, mult = "¥", rate
	}
	ctxUsed := int64(asF(tel, "contextTokens"))
	ctxMax := int64(asF(tel, "contextLimit"))
	ctxRem := ctxMax - ctxUsed
	if ctxRem < 0 {
		ctxRem = 0
	}
	cacheTok := int64(asF(tel, "totalCacheRead"))
	inTok := int64(asF(tel, "totalUncachedInput"))
	outTok := int64(asF(tel, "totalOutput"))
	tps := asF(tel, "lastStepTokPerSec")
	if tps == 0 {
		tps = asF(tel, "avgTokPerSec")
	}
	hit := asF(tel, "lastStepHitRatePct")
	if hit == 0 {
		hit = asF(tel, "sessionHitRatePct")
	}
	session := map[string]any{
		"model":        model,
		"status":       st,
		"phase":        asS(phase, "label"),
		"focus":        asS(prog, "focus"),
		"rounds":       int(asF(tel, "userTurnCount")),
		"requests":     int(asF(tel, "plannerStepCount")),
		"tps":          math.Round(tps*10) / 10,
		"avg_tps":      math.Round(asF(tel, "avgTokPerSec")*10) / 10,
		"peak_tps":     nil,
		"ttft_s":       math.Round(asF(tel, "lastLatencySec")*100) / 100,
		"cache_hit_pct": math.Round(hit*10) / 10,
		"cache_tokens": cacheTok,
		"input_tokens": inTok,
		"output_tokens": outTok,
		"total_tokens": cacheTok + inTok + outTok,
		"ctx_used":     ctxUsed,
		"ctx_max":      ctxMax,
		"ctx_remaining": ctxRem,
		"ctx_pct":      math.Round(asF(tel, "contextPct")*10) / 10,
		"cost_symbol":  sym,
		"session_cost": math.Round(asF(tel, "sessionCostUsd")*mult*100) / 100,
		"today_cost":   math.Round(asF(totals, "todayCostUsd")*mult*100) / 100,
		"week_cost":    math.Round(asF(totals, "weekCostUsd")*mult*100) / 100,
		"updated_at":   time.Now().Format("15:04:05"),
	}
	usage := map[string]any{
		"today_requests": int(asF(totals, "todaySteps")),
		"week_requests":  int(asF(totals, "weekSteps")),
		"today_cost":     math.Round(asF(totals, "todayCostUsd")*mult*100) / 100,
		"week_cost":      math.Round(asF(totals, "weekCostUsd")*mult*100) / 100,
		"cost_symbol":    sym,
	}

	quota := AgyQuota{Source: "agy-lite"}
	if qRaw, ok := raw["quota"].(map[string]any); ok {
		if groups, ok := qRaw["groups"].([]any); ok && len(groups) > 0 {
			mLow := strings.ToLower(model)
			var chosen map[string]any
			for _, gAny := range groups {
				g, ok := gAny.(map[string]any)
				if !ok {
					continue
				}
				gn := strings.ToLower(asS(g, "name"))
				if (strings.Contains(mLow, "claude") || strings.Contains(mLow, "gpt") || strings.Contains(mLow, "opus") || strings.Contains(mLow, "sonnet")) &&
					(strings.Contains(gn, "claude") || strings.Contains(gn, "gpt")) {
					chosen = g
					break
				}
				if strings.Contains(mLow, "gemini") && strings.Contains(gn, "gemini") {
					chosen = g
					break
				}
			}
			if chosen == nil {
				chosen, _ = groups[0].(map[string]any)
			}
			parseWin := func(key string) *AgyQuotaWin {
				w, ok := chosen[key].(map[string]any)
				if !ok {
					return nil
				}
				var pct float64
				if p, ok := w["pct"].(float64); ok {
					pct = p
				} else if f, ok := w["remainingFraction"].(float64); ok {
					pct = math.Round(f*1000) / 10
				} else {
					return nil
				}
				var rms *float64
				if rv, ok := w["resetMs"].(float64); ok {
					rms = &rv
				}
				return &AgyQuotaWin{
					RemainingPct: pct,
					ResetAt:      fmtResetMs(rms, pct),
					Group:        asS(chosen, "name"),
				}
			}
			quota.FiveHour = parseWin("fiveHour")
			quota.Weekly = parseWin("weekly")
			quota.Group = asS(chosen, "name")
			quota.Available = quota.FiveHour != nil || quota.Weekly != nil
			if um := asF(qRaw, "updatedAtMs"); um > 0 {
				s := time.UnixMilli(int64(um)).Format("15:04")
				quota.UpdatedAt = &s
			}
		}
	}

	r.cached = AgyStats{
		Available: true, Source: "agy-lite", PluginVersion: asS(raw, "version"),
		QuotaAvailable: quota.Available, Quota: quota, Session: session, Usage: usage,
	}
	return r.cached
}

// ---------------- Peripherals (Razer Synapse auto-discovery + JamesDonkey R2) ----------------

type PeripheralItem struct {
	Slot   string `json:"slot"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Level  *int   `json:"level"`
	Status string `json:"status"`
	Online bool   `json:"online"`
	Source string `json:"source"`
}

var knownRazer = map[int][2]string{
	1365: {"耳机", "旋风黑鲨 V2 专业版"},
	170:  {"鼠标", "巴塞利斯蛇 V3 专业版"},
	171:  {"鼠标", "巴塞利斯蛇 V3 专业版"},
}

var reRazerEvt = regexp.MustCompile(`"chargingStatus":"([^"]+)","level":(\d+)`)

func translateCharging(status string, lvl *int) string {
	s := strings.ToLower(strings.TrimSpace(status))
	switch {
	case s == "off":
		return "已关机"
	case strings.Contains(s, "charging") && !strings.Contains(s, "not") && !strings.Contains(s, "nocharge"):
		return "充电中"
	case strings.Contains(s, "full"):
		if lvl != nil && *lvl >= 99 {
			return "已充满"
		}
		return "未充电"
	case s == "notcharging" || s == "nocharge" || s == "discharge" || s == "discharging":
		return "使用中"
	default:
		if status == "" {
			return "在线"
		}
		return status
	}
}

func guessRazerKind(name, cat string) string {
	t := strings.ToLower(name + " " + cat)
	for _, k := range []string{"headset", "headphone", "blackshark", "kraken", "barracuda", "耳机"} {
		if strings.Contains(t, k) {
			return "耳机"
		}
	}
	for _, k := range []string{"mouse", "basilisk", "viper", "deathadder", "naga", "鼠标"} {
		if strings.Contains(t, k) {
			return "鼠标"
		}
	}
	for _, k := range []string{"keyboard", "huntsman", "blackwidow", "键盘"} {
		if strings.Contains(t, k) {
			return "键盘"
		}
	}
	return "外设"
}

func readTail(path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	size := fi.Size()
	if size > maxBytes {
		_, _ = f.Seek(size-maxBytes, io.SeekStart)
	}
	return io.ReadAll(f)
}

func queryPeripherals(cfg PeripheralsCfg) []PeripheralItem {
	out := make([]PeripheralItem, 0, 4)
	if cfg.RazerSynapse {
		razer := map[int]*PeripheralItem{}
		logDir := filepath.Join(os.Getenv("LOCALAPPDATA"), "Razer", "RazerAppEngine", "User Data", "Logs")
		if files, err := filepath.Glob(filepath.Join(logDir, "systray_systrayv2*.log")); err == nil && len(files) > 0 {
			sort.Slice(files, func(i, j int) bool {
				fi, _ := os.Stat(files[i])
				fj, _ := os.Stat(files[j])
				if fi == nil || fj == nil {
					return false
				}
				return fi.ModTime().After(fj.ModTime())
			})
			for _, lf := range files {
				b, err := readTail(lf, 512*1024)
				if err != nil {
					continue
				}
				lines := strings.Split(string(b), "\n")
				found := false
				for i := len(lines) - 1; i >= 0; i-- {
					line := lines[i]
					if !strings.Contains(line, "powerStatus") || !strings.Contains(line, "productId") {
						continue
					}
					br := strings.IndexByte(line, ']')
					if br < 0 {
						br = 0
					}
					st := strings.Index(line[br:], "[{")
					if st < 0 {
						continue
					}
					var arr []map[string]any
					if json.Unmarshal([]byte(line[br+st:]), &arr) != nil {
						continue
					}
					for _, d := range arr {
						pf, ok := d["productId"].(float64)
						ps, ok2 := d["powerStatus"].(map[string]any)
						if !ok || !ok2 {
							continue
						}
						pid := int(pf)
						cpid := pid
						if pid == 170 || pid == 171 {
							cpid = 170
						}
						if ex, exists := razer[cpid]; exists && ex.Online {
							continue
						}
						chg, _ := ps["chargingStatus"].(string)
						var lvl *int
						if lv, ok := ps["level"].(float64); ok {
							l := int(lv)
							lvl = &l
						}
						kind, name := "", ""
						if kn, ok := knownRazer[cpid]; ok {
							kind, name = kn[0], kn[1]
						} else {
							name, _ = d["name"].(string)
							if name == "" {
								name, _ = d["productName"].(string)
							}
							if name == "" {
								name = fmt.Sprintf("Razer #%d", cpid)
							}
							cat, _ := d["category"].(string)
							kind = guessRazerKind(name, cat)
						}
						isOff := strings.ToLower(chg) == "off"
						stText := "已关机"
						if !isOff {
							stText = translateCharging(chg, lvl)
						} else {
							lvl = nil
						}
						razer[cpid] = &PeripheralItem{
							Slot: fmt.Sprintf("razer_%d", cpid), Kind: kind, Name: name,
							Level: lvl, Status: stText, Online: !isOff && lvl != nil, Source: "Razer Synapse",
						}
					}
					found = true
					break
				}
				if found {
					break
				}
			}
			// Check fresher products_<pid>*.log events
			for pid, dev := range razer {
				pfs, err := filepath.Glob(filepath.Join(logDir, fmt.Sprintf("products_%d*.log", pid)))
				if err != nil || len(pfs) == 0 {
					continue
				}
				sort.Slice(pfs, func(i, j int) bool {
					fi, _ := os.Stat(pfs[i])
					fj, _ := os.Stat(pfs[j])
					if fi == nil || fj == nil {
						return false
					}
					return fi.ModTime().After(fj.ModTime())
				})
				b, err := readTail(pfs[0], 160000)
				if err != nil {
					continue
				}
				ms := reRazerEvt.FindAllStringSubmatch(string(b), -1)
				if len(ms) > 0 {
					last := ms[len(ms)-1]
					chg := last[1]
					lv, _ := strconv.Atoi(last[2])
					if strings.ToLower(chg) == "off" {
						dev.Level, dev.Status, dev.Online = nil, "已关机", false
					} else {
						dev.Level = &lv
						dev.Status = translateCharging(chg, dev.Level)
						dev.Online = true
					}
				}
			}
		}
		var list []PeripheralItem
		for _, v := range razer {
			list = append(list, *v)
		}
		ord := map[string]int{"耳机": 0, "鼠标": 1, "键盘": 2, "外设": 3}
		sort.Slice(list, func(i, j int) bool {
			oi, oj := ord[list[i].Kind], ord[list[j].Kind]
			if oi != oj {
				return oi < oj
			}
			return list[i].Name < list[j].Name
		})
		out = append(out, list...)
	}

	if cfg.JamesDonkeyR2 {
		if kb := queryJamesDonkeyR2(); kb != nil {
			out = append(out, *kb)
		}
	}

	// Generic Windows Bluetooth / PnP battery auto-detection (cached 15s)
	btItems := queryBluetoothBatteries()
	for _, bt := range btItems {
		dup := false
		btLow := strings.ToLower(bt.Name)
		for _, ex := range out {
			exLow := strings.ToLower(ex.Name)
			if strings.Contains(btLow, "razer") && strings.Contains(ex.Source, "Razer") {
				dup = true
				break
			}
			if btLow != "" && (btLow == exLow || strings.Contains(btLow, exLow) || strings.Contains(exLow, btLow)) {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, bt)
		}
	}
	return out
}

var (
	btMu       sync.Mutex
	btTs       time.Time
	btCache    []PeripheralItem
	btFetching bool
)

func queryBluetoothBatteries() []PeripheralItem {
	btMu.Lock()
	cp := append([]PeripheralItem(nil), btCache...)
	needRefresh := !btFetching && (btTs.IsZero() || time.Since(btTs) >= 20*time.Second)
	if needRefresh {
		btFetching = true
		go refreshBluetoothBatteriesAsync()
	}
	btMu.Unlock()
	return cp
}

func refreshBluetoothBatteriesAsync() {
	ps := `$ErrorActionPreference='SilentlyContinue';$key='{104EA319-6EE2-4701-BD47-8DDBF425BBE5} 2';$res=@();$devs=Get-PnpDevice -PresentOnly | Where-Object { $_.InstanceId -like 'BTHENUM\*' -or $_.InstanceId -like 'BTHLEDEVICE\*' -or $_.Class -in @('Bluetooth','MEDIA') };foreach($d in $devs){$p=Get-PnpDeviceProperty -InstanceId $d.InstanceId -KeyName $key;if($p -and $null -ne $p.Data){$lvl=[int]$p.Data;if($lvl -ge 0 -and $lvl -le 100){$res+=[PSCustomObject]@{id=$d.InstanceId;name=$d.FriendlyName;level=$lvl}}}};if($res.Count -gt 0){$res | ConvertTo-Json -Compress}`
	cmd := exec.Command("powershell", "-NoProfile", "-Command", ps)
	hideWindow(cmd)
	b, err := cmd.Output()
	var items []PeripheralItem
	if err == nil && len(bytes.TrimSpace(b)) > 0 {
		raw := bytes.TrimSpace(b)
		var arr []struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Level int    `json:"level"`
		}
		if raw[0] == '{' {
			var one struct {
				ID    string `json:"id"`
				Name  string `json:"name"`
				Level int    `json:"level"`
			}
			if json.Unmarshal(raw, &one) == nil && one.Name != "" {
				arr = append(arr, one)
			}
		} else {
			_ = json.Unmarshal(raw, &arr)
		}
		seen := map[string]bool{}
		for _, it := range arr {
			nm := strings.TrimSpace(it.Name)
			if nm == "" || seen[nm] {
				continue
			}
			seen[nm] = true
			lvl := it.Level
			items = append(items, PeripheralItem{
				Slot:   "bt_" + strconv.Itoa(len(items)),
				Kind:   guessRazerKind(nm, ""),
				Name:   nm,
				Level:  &lvl,
				Status: "蓝牙在线",
				Online: true,
				Source: "Windows BT",
			})
		}
	}
	btMu.Lock()
	btTs = time.Now()
	btCache = items
	btFetching = false
	btMu.Unlock()
}

// ---------------- Blender / Illustrator / Browser helpers ----------------

func readBlenderStats(cfg BlenderCfg) map[string]any {
	home, _ := os.UserHomeDir()
	cands := []string{}
	if strings.TrimSpace(cfg.StatsPath) != "" {
		cands = append(cands, cfg.StatsPath)
	}
	cands = append(cands, filepath.Join(home, ".pc-monitor", "blender_stats.json"), filepath.Join(exeBaseDir(), "blender_stats.json"))
	for _, p := range cands {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var d map[string]any
		if json.Unmarshal(b, &d) == nil {
			d["available"] = true
			return d
		}
	}
	return map[string]any{"available": false, "file": "未连接", "faces": nil, "verts": nil, "tris": nil, "objects": nil, "updated": nil}
}

var (
	aiSizeMu    sync.Mutex
	aiSizeCache = map[string]struct {
		ts   time.Time
		size *int64
		path string
	}{}
	reAIDoc = regexp.MustCompile(`^(.+?)(\*?)\s*@\s*(.+)$`)
)

func getIllustratorInfo(title string) map[string]any {
	t := strings.TrimSpace(title)
	if t == "" {
		return map[string]any{"filename": "未检测到文档", "format": "--", "size_label": "--", "unsaved": false, "meta": "--"}
	}
	fname, unsaved, meta := t, false, "--"
	if m := reAIDoc.FindStringSubmatch(t); len(m) == 4 {
		fname, unsaved, meta = strings.TrimSpace(m[1]), m[2] != "", strings.TrimSpace(m[3])
	} else if strings.HasSuffix(t, "*") {
		fname, unsaved = strings.TrimSpace(strings.TrimSuffix(t, "*")), true
	}
	ext := strings.ToUpper(strings.TrimPrefix(filepath.Ext(fname), "."))
	if ext == "" {
		ext = "未保存"
	}
	var sz *int64
	var fp string
	aiSizeMu.Lock()
	if c, ok := aiSizeCache[fname]; ok && time.Since(c.ts) < 15*time.Second {
		sz, fp = c.size, c.path
		aiSizeMu.Unlock()
	} else {
		aiSizeMu.Unlock()
		home, _ := os.UserHomeDir()
		logs, _ := filepath.Glob(filepath.Join(home, "AppData", "Roaming", "Adobe", "Adobe Illustrator*", "*", "x64", "RecentDataCache.log"))
		sort.Sort(sort.Reverse(sort.StringSlice(logs)))
		pat := regexp.MustCompile(`(?i)[A-Za-z]:\\[^\x00-\x1f"'<>|?*]+?` + regexp.QuoteMeta(fname))
		for i, lg := range logs {
			if i >= 2 {
				break
			}
			b, err := os.ReadFile(lg)
			if err != nil {
				continue
			}
			for _, m := range pat.FindAll(b, -1) {
				cand := string(bytes.ToValidUTF8(m, []byte{}))
				if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
					v := fi.Size()
					sz, fp = &v, cand
					break
				}
			}
			if sz != nil {
				break
			}
		}
		aiSizeMu.Lock()
		aiSizeCache[fname] = struct {
			ts   time.Time
			size *int64
			path string
		}{time.Now(), sz, fp}
		aiSizeMu.Unlock()
	}
	lbl := "--"
	if sz == nil {
		if ext == "未保存" {
			lbl = "未落盘"
		}
	} else if *sz >= 1024*1024 {
		lbl = fmt.Sprintf("%.2f MB", float64(*sz)/(1024*1024))
	} else if *sz >= 1024 {
		lbl = fmt.Sprintf("%.1f KB", float64(*sz)/1024)
	} else {
		lbl = fmt.Sprintf("%d B", *sz)
	}
	return map[string]any{
		"filename": fname, "format": ext, "size_bytes": sz, "size_label": lbl, "unsaved": unsaved, "meta": meta, "path": fp,
	}
}

var (
	tabMu    sync.Mutex
	tabTs    time.Time
	tabProc  string
	tabCount *int
)

func getBrowserTabsCount(procName string) *int {
	stem := strings.ToLower(strings.TrimSuffix(procName, filepath.Ext(procName)))
	if stem == "" {
		stem = "chrome"
	}
	tabMu.Lock()
	if stem == tabProc && time.Since(tabTs) < 3*time.Second {
		v := tabCount
		tabMu.Unlock()
		return v
	}
	tabMu.Unlock()

	ps := fmt.Sprintf(`Add-Type -AssemblyName UIAutomationClient,UIAutomationTypes;$procs=Get-Process -Name '%s' -ErrorAction SilentlyContinue|Where-Object{$_.MainWindowHandle -ne 0};$total=0;$found=$false;foreach($p in $procs){try{$el=[System.Windows.Automation.AutomationElement]::FromHandle($p.MainWindowHandle);$cond=New-Object System.Windows.Automation.PropertyCondition([System.Windows.Automation.AutomationElement]::ControlTypeProperty,[System.Windows.Automation.ControlType]::TabItem);$total+=$el.FindAll([System.Windows.Automation.TreeScope]::Descendants,$cond).Count;$found=$true}catch{}};if($found){Write-Output $total}`, stem)
	cmd := exec.Command("powershell", "-NoProfile", "-Command", ps)
	hideWindow(cmd)
	out, err := cmd.Output()
	var cnt *int
	if err == nil {
		if n, err2 := strconv.Atoi(strings.TrimSpace(string(out))); err2 == nil {
			cnt = &n
		}
	}
	tabMu.Lock()
	tabTs, tabProc, tabCount = time.Now(), stem, cnt
	tabMu.Unlock()
	return cnt
}

// ---------------- ADB Watchdog ----------------

func startADBWatchdog(baseDir string, port, intervalS int, stop <-chan struct{}) {
	adb := filepath.Join(baseDir, "tools", "platform-tools", "adb.exe")
	if _, err := os.Stat(adb); err != nil {
		p, err2 := exec.LookPath("adb")
		if err2 != nil {
			return
		}
		adb = p
	}
	go func() {
		rule := fmt.Sprintf("tcp:%d", port)
		wasConn := false
		t := time.NewTicker(time.Duration(intervalS) * time.Second)
		defer t.Stop()
		run := func(args ...string) (string, error) {
			cmd := exec.Command(adb, args...)
			hideWindow(cmd)
			b, err := cmd.Output()
			return string(b), err
		}
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				devs, err := run("devices")
				hasDev := false
				if err == nil {
					for i, line := range strings.Split(devs, "\n") {
						if i == 0 {
							continue
						}
						fs := strings.Fields(line)
						if len(fs) >= 2 && fs[1] == "device" {
							hasDev = true
							break
						}
					}
				}
				if hasDev {
					rev, _ := run("reverse", "--list")
					if !strings.Contains(rev, rule+" "+rule) {
						_, _ = run("reverse", rule, rule)
						if !wasConn {
							_, _ = run("shell", "input", "keyevent", "KEYCODE_WAKEUP")
							_, _ = run("shell", "am", "start", "-a", "android.intent.action.VIEW", "-d", fmt.Sprintf("http://127.0.0.1:%d/", port))
						}
					}
					wasConn = true
				} else {
					wasConn = false
				}
			}
		}
	}()
}
