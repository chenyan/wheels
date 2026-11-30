package memory

import (
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	envAutoDreamEnabled             = "AGX_AUTO_DREAM_ENABLED"
	envAutoDreamMinHours            = "AGX_AUTO_DREAM_MIN_HOURS"
	envAutoDreamMinSessions         = "AGX_AUTO_DREAM_MIN_SESSIONS"
	envAutoDreamScanIntervalMinutes = "AGX_AUTO_DREAM_SCAN_INTERVAL_MINUTES"
)

type DreamConfig struct {
	Enabled      bool
	MinHours     time.Duration
	MinSessions  int
	ScanInterval time.Duration
}

func DefaultDreamConfig() DreamConfig {
	return DreamConfig{
		Enabled:      false,
		MinHours:     24 * time.Hour,
		MinSessions:  5,
		ScanInterval: 10 * time.Minute,
	}
}

func LoadDreamConfigFromEnv() DreamConfig {
	cfg := DefaultDreamConfig()
	cfg.Enabled = parseEnvBool(envAutoDreamEnabled, cfg.Enabled)
	if h := parseEnvInt(envAutoDreamMinHours, 24); h > 0 {
		cfg.MinHours = time.Duration(h) * time.Hour
	}
	if s := parseEnvInt(envAutoDreamMinSessions, 5); s > 0 {
		cfg.MinSessions = s
	}
	if m := parseEnvInt(envAutoDreamScanIntervalMinutes, 10); m > 0 {
		cfg.ScanInterval = time.Duration(m) * time.Minute
	}
	return cfg
}

func AutoDreamEnabled() bool {
	if !MemoryEnabled() {
		return false
	}
	return LoadDreamConfigFromEnv().Enabled
}

func parseEnvBool(key string, def bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if v == "" {
		return def
	}
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return def
	}
}

func parseEnvInt(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}
