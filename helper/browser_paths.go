package browsersession

import (
	"os/exec"
	"path/filepath"
	"strings"
)

// BrowserCandidates 只列平台已知存储位置；未安装项由 DiscoverBrowsers 去除。
func BrowserCandidates(cfg DiscoveryConfig) []Installation {
	x := cfg.ConfigHome
	if !filepath.IsAbs(x) {
		x = filepath.Join(cfg.Home, ".config")
	}
	var roots map[string][]string
	switch cfg.Platform {
	case "darwin":
		base := filepath.Join(cfg.Home, "Library", "Application Support")
		roots = map[string][]string{
			"chrome": {filepath.Join(base, "Google", "Chrome")}, "chromium": {filepath.Join(base, "Chromium")},
			"edge": {filepath.Join(base, "Microsoft Edge")}, "brave": {filepath.Join(base, "BraveSoftware", "Brave-Browser")},
			"arc": {filepath.Join(base, "Arc", "User Data")}, "vivaldi": {filepath.Join(base, "Vivaldi")},
			"opera": {filepath.Join(base, "com.operasoftware.Opera")}, "firefox": {filepath.Join(base, "Firefox")},
			"safari": {filepath.Join(cfg.Home, "Library", "Containers", "com.apple.Safari", "Data", "Library", "Cookies", "Cookies.binarycookies"), filepath.Join(cfg.Home, "Library", "Cookies", "Cookies.binarycookies")},
		}
	case "linux":
		roots = map[string][]string{
			"chrome": {filepath.Join(x, "google-chrome")}, "chromium": {filepath.Join(x, "chromium")},
			"edge": {filepath.Join(x, "microsoft-edge")}, "brave": {filepath.Join(x, "BraveSoftware", "Brave-Browser"), filepath.Join(x, "brave-browser")},
			"vivaldi": {filepath.Join(x, "vivaldi")}, "opera": {filepath.Join(x, "opera")},
			"firefox": {filepath.Join(cfg.Home, ".mozilla", "firefox"), filepath.Join(cfg.Home, "snap", "firefox", "common", ".mozilla", "firefox"), filepath.Join(cfg.Home, ".var", "app", "org.mozilla.firefox", ".mozilla", "firefox"), filepath.Join(x, "mozilla", "firefox")},
		}
	case "windows":
		roots = map[string][]string{
			"chrome": {filepath.Join(cfg.LocalAppData, "Google", "Chrome", "User Data")}, "chromium": {filepath.Join(cfg.LocalAppData, "Chromium", "User Data")},
			"edge": {filepath.Join(cfg.LocalAppData, "Microsoft", "Edge", "User Data")}, "brave": {filepath.Join(cfg.LocalAppData, "BraveSoftware", "Brave-Browser", "User Data")},
			"arc":     {filepath.Join(cfg.LocalAppData, "Packages", arcPackageFamily, "LocalCache", "Local", "Arc", "User Data")},
			"vivaldi": {filepath.Join(cfg.LocalAppData, "Vivaldi", "User Data")}, "opera": {filepath.Join(cfg.AppData, "Opera Software", "Opera Stable"), filepath.Join(cfg.AppData, "Opera Software", "Opera GX Stable")}, "firefox": {filepath.Join(cfg.AppData, "Mozilla", "Firefox")},
		}
	default:
		return nil
	}
	var candidates []Installation
	for _, browser := range []string{"chrome", "chromium", "edge", "brave", "arc", "vivaldi", "opera", "firefox", "safari"} {
		exe := cfg.Executables[browser]
		launchVerified := false
		if exe == "" && cfg.Platform == "darwin" {
			exe, launchVerified = discoverBundle(cfg.Applications, browser)
		}
		for _, root := range roots[browser] {
			candidates = append(candidates, Installation{Browser: browser, Name: browserNames[browser], Platform: cfg.Platform, Root: root, Executable: exe, LaunchVerified: launchVerified})
		}
	}
	return candidates
}

func discoverBundle(applications []string, browser string) (string, bool) {
	bundle := map[string]string{"chrome": "Google Chrome.app", "chromium": "Chromium.app", "edge": "Microsoft Edge.app", "brave": "Brave Browser.app", "arc": "Arc.app", "vivaldi": "Vivaldi.app", "opera": "Opera.app", "firefox": "Firefox.app", "safari": "Safari.app"}[browser]
	for _, root := range applications {
		contents := filepath.Join(root, bundle, "Contents")
		plist := filepath.Join(contents, "Info.plist")
		if !regularFile(plist) {
			continue
		}
		// 固定系统程序读取安装元数据；不运行浏览器，不接触用户数据。
		raw, err := exec.Command("/usr/bin/plutil", "-extract", "CFBundleExecutable", "raw", "-o", "-", plist).Output()
		if err != nil {
			continue
		}
		name := strings.TrimSpace(string(raw))
		if name == "" || name != filepath.Base(name) {
			continue
		}
		exe := filepath.Join(contents, "MacOS", name)
		if regularFile(exe) {
			verified := false
			if browser == "chrome" && name == "Google Chrome" {
				identity, err := exec.Command("/usr/bin/plutil", "-extract", "CFBundleIdentifier", "raw", "-o", "-", plist).Output()
				verified = err == nil && strings.TrimSpace(string(identity)) == "com.google.Chrome"
			}
			return exe, verified
		}
	}
	return "", false
}
