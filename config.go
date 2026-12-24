package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type ServerCfg struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

type WeatherCfg struct {
	City string `json:"city"`
}

type UICfg struct {
	SafeAreaLeftPx int      `json:"safe_area_left_px"`
	EnabledModes   []string `json:"enabled_modes"`
}

type AgyLiteCfg struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
	LogPath string `json:"log_path"`
}

type BlenderCfg struct {
	StatsPath string `json:"stats_path"`
}

type AppsCfg struct {
	ExtraGames []string `json:"extra_games"`
}

type PeripheralsCfg struct {
	RazerSynapse  bool `json:"razer_synapse"`
	JamesDonkeyR2 bool `json:"jamesdonkey_r2"`
}

type PollingCfg struct {
	GPUIntervalS  int `json:"gpu_interval_s"`
	ADBWatchdogS  int `json:"adb_watchdog_s"`
}

type AppConfig struct {
	Server      ServerCfg      `json:"server"`
	Weather     WeatherCfg     `json:"weather"`
	UI          UICfg          `json:"ui"`
	AgyLite     AgyLiteCfg     `json:"agy_lite"`
	Blender     BlenderCfg     `json:"blender"`
	Apps        AppsCfg        `json:"apps"`
	Peripherals PeripheralsCfg `json:"peripherals"`
	Polling     PollingCfg     `json:"polling"`
}

func defaultConfig() AppConfig {
	return AppConfig{
		Server: ServerCfg{Host: "127.0.0.1", Port: 8765},
		UI: UICfg{
			SafeAreaLeftPx: 10,
			EnabledModes:   []string{"default", "agy", "browser", "ai", "blender", "obs", "game"},
		},
		AgyLite:     AgyLiteCfg{Enabled: true},
		Peripherals: PeripheralsCfg{RazerSynapse: true, JamesDonkeyR2: true},
		Polling:     PollingCfg{GPUIntervalS: 2, ADBWatchdogS: 4},
	}
}

func loadConfig(baseDir string) AppConfig {
	cfg := defaultConfig()
	p := filepath.Join(baseDir, "config.json")
	b, err := os.ReadFile(p)
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(b, &cfg)
	if cfg.Server.Host == "" {
		cfg.Server.Host = "127.0.0.1"
	}
	if cfg.Server.Port <= 0 {
		cfg.Server.Port = 8765
	}
	if len(cfg.UI.EnabledModes) == 0 {
		cfg.UI.EnabledModes = []string{"default", "agy", "browser", "ai", "blender", "obs", "game"}
	}
	if cfg.Polling.GPUIntervalS < 1 {
		cfg.Polling.GPUIntervalS = 2
	}
	if cfg.Polling.ADBWatchdogS < 2 {
		cfg.Polling.ADBWatchdogS = 4
	}
	return cfg
}
