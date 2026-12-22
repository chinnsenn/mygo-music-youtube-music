package browsersession

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixtureFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestBrowserMetadataProfilesAreIsolated(t *testing.T) {
	root := t.TempDir()
	exe := fixtureFile(t, filepath.Join(root, "browser"), "synthetic executable metadata")
	profile := filepath.Join(root, "data", "Profile 1")
	fixtureFile(t, filepath.Join(profile, "Network", "Cookies"), "not a database; must not be opened")
	fixtureFile(t, filepath.Join(root, "data", "Default", "Cookies"), "not a database")
	fixtureFile(t, filepath.Join(root, "data", "Profile 2", "Cookies"), "not a database")
	fixtureFile(t, filepath.Join(root, "data", "Local State"), `{"profile":{"last_used":"Profile 1","info_cache":{"Default":{"name":"Same"},"Profile 1":{"name":"Same"},"../escape":{"name":"Evil"}}}}`)
	install := Installation{Browser: "chrome", Name: "Chrome", Platform: "darwin", Root: filepath.Join(root, "data"), Executable: exe}
	profiles, err := DiscoverProfiles(install)
	if err != nil || len(profiles) != 3 {
		t.Fatalf("discover: %v %+v", err, profiles)
	}
	if profiles[0].ProfileDir != profile || !strings.HasSuffix(profiles[0].StorePath, "Network/Cookies") {
		t.Fatal("last used or network priority lost")
	}
	ids := map[string]bool{}
	for _, p := range profiles {
		if !validProfileID(p.ID) || ids[p.ID] || !p.CanImport {
			t.Fatal("ambiguous identity or missing import candidate")
		}
		ids[p.ID] = true
	}
	install.Browser = "brave"
	other, err := DiscoverProfiles(install)
	if err != nil || other[0].ID == profiles[0].ID {
		t.Fatal("browser identity collision")
	}
	install.Browser = "chrome"
	again, err := DiscoverProfiles(install)
	if err != nil || again[0].ID != profiles[0].ID {
		t.Fatal("identity changed between scans")
	}
}

func TestBrowserFirefoxINIAndOperaRoot(t *testing.T) {
	root := t.TempDir()
	exe := fixtureFile(t, filepath.Join(root, "exe"), "synthetic")
	ff := filepath.Join(root, "firefox")
	outside := filepath.Join(root, "absolute", "same")
	fixtureFile(t, filepath.Join(ff, "Profiles", "same", "cookies.sqlite"), "unreadable as sqlite")
	fixtureFile(t, filepath.Join(outside, "cookies.sqlite"), "unreadable as sqlite")
	fixtureFile(t, filepath.Join(ff, "profiles.ini"), "[Profile0]\nName=Same\nIsRelative=1\nPath=Profiles/same\nDefault=1\n[Profile1]\nName=Same\nIsRelative=0\nPath="+outside+"\n[Profile2]\nName=Escape\nIsRelative=1\nPath=../../absolute/same\n")
	profiles, err := DiscoverProfiles(Installation{Browser: "firefox", Platform: "darwin", Root: ff, Executable: exe})
	if err != nil || len(profiles) != 2 || profiles[0].ID == profiles[1].ID {
		t.Fatalf("INI isolation: %v %+v", err, profiles)
	}
	opera := filepath.Join(root, "opera")
	fixtureFile(t, filepath.Join(opera, "Cookies"), "not SQLite")
	profiles, err = DiscoverProfiles(Installation{Browser: "opera", Platform: "windows", Root: opera, Executable: exe})
	if err != nil || len(profiles) != 1 || profiles[0].ProfileDir != opera || profiles[0].CanLaunchSelectedProfile || profiles[0].LaunchReason == "" {
		t.Fatalf("Opera root profile: %v %+v", err, profiles)
	}
}

func TestBrowserCandidatesAndInstallationGate(t *testing.T) {
	home := t.TempDir()
	exe := fixtureFile(t, filepath.Join(home, "synthetic-chrome"), "not a browser")
	fixtureFile(t, filepath.Join(home, ".config", "google-chrome", "Default", "Cookies"), "not SQLite")
	cfg := DiscoveryConfig{Platform: "linux", Home: home, Executables: map[string]string{"chrome": exe}}
	browsers, err := DiscoverBrowsers(cfg)
	if err != nil || len(browsers) != 1 || browsers[0].Installation.Browser != "chrome" || len(browsers[0].Profiles) != 1 {
		t.Fatalf("installation gate: %v %+v", err, browsers)
	}
	delete(cfg.Executables, "chrome")
	browsers, err = DiscoverBrowsers(cfg)
	if err != nil || len(browsers) != 0 {
		t.Fatal("uninstalled browser listed")
	}
	for _, platform := range []string{"darwin", "linux", "windows"} {
		cfg.Platform = platform
		cfg.ConfigHome = filepath.Join(home, "config")
		cfg.LocalAppData = filepath.Join(home, "local")
		cfg.AppData = filepath.Join(home, "roaming")
		seen := map[string]bool{}
		for _, install := range BrowserCandidates(cfg) {
			seen[install.Browser] = true
		}
		for _, browser := range []string{"chrome", "chromium", "edge", "brave", "vivaldi", "opera", "firefox"} {
			if !seen[browser] {
				t.Fatalf("%s missing %s", platform, browser)
			}
		}
		if platform == "linux" && seen["arc"] || platform != "darwin" && seen["safari"] {
			t.Fatal("unsupported platform candidate")
		}
	}
}

func TestBrowserMissingProfilesAndSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	exe := fixtureFile(t, filepath.Join(root, "exe"), "synthetic")
	data := filepath.Join(root, "data")
	if err := os.Mkdir(data, 0700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "outside")
	fixtureFile(t, filepath.Join(outside, "Cookies"), "synthetic")
	if err := os.Symlink(outside, filepath.Join(data, "Profile 1")); err != nil {
		t.Fatal(err)
	}
	profiles, err := DiscoverProfiles(Installation{Browser: "chrome", Platform: "darwin", Root: data, Executable: exe})
	if err != nil || len(profiles) != 0 {
		t.Fatalf("followed unlisted profile symlink: %+v %v", profiles, err)
	}
}
