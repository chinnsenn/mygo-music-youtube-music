package browsersession

import (
	"path/filepath"
	"testing"
)

func TestBrowserKnownMacExecutableOffersSelectedProfileLaunch(t *testing.T) {
	root := t.TempDir()
	exe := fixtureFile(t, filepath.Join(root, "Applications", "Google Chrome.app", "Contents", "MacOS", "Google Chrome"), "synthetic executable metadata")
	fixtureFile(t, filepath.Join(root, "User Data", "Default", "Cookies"), "synthetic stat-only store")
	installation := Installation{Browser: "chrome", Platform: "darwin", Root: filepath.Join(root, "User Data"), Executable: exe}
	profiles, err := DiscoverProfiles(installation)
	if err != nil || len(profiles) != 1 || profiles[0].CanLaunchSelectedProfile {
		t.Fatal("a fake executable inherited verification just from its name")
	}
	installation.LaunchVerified = true
	profiles, err = DiscoverProfiles(installation)
	if err != nil || len(profiles) != 1 || !profiles[0].CanLaunchSelectedProfile {
		t.Fatalf("documented executable cannot launch selected profile: %+v %v", profiles, err)
	}
	command, err := PlanLaunch(profiles[0])
	if err != nil || len(command.Args) != 3 || command.Args[1] != "--profile-directory=Default" {
		t.Fatalf("selected-profile command: %+v %v", command, err)
	}
}
