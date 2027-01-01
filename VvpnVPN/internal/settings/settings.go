package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Settings holds all user-editable configuration for Vvpn.
type Settings struct {
	SingboxPath  string       `json:"singbox_path"`
	ChromePath   string       `json:"chrome_path"`
	DataDir      string       `json:"data_dir"`
	DNS          string       `json:"dns"`
	LogLevel     string       `json:"log_level"`
	ClashAPIPort int          `json:"clash_api_port"`
	Health       HealthConfig `json:"health"`
	Tunnels      []Tunnel     `json:"tunnels"`
	Instances    []Instance   `json:"instances"`
}

// HealthConfig configures tunnel and direct connectivity probes.
type HealthConfig struct {
	URL                   string `json:"url"`
	IntervalSeconds       int    `json:"interval_seconds"`
	TimeoutSeconds        int    `json:"timeout_seconds"`
	MaxFailures           int    `json:"max_failures"`
	StartupTimeoutSeconds int    `json:"startup_timeout_seconds"`
}

// Tunnel defines one proxy tunnel managed by Vvpn.
type Tunnel struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Type         string `json:"type"`
	Port         int    `json:"port"`
	EndpointPort int    `json:"endpoint_port"`
}

// Instance defines a Chrome window profile bound to either "direct" or a tunnel ID.
type Instance struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Tunnel  string `json:"tunnel"`
	Browser string `json:"browser"`
}

// Defaults returns the default Vvpn v1.0 settings.
func Defaults() Settings {
	return Settings{
		SingboxPath:  filepath.FromSlash("bin/sing-box.exe"),
		ChromePath:   "auto",
		DataDir:      "data",
		DNS:          "cloudflare",
		LogLevel:     "info",
		ClashAPIPort: 9090,
		Health: HealthConfig{
			URL:                   "https://www.cloudflare.com/cdn-cgi/trace",
			IntervalSeconds:       10,
			TimeoutSeconds:        5,
			MaxFailures:           3,
			StartupTimeoutSeconds: 20,
		},
		Tunnels: []Tunnel{
			{
				ID:           "warp",
				Name:         "Cloudflare WARP",
				Type:         "warp",
				Port:         2081,
				EndpointPort: 2408,
			},
		},
		Instances: []Instance{
			{
				ID:      "direct",
				Name:    "Direct",
				Tunnel:  "direct",
				Browser: "chrome",
			},
			{
				ID:      "warp-1",
				Name:    "WARP window",
				Tunnel:  "warp",
				Browser: "chrome",
			},
		},
	}
}

// Validate checks that all settings values are consistent and safe.
func (s Settings) Validate() error {
	if s.DNS != "cloudflare" && s.DNS != "google" {
		return fmt.Errorf("invalid dns %q: must be \"cloudflare\" or \"google\"", s.DNS)
	}

	switch strings.ToLower(s.LogLevel) {
	case "trace", "debug", "info", "warn", "error", "fatal":
	default:
		return fmt.Errorf("invalid log_level %q: must be trace, debug, info, warn, error, or fatal", s.LogLevel)
	}

	if err := checkLocalPort("clash_api_port", s.ClashAPIPort); err != nil {
		return err
	}

	if strings.TrimSpace(s.Health.URL) == "" {
		return errors.New("health.url must not be empty")
	}
	if s.Health.IntervalSeconds <= 0 {
		return errors.New("health.interval_seconds must be > 0")
	}
	if s.Health.TimeoutSeconds <= 0 {
		return errors.New("health.timeout_seconds must be > 0")
	}
	if s.Health.MaxFailures <= 0 {
		return errors.New("health.max_failures must be > 0")
	}
	if s.Health.StartupTimeoutSeconds <= 0 {
		return errors.New("health.startup_timeout_seconds must be > 0")
	}

	if len(s.Tunnels) == 0 {
		return errors.New("tunnels must contain at least one tunnel")
	}
	if len(s.Tunnels) > 1 {
		return fmt.Errorf("v1.0 supports only 1 tunnel (found %d)", len(s.Tunnels))
	}

	usedPorts := map[int]string{
		s.ClashAPIPort: "clash_api_port",
	}
	tunnelIDs := make(map[string]bool, len(s.Tunnels))

	for i, t := range s.Tunnels {
		if strings.TrimSpace(t.ID) == "" {
			return fmt.Errorf("tunnels[%d].id must not be empty", i)
		}
		if t.ID == "direct" {
			return fmt.Errorf("tunnels[%d].id cannot be \"direct\" (reserved)", i)
		}
		if tunnelIDs[t.ID] {
			return fmt.Errorf("duplicate tunnel id %q", t.ID)
		}
		tunnelIDs[t.ID] = true

		if t.Type != "warp" {
			return fmt.Errorf("tunnels[%d].type %q is not supported in v1.0 (only \"warp\")", i, t.Type)
		}
		if err := checkLocalPort(fmt.Sprintf("tunnels[%d].port", i), t.Port); err != nil {
			return err
		}
		if owner, dup := usedPorts[t.Port]; dup {
			return fmt.Errorf("port %d is already used by %s", t.Port, owner)
		}
		usedPorts[t.Port] = fmt.Sprintf("tunnel %q", t.ID)

		if t.EndpointPort < 1 || t.EndpointPort > 65535 {
			return fmt.Errorf("tunnels[%d].endpoint_port %d must be between 1 and 65535", i, t.EndpointPort)
		}
	}

	instanceIDs := make(map[string]bool, len(s.Instances))
	for i, inst := range s.Instances {
		if strings.TrimSpace(inst.ID) == "" {
			return fmt.Errorf("instances[%d].id must not be empty", i)
		}
		if instanceIDs[inst.ID] {
			return fmt.Errorf("duplicate instance id %q", inst.ID)
		}
		instanceIDs[inst.ID] = true

		if strings.TrimSpace(inst.Name) == "" {
			return fmt.Errorf("instances[%d].name must not be empty", i)
		}
		if inst.Browser != "chrome" {
			return fmt.Errorf("instances[%d].browser %q is not supported in v1.0 (only \"chrome\")", i, inst.Browser)
		}
		if inst.Tunnel != "direct" && !tunnelIDs[inst.Tunnel] {
			return fmt.Errorf("instances[%d].tunnel %q does not match \"direct\" or any configured tunnel", i, inst.Tunnel)
		}
	}

	return nil
}

func checkLocalPort(name string, port int) error {
	if port < 1024 || port > 65535 {
		return fmt.Errorf("%s %d must be between 1024 and 65535", name, port)
	}
	return nil
}

// Load reads settings from path. If the file does not exist, it creates it with
// defaults and returns them.
func Load(path string) (Settings, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s := Defaults()
			if saveErr := Save(path, s); saveErr != nil {
				return Settings{}, fmt.Errorf("create default settings: %w", saveErr)
			}
			return s, nil
		}
		return Settings{}, fmt.Errorf("read settings %q: %w", path, err)
	}

	s := Defaults()
	if err := json.Unmarshal(data, &s); err != nil {
		return Settings{}, fmt.Errorf("parse settings %q: %w", path, err)
	}
	s.LogLevel = strings.ToLower(s.LogLevel)
	if err := s.Validate(); err != nil {
		return Settings{}, fmt.Errorf("invalid settings %q: %w", path, err)
	}
	return s, nil
}

// Save validates and writes settings atomically to path.
func Save(path string, s Settings) error {
	if err := s.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create settings dir: %w", err)
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal settings: %w", err)
	}
	data = append(data, '\n')

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write temp settings: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace settings: %w", err)
	}
	return nil
}
