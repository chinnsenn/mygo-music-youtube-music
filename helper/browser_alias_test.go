package browsersession

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestBrowserFirefoxPreservesSelectedAlias(t *testing.T) {
	root := t.TempDir()
	executable := fixtureFile(t, filepath.Join(root, "firefox-fixture"), "synthetic installation metadata")
	realProfile := filepath.Join(root, "Profiles", "real")
	fixtureFile(t, filepath.Join(realProfile, "cookies.sqlite"), "synthetic stat-only store")
	selectedProfile := filepath.Join(root, "Profiles", "chosen alias")
	if err := os.Symlink(realProfile, selectedProfile); err != nil {
		t.Fatal(err)
	}
	ini := filepath.Join(root, "profiles.ini")
	fixtureFile(t, ini, "[Profile0]\nName=Chosen\nIsRelative=1\nPath=Profiles/chosen alias\n")
	installation := Installation{Browser: "firefox", Platform: "darwin", Root: root, Executable: executable}
	profiles, err := DiscoverProfiles(installation)
	if err != nil || len(profiles) != 1 {
		t.Fatalf("alias discovery: %v %+v", err, profiles)
	}
	profile := profiles[0]
	if profile.ProfileDir != selectedProfile || profile.StorePath != filepath.Join(selectedProfile, "cookies.sqlite") {
		t.Fatalf("selected alias was replaced: profile=%q store=%q", profile.ProfileDir, profile.StorePath)
	}
	profile.CanLaunchSelectedProfile = true
	launch, err := PlanLaunch(profile)
	if err != nil || !reflect.DeepEqual(launch.Args, []string{"--profile", selectedProfile, "https://music.youtube.com/"}) {
		t.Fatalf("launch changed selected path: %+v %v", launch, err)
	}
	fixtureFile(t, ini, "[Profile0]\nName=Chosen\nIsRelative=1\nPath=Profiles/real\n")
	real, err := DiscoverProfiles(installation)
	if err != nil || len(real) != 1 || real[0].ID != profile.ID {
		t.Fatalf("alias and real path identities differ: %v %+v", err, real)
	}
}
