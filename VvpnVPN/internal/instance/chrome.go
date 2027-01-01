package instance

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/RevoVog/Vvpn/VvpnVPN/internal/logbus"
)

const DefaultTraceURL = "https://www.cloudflare.com/cdn-cgi/trace"

var nonAlnumRe = regexp.MustCompile(`[^a-z0-9]+`)

// SlugifyID turns a display name like "Work WARP!" into a safe profile ID like "work-warp".
func SlugifyID(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = nonAlnumRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "instance"
	}
	return s
}

// FindChrome locates chrome.exe using configuredPath (if not "auto"), the
// Windows App Paths registry key, and standard installation folders.
func FindChrome(configuredPath string) (string, error) {
	cfg := strings.TrimSpace(configuredPath)
	if cfg != "" && !strings.EqualFold(cfg, "auto") {
		if _, err := os.Stat(cfg); err != nil {
			return "", fmt.Errorf("configured chrome_path not found at %q: %w", cfg, err)
		}
		return cfg, nil
	}

	if regPath, err := chromePathFromRegistry(); err == nil && regPath != "" {
		if _, statErr := os.Stat(regPath); statErr == nil {
			return regPath, nil
		}
	}

	candidates := []string{
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		candidates = append(candidates, filepath.Join(local, `Google\Chrome\Application\chrome.exe`))
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", errors.New("Google Chrome not found; install Chrome or set chrome_path in data/settings.json")
}

// BuildArgs builds the exact command-line arguments for launching an isolated
// Chrome profile routed via either a local SOCKS5 tunnel port or direct internet.
func BuildArgs(profileDir string, tunnelPort int, isDirect bool, startURL string) []string {
	if strings.TrimSpace(startURL) == "" {
		startURL = DefaultTraceURL
	}
	args := []string{
		"--user-data-dir=" + profileDir,
	}
	if isDirect {
		args = append(args, "--no-proxy-server")
	} else {
		args = append(args,
			fmt.Sprintf("--proxy-server=socks5://127.0.0.1:%d", tunnelPort),
			"--force-webrtc-ip-handling-policy=disable_non_proxied_udp",
		)
	}
	args = append(args,
		"--no-first-run",
		"--no-default-browser-check",
		"--new-window",
		startURL,
	)
	return args
}

// Launch creates the profile directory if needed and starts Chrome as a detached
// process (not in sing-box's Job Object so windows survive app exit).
func Launch(chromePath, profileDir string, tunnelPort int, isDirect bool, startURL string, bus *logbus.Bus) (int, error) {
	absProfile, err := filepath.Abs(profileDir)
	if err != nil {
		absProfile = profileDir
	}
	if err := os.MkdirAll(absProfile, 0o755); err != nil {
		return 0, fmt.Errorf("create profile dir %q: %w", absProfile, err)
	}

	args := BuildArgs(absProfile, tunnelPort, isDirect, startURL)
	cmd := exec.Command(chromePath, args...)
	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("launch chrome: %w", err)
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Release()

	if bus != nil {
		mode := "direct"
		if !isDirect {
			mode = fmt.Sprintf("socks5://127.0.0.1:%d", tunnelPort)
		}
		bus.Info("chrome", "launched PID %d (%s) profile=%s", pid, mode, absProfile)
	}
	return pid, nil
}
