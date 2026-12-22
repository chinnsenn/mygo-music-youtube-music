package browsersession

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func writeGridAvatar(t *testing.T, path string, width, height int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			picture.SetRGBA(x, y, color.RGBA{R: 210, G: 60, B: 90, A: 255})
		}
	}
	if err := png.Encode(f, picture); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestWindowGridCachedIdentityAndAvatarIsolation(t *testing.T) {
	for _, mode := range []string{"cache", "missing", "corrupt", "oversize", "escapedSymlink", "profileEscapedSymlink", "wrongFormat"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "Profile 1")
			avatar := filepath.Join(dir, "Google Profile Picture.png")
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			profile := Profile{ID: strings.Repeat("a", 64), InstallationID: strings.Repeat("1", 64), Browser: "chrome", Name: "Cached Person", UserDataDir: root, ProfileDir: dir, AvatarPath: avatar, Email: "cache-person@example.invalid", CanImport: true}
			switch mode {
			case "cache":
				writeGridAvatar(t, avatar, 32, 32)
			case "missing":
				profile.Email, profile.AvatarPath = "", ""
			case "corrupt":
				if err := os.WriteFile(avatar, []byte("invalid image"), 0600); err != nil {
					t.Fatal(err)
				}
			case "oversize":
				writeGridAvatar(t, avatar, 1025, 2)
			case "escapedSymlink":
				outside := filepath.Join(t.TempDir(), "outside.png")
				writeGridAvatar(t, outside, 32, 32)
				if err := os.Symlink(outside, avatar); err != nil {
					t.Fatal(err)
				}
			case "profileEscapedSymlink":
				outside := t.TempDir()
				writeGridAvatar(t, filepath.Join(outside, "Google Profile Picture.png"), 32, 32)
				if err := os.Remove(dir); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, dir); err != nil {
					t.Fatal(err)
				}
			case "wrongFormat":
				// 有效 GIF 不能冒充 metadata 契约固定 PNG 缓存。
				if err := os.WriteFile(avatar, []byte("GIF89a\x01\x00\x01\x00\x80\x00\x00\x00\x00\x00\xff\xff\xff,\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02D\x01\x00;"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			session := NewSession(context.Background(), time.Now())
			defer session.Close()
			picker, err := NewPicker(session, []Browser{{Installation: Installation{Browser: "chrome", Root: root}, Profiles: []Profile{profile}}}, "en", PickerActions{Open: func(Profile) error { t.Fatal("identity launched browser"); return nil }, Import: func(context.Context, Profile) (Result, error) { t.Fatal("identity imported"); return Result{}, nil }})
			if err != nil {
				t.Fatal(err)
			}
			tester := ui.NewTester(picker.View, 560, 400)
			wantEmail := profile.Email
			if wantEmail == "" {
				wantEmail = "Email not provided"
			}
			if !tester.HasText(wantEmail) {
				t.Fatal("cached email/missing state not rendered")
			}
			choice, ok := tester.AccessByRole(ui.RoleRadio, profile.Name+" — "+profile.ProfileDir)
			if !ok {
				t.Fatal("identity card not accessible")
			}
			pixels := tester.Image()
			cachedPixels := false
			for y := int(choice.Bounds.Y); y < int(choice.Bounds.Y+choice.Bounds.H); y++ {
				for x := int(choice.Bounds.X); x < int(choice.Bounds.X+choice.Bounds.W); x++ {
					r, g, b, _ := pixels.At(x, y).RGBA()
					if r>>8 == 210 && g>>8 == 60 && b>>8 == 90 {
						cachedPixels = true
					}
				}
			}
			_, hasInitial := tester.Find("Generic profile avatar")
			if mode == "cache" {
				if !cachedPixels || hasInitial {
					t.Fatal("valid cached PNG replaced by generic avatar")
				}
			} else if cachedPixels || !hasInitial {
				t.Fatal("missing/invalid/unconfined cache must use generic avatar")
			}
		})
	}
}

func TestWindowGridLongIdentityDetailsWithoutActions(t *testing.T) {
	root := "/synthetic/" + strings.Repeat("shared-long-parent/", 10)
	paths := []string{root + "one/default", root + "two/default"}
	email := strings.Repeat("long-address", 12) + "@example.invalid"
	profiles := []Profile{
		{ID: strings.Repeat("a", 64), InstallationID: strings.Repeat("1", 64), Browser: "chrome", Name: "Same", ProfileDir: paths[0], Email: email, CanImport: true},
		{ID: strings.Repeat("b", 64), InstallationID: strings.Repeat("1", 64), Browser: "chrome", Name: "Same", ProfileDir: paths[1], CanImport: true},
	}
	session := NewSession(context.Background(), time.Now())
	defer session.Close()
	picker, err := NewPicker(session, []Browser{{Installation: Installation{Browser: "chrome", Root: root}, Profiles: profiles}}, "en", PickerActions{Open: func(Profile) error { t.Fatal("details launched browser"); return nil }, Import: func(context.Context, Profile) (Result, error) {
		t.Fatal("details read credentials")
		return Result{}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	tester := ui.NewTester(picker.View, 560, 400)
	for _, source := range []string{"one/default", "two/default"} {
		if rect, ok := tester.Find(source); !ok || rect.X < 0 || rect.X+rect.W > 560 {
			t.Fatalf("source not visibly distinguishable: %s", source)
		}
	}
	choice, ok := tester.AccessByRole(ui.RoleRadio, "Same — "+paths[0])
	if !ok || choice.Description != email {
		t.Fatal("full email unavailable to keyboard/assistive technology")
	}
	if err := tester.Click(choice.Name); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("Source details"); err != nil {
		t.Fatal(err)
	}
	if !tester.HasText(root) || !tester.HasText(paths[0]) {
		t.Fatal("details lost canonical paths")
	}
	if err := tester.Click("Source details"); err != nil {
		t.Fatal(err)
	}
	tester.SetPreferences(ui.Preferences{TextScale: 1.5})
	tester.SetSize(340, 400)
	for _, name := range []string{"Cancel", "Import and remember"} {
		button, ok := tester.AccessByRole(ui.RoleButton, name)
		if !ok || button.Offscreen || button.Bounds.Y+button.Bounds.H > 400 || button.Bounds.X+button.Bounds.W > 340 {
			t.Fatalf("large text clipped %s", name)
		}
	}
	if err := tester.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if result := <-picker.Results(); result.Status() != "cancelled" {
		t.Fatal("details changed session outcome")
	}
}
