package updater

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type Config struct {
	Interval      string   `json:"interval"`
	Timeout       string   `json:"timeout"`
	Language      string   `json:"language"`
	Terminal      []string `json:"terminal"`
	Flatpak       bool     `json:"flatpak"`
	Notifications bool     `json:"notifications"`
}

func DefaultConfig() Config {
	return Config{Interval: "1h", Timeout: "5m", Language: "auto", Flatpak: true, Notifications: true}
}
func ConfigPath() string {
	dir, _ := os.UserConfigDir()
	return filepath.Join(dir, "fedora-update", "config.json")
}
func LoadConfig(path string) (Config, error) {
	c := DefaultConfig()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err = json.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	for name, value := range map[string]string{"interval": c.Interval, "timeout": c.Timeout} {
		d, e := time.ParseDuration(value)
		if e != nil || d < time.Second {
			return c, fmt.Errorf("%s must be a duration of at least 1s", name)
		}
	}
	if c.Language != "auto" && c.Language != "en" && c.Language != "es" {
		return c, fmt.Errorf("language must be auto, en or es")
	}
	if len(c.Terminal) > 0 && c.Terminal[0] == "" {
		return c, fmt.Errorf("terminal executable cannot be empty")
	}
	return c, nil
}
func CacheDir() string { dir, _ := os.UserCacheDir(); return filepath.Join(dir, "fedora-update") }
