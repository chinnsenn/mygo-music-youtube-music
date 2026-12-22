package browsersession

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"gopkg.in/ini.v1"
)

type Installation struct {
	Browser        string
	Name           string
	Platform       string
	Root           string
	Executable     string
	LaunchVerified bool
}

type Profile struct {
	ID                       string
	InstallationID           string
	Browser                  string
	Name                     string
	Email                    string `json:"-"`
	AvatarPath               string `json:"-"`
	ProfileDir               string
	UserDataDir              string
	StorePath                string
	Executable               string
	Platform                 string
	CanImport                bool
	CanLaunchSelectedProfile bool
	LaunchReason             string
	LastUsed                 bool
}

type Browser struct {
	Installation Installation
	Profiles     []Profile
	Note         string
}

type DiscoveryConfig struct {
	Platform                  string
	Home                      string
	ConfigHome                string
	LocalAppData              string
	AppData                   string
	Applications              []string
	Executables               map[string]string
	ArcInstallationUnreadable bool
}

var browserNames = map[string]string{
	"chrome": "Chrome", "chromium": "Chromium", "edge": "Edge", "brave": "Brave",
	"arc": "Arc", "vivaldi": "Vivaldi", "opera": "Opera", "firefox": "Firefox", "safari": "Safari",
}

func DiscoverBrowsers(cfg DiscoveryConfig) ([]Browser, error) {
	if cfg.Platform != "darwin" && cfg.Platform != "linux" && cfg.Platform != "windows" {
		return nil, &ProtocolError{Code: "unsupportedPlatform"}
	}
	var result []Browser
	for _, install := range BrowserCandidates(cfg) {
		if install.Browser == "arc" && cfg.ArcInstallationUnreadable && install.Executable == "" {
			result = append(result, Browser{Installation: install, Note: "installationUnreadable"})
			continue
		}
		if install.Executable == "" || !regularFile(install.Executable) {
			continue
		}
		profiles, err := DiscoverProfiles(install)
		browser := Browser{Installation: install, Profiles: profiles}
		if err != nil {
			browser.Note = "metadataUnreadable"
		} else if len(profiles) == 0 {
			browser.Note = "noProfiles"
		}
		result = append(result, browser)
	}
	return result, nil
}

func DiscoverProfiles(install Installation) ([]Profile, error) {
	if !knownBrowser(install.Browser) {
		return nil, errors.New("unknown browser")
	}
	if !regularFile(install.Executable) {
		return nil, errors.New("browser installation unavailable")
	}
	root, err := filepath.EvalSymlinks(install.Root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.New("browser metadata is unreadable")
	}
	root, err = filepath.Abs(install.Root)
	if err != nil {
		return nil, errors.New("browser metadata path is invalid")
	}
	install.Root = root
	var profiles []Profile
	switch install.Browser {
	case "firefox":
		profiles, err = firefoxProfiles(install)
	case "safari":
		if install.Platform != "darwin" {
			return nil, &ProtocolError{Code: "unsupportedPlatform"}
		}
		if regularFile(root) {
			profiles = []Profile{newProfile(install, filepath.Dir(root), root, "Safari default store (named profiles unverified)", false)}
		}
	default:
		profiles = chromiumProfiles(install)
	}
	sort.Slice(profiles, func(i, j int) bool {
		if profiles[i].LastUsed != profiles[j].LastUsed {
			return profiles[i].LastUsed
		}
		if profiles[i].Name != profiles[j].Name {
			return profiles[i].Name < profiles[j].Name
		}
		return profiles[i].ID < profiles[j].ID
	})
	return profiles, err
}

func chromiumProfiles(install Installation) []Profile {
	var state struct {
		Profile struct {
			LastUsed  string `json:"last_used"`
			InfoCache map[string]struct {
				Name                string          `json:"name"`
				UserName            json.RawMessage `json:"user_name"`
				GAIAPictureFileName json.RawMessage `json:"gaia_picture_file_name"`
			} `json:"info_cache"`
		} `json:"profile"`
	}
	if raw, err := readMetadata(filepath.Join(install.Root, "Local State")); err == nil {
		_ = json.Unmarshal(raw, &state)
	}
	entries, err := os.ReadDir(install.Root)
	if err != nil {
		return nil
	}
	var profiles []Profile
	if install.Browser == "opera" {
		if store := chromiumStore(install.Root); store != "" {
			profiles = append(profiles, newProfile(install, install.Root, store, "Opera default store", true))
		}
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join(install.Root, entry.Name())
		store := chromiumStore(dir)
		if store == "" || !within(install.Root, store) {
			continue
		}
		cache := state.Profile.InfoCache[entry.Name()]
		name := cache.Name
		if name == "" {
			name = entry.Name()
		}
		profile := newProfile(install, dir, store, name, state.Profile.LastUsed == entry.Name())
		var pictureFileName string
		_ = json.Unmarshal(cache.UserName, &profile.Email)
		_ = json.Unmarshal(cache.GAIAPictureFileName, &pictureFileName)
		profile.AvatarPath = profileAvatarPath(install.Root, dir, pictureFileName)
		profiles = append(profiles, profile)
	}
	return profiles
}

func firefoxProfiles(install Installation) ([]Profile, error) {
	raw, err := readMetadata(filepath.Join(install.Root, "profiles.ini"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.New("browser profile metadata is unreadable")
	}
	cfg, err := ini.Load(raw)
	if err != nil {
		return nil, errors.New("browser profile metadata is invalid")
	}
	var profiles []Profile
	seen := map[string]bool{}
	for _, section := range cfg.Sections() {
		if !strings.HasPrefix(section.Name(), "Profile") {
			continue
		}
		path := filepath.FromSlash(section.Key("Path").String())
		if path == "" {
			continue
		}
		if section.Key("IsRelative").String() == "1" {
			if filepath.IsAbs(path) {
				continue
			}
			path = filepath.Join(install.Root, path)
			if !within(install.Root, path) {
				continue
			}
		} else if !filepath.IsAbs(path) {
			continue
		}
		if _, err := filepath.EvalSymlinks(path); err != nil {
			continue
		}
		store := filepath.Join(path, "cookies.sqlite")
		if !regularFile(store) {
			continue
		}
		name := section.Key("Name").String()
		if name == "" {
			name = filepath.Base(path)
		}
		p := newProfile(install, path, store, name, section.Key("Default").String() == "1")
		if !seen[p.ID] {
			profiles = append(profiles, p)
			seen[p.ID] = true
		}
	}
	return profiles, nil
}

func newProfile(install Installation, dir, store, name string, last bool) Profile {
	installationID := stableID(install.Browser, identityPath(install.Root, install.Platform), identityPath(install.Executable, install.Platform))
	reason := "Opening this browser's selected profile has not been verified. Open it manually, then import."
	if install.Browser == "safari" {
		reason = "Safari external links may open another profile. Open the intended profile manually."
	}
	return Profile{ID: stableID(installationID, identityPath(dir, install.Platform), identityPath(store, install.Platform)), InstallationID: installationID, Browser: install.Browser, Name: name, ProfileDir: dir, UserDataDir: install.Root, StorePath: store, Executable: install.Executable, Platform: install.Platform, CanImport: true, CanLaunchSelectedProfile: install.LaunchVerified, LaunchReason: reason, LastUsed: last}
}

func identityPath(path, platform string) string {
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		path = resolved
	}
	path = filepath.Clean(path)
	if platform == "windows" {
		path = strings.ToLower(path)
	}
	return path
}

func stableID(parts ...string) string {
	h := sha256.New()
	for _, part := range parts {
		if runtime.GOOS == "windows" {
			part = strings.ToLower(part)
		}
		_, _ = io.WriteString(h, part)
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}
func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
func within(root, path string) bool {
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(root, resolved)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
func chromiumStore(dir string) string {
	for _, path := range []string{filepath.Join(dir, "Network", "Cookies"), filepath.Join(dir, "Cookies")} {
		if regularFile(path) {
			return path
		}
	}
	return ""
}
func readMetadata(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const max = 16 << 20
	raw, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > max {
		return nil, errors.New("metadata exceeds limit")
	}
	return raw, nil
}
