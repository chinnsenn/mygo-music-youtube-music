package browsersession

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBrowserArcManifestUsesInstalledExecutableMetadata(t *testing.T) {
	root := t.TempDir()
	exe := fixtureFile(t, filepath.Join(root, "bin", "actual-app.exe"), "synthetic package executable metadata")
	manifest := `<Package xmlns="http://schemas.microsoft.com/appx/manifest/foundation/windows10"><Applications><Application Id="App" Executable="bin\actual-app.exe" /></Applications></Package>`
	got, err := arcManifestExecutable(root, strings.NewReader(manifest))
	if err != nil || got != exe {
		t.Fatalf("installed manifest executable: %q %v", got, err)
	}
	for _, value := range []string{`..\outside.exe`, `C:\outside.exe`, `/outside.exe`, `bin\missing.exe`} {
		manifest = `<Package><Applications><Application Executable="` + value + `"/></Applications></Package>`
		if _, err := arcManifestExecutable(root, strings.NewReader(manifest)); err == nil {
			t.Fatalf("unsafe or missing installed executable accepted: %q", value)
		}
	}
}
func TestBrowserArcManifestRejectsSymlinkOutsidePackage(t *testing.T) {
	root := t.TempDir()
	outside := fixtureFile(t, filepath.Join(t.TempDir(), "outside.exe"), "synthetic")
	if err := os.Symlink(outside, filepath.Join(root, "escape.exe")); err != nil {
		t.Fatal(err)
	}
	if _, err := arcManifestExecutable(root, strings.NewReader(`<Package><Applications><Application Executable="escape.exe"/></Applications></Package>`)); err == nil {
		t.Fatal("package executable escaped root")
	}
}
