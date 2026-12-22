//go:build !windows

package browsersession

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func SystemDiscoveryConfig() (DiscoveryConfig, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return DiscoveryConfig{}, errors.New("home directory unavailable")
	}
	cfg := DiscoveryConfig{Platform: runtime.GOOS, Home: home, ConfigHome: os.Getenv("XDG_CONFIG_HOME"), Executables: map[string]string{}}
	if runtime.GOOS == "darwin" {
		cfg.Applications = []string{"/Applications", filepath.Join(home, "Applications"), "/System/Applications"}
		return cfg, nil
	}
	commands := map[string][]string{"chrome": {"google-chrome", "google-chrome-stable", "chrome"}, "chromium": {"chromium", "chromium-browser"}, "edge": {"microsoft-edge", "microsoft-edge-stable", "msedge"}, "brave": {"brave-browser", "brave"}, "vivaldi": {"vivaldi", "vivaldi-stable"}, "opera": {"opera"}, "firefox": {"firefox"}}
	for browser, names := range commands {
		for _, name := range names {
			if path, err := exec.LookPath(name); err == nil {
				cfg.Executables[browser] = path
				break
			}
		}
	}
	return cfg, nil
}
