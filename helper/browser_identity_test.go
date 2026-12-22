package browsersession

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixtureProfilePNG(t *testing.T, path string, pixel color.RGBA) {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, 2, 2))
	picture.SetRGBA(0, 0, pixel)
	var data bytes.Buffer
	if err := png.Encode(&data, picture); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestBrowserCachedIdentityBindsToProfile(t *testing.T) {
	for _, browser := range []string{"chrome", "chromium", "edge", "brave", "arc", "vivaldi", "opera"} {
		t.Run(browser, func(t *testing.T) {
			root := t.TempDir()
			exe := fixtureFile(t, filepath.Join(root, "browser"), "synthetic executable")
			ids := map[string]bool{}
			for _, source := range []string{"one", "two"} {
				data := filepath.Join(root, source, "data")
				for _, dir := range []string{"Default", "Profile 1"} {
					profileDir := filepath.Join(data, dir)
					fixtureFile(t, filepath.Join(profileDir, "Cookies"), "not SQLite; discovery must not read credentials")
					fixtureFile(t, filepath.Join(profileDir, "Preferences"), "invalid account/token metadata; must not be read")
					fixtureProfilePNG(t, filepath.Join(profileDir, "Google Profile Picture.png"), color.RGBA{R: 255, A: 255})
				}
				localState := filepath.Join(data, "Local State")
				fixtureFile(t, localState, `{"profile":{"last_used":"Profile 1","info_cache":{"Default":{"name":"Same"},"Profile 1":{"name":"Same"}}}}`)
				install := Installation{Browser: browser, Platform: "darwin", Root: data, Executable: exe}
				before, err := DiscoverProfiles(install)
				if err != nil || len(before) != 2 {
					t.Fatalf("baseline discovery: %v %+v", err, before)
				}
				fixtureFile(t, localState, `{"profile":{"last_used":"Profile 1","info_cache":{"Default":{"name":"Same","gaia_name":"Not the profile name","user_name":"shared@example.invalid","gaia_picture_file_name":"Google Profile Picture.png"},"Profile 1":{"name":"Same","user_name":"work@example.invalid","gaia_picture_file_name":"Google Profile Picture.png"}}}}`)
				profiles, err := DiscoverProfiles(install)
				if err != nil || len(profiles) != 2 {
					t.Fatalf("identity discovery: %v %+v", err, profiles)
				}
				for i, profile := range profiles {
					wantEmail := "shared@example.invalid"
					if filepath.Base(profile.ProfileDir) == "Profile 1" {
						wantEmail = "work@example.invalid"
					}
					if profile.Name != "Same" || profile.Email != wantEmail || profile.AvatarPath != filepath.Join(profile.ProfileDir, "Google Profile Picture.png") {
						t.Fatalf("cache bound to wrong profile: %+v", profile)
					}
					if profile.ID != before[i].ID || profile.InstallationID != before[i].InstallationID || profile.StorePath != before[i].StorePath || profile.UserDataDir != before[i].UserDataDir || profile.LastUsed != before[i].LastUsed || profile.CanImport != before[i].CanImport {
						t.Fatal("presentation metadata changed canonical discovery")
					}
					if ids[profile.ID] {
						t.Fatal("same name/email/basename merged source identities")
					}
					ids[profile.ID] = true
					encoded, err := json.Marshal(profile)
					if err != nil {
						t.Fatal(err)
					}
					if bytes.Contains(encoded, []byte(wantEmail)) || bytes.Contains(encoded, []byte("Google Profile Picture.png")) {
						t.Fatal("presentation identity leaked into JSON serialization")
					}
				}
			}
		})
	}
}

func TestBrowserCachedAvatarRejectsUntrustedPaths(t *testing.T) {
	for _, scenario := range []string{"absentMetadata", "missingFile", "parent", "absolute", "sibling", "subdirectory", "windowsPath", "url", "nul", "unknownName", "directory", "outsideSymlink", "siblingSymlink", "internalSymlink"} {
		t.Run(scenario, func(t *testing.T) {
			root := t.TempDir()
			exe := fixtureFile(t, filepath.Join(root, "browser"), "synthetic executable")
			data := filepath.Join(root, "data")
			profileDir := filepath.Join(data, "Default")
			fixtureFile(t, filepath.Join(profileDir, "Cookies"), "not SQLite")
			picture := filepath.Join(profileDir, "Google Profile Picture.png")
			filename := "Google Profile Picture.png"
			if scenario != "missingFile" && scenario != "directory" && !strings.HasSuffix(scenario, "Symlink") {
				fixtureProfilePNG(t, picture, color.RGBA{G: 255, A: 255})
			}
			switch scenario {
			case "absentMetadata":
				filename = ""
			case "parent":
				filename = "../Google Profile Picture.png"
				fixtureProfilePNG(t, filepath.Join(data, "Google Profile Picture.png"), color.RGBA{B: 255, A: 255})
			case "absolute":
				filename = picture
			case "sibling":
				filename = "../Profile 1/Google Profile Picture.png"
				target := fixtureFile(t, filepath.Join(data, "Profile 1", "Google Profile Picture.png"), "synthetic")
				fixtureProfilePNG(t, target, color.RGBA{B: 255, A: 255})
			case "subdirectory":
				filename = "images/Google Profile Picture.png"
				target := fixtureFile(t, filepath.Join(profileDir, filename), "synthetic")
				fixtureProfilePNG(t, target, color.RGBA{B: 255, A: 255})
			case "windowsPath":
				filename = `..\Profile 1\Google Profile Picture.png`
			case "url":
				filename = "https://example.invalid/avatar.png"
			case "nul":
				filename = "Google Profile Picture.png\x00"
			case "unknownName":
				filename = "avatar.png"
				fixtureProfilePNG(t, filepath.Join(profileDir, filename), color.RGBA{B: 255, A: 255})
			case "directory":
				if err := os.Mkdir(picture, 0700); err != nil {
					t.Fatal(err)
				}
			case "outsideSymlink", "siblingSymlink", "internalSymlink":
				target := filepath.Join(root, "outside.png")
				if scenario == "siblingSymlink" {
					target = fixtureFile(t, filepath.Join(data, "Profile 1", "cached.png"), "synthetic")
				} else if scenario == "internalSymlink" {
					target = filepath.Join(profileDir, "cached.png")
				}
				fixtureProfilePNG(t, target, color.RGBA{R: 255, A: 255})
				if err := os.Symlink(target, picture); err != nil {
					t.Fatal(err)
				}
			}
			cache := map[string]any{"name": "Existing", "user_name": "cached@example.invalid", "gaia_picture_file_name": filename}
			state, err := json.Marshal(map[string]any{"profile": map[string]any{"info_cache": map[string]any{"Default": cache}}})
			if err != nil {
				t.Fatal(err)
			}
			fixtureFile(t, filepath.Join(data, "Local State"), string(state))
			profiles, err := DiscoverProfiles(Installation{Browser: "chrome", Platform: "darwin", Root: data, Executable: exe})
			if err != nil || len(profiles) != 1 {
				t.Fatalf("invalid avatar removed import candidate: %v %+v", err, profiles)
			}
			if profile := profiles[0]; profile.AvatarPath != "" || profile.Email != "cached@example.invalid" || profile.Name != "Existing" || !profile.CanImport {
				t.Fatalf("unsafe avatar or lost profile metadata: %+v", profile)
			}
		})
	}
}

func TestBrowserCachedIdentityMissingFieldsStayEmpty(t *testing.T) {
	for _, cache := range []string{`{"name":"Personal"}`, `{"name":"Personal","user_name":"","gaia_picture_file_name":""}`, `{"name":"Personal","user_name":123,"gaia_picture_file_name":false}`} {
		t.Run(cache, func(t *testing.T) {
			root := t.TempDir()
			exe := fixtureFile(t, filepath.Join(root, "browser"), "synthetic executable")
			profileDir := filepath.Join(root, "data", "Default")
			fixtureFile(t, filepath.Join(profileDir, "Cookies"), "not SQLite")
			fixtureFile(t, filepath.Join(profileDir, "Preferences"), `{"account_info":[{"email":"must-not-use@example.invalid"}]}`)
			fixtureProfilePNG(t, filepath.Join(profileDir, "Google Profile Picture.png"), color.RGBA{R: 255, A: 255})
			fixtureFile(t, filepath.Join(root, "data", "Local State"), `{"profile":{"info_cache":{"Default":`+cache+`}}}`)
			profiles, err := DiscoverProfiles(Installation{Browser: "chrome", Platform: "darwin", Root: filepath.Join(root, "data"), Executable: exe})
			if err != nil || len(profiles) != 1 {
				t.Fatalf("missing identity discovery: %v %+v", err, profiles)
			}
			if profile := profiles[0]; profile.Email != "" || profile.AvatarPath != "" || profile.Name != "Personal" {
				t.Fatalf("invented identity without cache: %+v", profile)
			}
		})
	}
}

func TestBrowserFirefoxSafariDoNotInventGoogleIdentity(t *testing.T) {
	for _, browser := range []string{"firefox", "safari"} {
		t.Run(browser, func(t *testing.T) {
			root := t.TempDir()
			exe := fixtureFile(t, filepath.Join(root, "browser"), "synthetic executable")
			data := filepath.Join(root, "data")
			profileDir := filepath.Join(data, "Default")
			fixtureFile(t, filepath.Join(profileDir, "cookies.sqlite"), "not SQLite")
			fixtureFile(t, filepath.Join(data, "profiles.ini"), "[Profile0]\nName=Personal\nIsRelative=1\nPath=Default\n")
			fixtureFile(t, filepath.Join(data, "Local State"), `{"profile":{"info_cache":{"Default":{"user_name":"not-google@example.invalid","gaia_picture_file_name":"Google Profile Picture.png"}}}}`)
			fixtureProfilePNG(t, filepath.Join(profileDir, "Google Profile Picture.png"), color.RGBA{R: 255, A: 255})
			install := Installation{Browser: browser, Platform: "darwin", Root: data, Executable: exe}
			if browser == "safari" {
				install.Root = fixtureFile(t, filepath.Join(profileDir, "Cookies.binarycookies"), "synthetic Safari store")
			}
			profiles, err := DiscoverProfiles(install)
			if err != nil || len(profiles) != 1 {
				t.Fatalf("non-Chromium discovery: %v %+v", err, profiles)
			}
			if profile := profiles[0]; profile.Email != "" || profile.AvatarPath != "" {
				t.Fatalf("non-Google account presented as Google: %+v", profile)
			}
		})
	}
}
