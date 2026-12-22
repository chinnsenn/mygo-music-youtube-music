package browsersession

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLaunchRequiresVerifiedSelectedProfile(t *testing.T) {
	root := t.TempDir()
	exe := fixtureFile(t, filepath.Join(root, "browser with space"), "fixture")
	fixtureFile(t, filepath.Join(root, "Profile 日本語", "Cookies"), "fixture")
	profiles, err := DiscoverProfiles(Installation{Browser: "chrome", Platform: "darwin", Root: root, Executable: exe})
	if err != nil || len(profiles) != 1 {
		t.Fatal("missing fixture profile")
	}
	p := profiles[0]
	if _, err := PlanLaunch(p); err == nil {
		t.Fatal("unverified launch enabled")
	}
	p.CanLaunchSelectedProfile = true
	plan, err := PlanLaunch(p)
	want := []string{"--user-data-dir=" + root, "--profile-directory=Profile 日本語", "https://music.youtube.com/"}
	if err != nil || plan.Executable != exe || !reflect.DeepEqual(plan.Args, want) {
		t.Fatalf("selected arguments: %+v %v", plan, err)
	}
	p.Browser = "firefox"
	plan, err = PlanLaunch(p)
	if err != nil || !reflect.DeepEqual(plan.Args, []string{"--profile", p.ProfileDir, "https://music.youtube.com/"}) {
		t.Fatalf("Firefox arguments: %+v %v", plan, err)
	}
	for _, browser := range []string{"arc", "opera", "safari"} {
		p.Browser = browser
		if _, err := PlanLaunch(p); err == nil {
			t.Fatal("unsupported profile launch allowed")
		}
	}
	p.Browser = "chrome"
	if err := os.Remove(p.StorePath); err != nil {
		t.Fatal(err)
	}
	if _, err := PlanLaunch(p); err == nil {
		t.Fatal("missing profile fell back")
	}
}

func TestLaunchFixtureArgumentsStayOutOfShell(t *testing.T) {
	if os.Getenv("BROWSER_SESSION_LAUNCH_FIXTURE") == "1" {
		t.Skip("parent only")
	}
	root := t.TempDir()
	profile := filepath.Join(root, "Profile 日本語 ; $(echo injected)")
	fixtureFile(t, filepath.Join(profile, "Cookies"), "fixture")
	p := Profile{Browser: "chrome", Platform: "darwin", ProfileDir: profile, UserDataDir: root, StorePath: filepath.Join(profile, "Cookies"), Executable: os.Args[0], CanLaunchSelectedProfile: true}
	plan, err := PlanLaunch(p)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(plan.Executable, append([]string{"-test.run=^TestLaunchProcessFixture$", "--"}, plan.Args...)...)
	cmd.Env = append(os.Environ(), "BROWSER_SESSION_LAUNCH_FIXTURE=1")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	want := "--user-data-dir=" + root + "\n--profile-directory=" + filepath.Base(profile) + "\nhttps://music.youtube.com/\n"
	if string(out) != want {
		t.Fatalf("arguments interpreted: %q", out)
	}
}

func TestLaunchProcessFixture(t *testing.T) {
	if os.Getenv("BROWSER_SESSION_LAUNCH_FIXTURE") != "1" {
		t.Skip("explicit process fixture")
	}
	for i, arg := range os.Args {
		if arg == "--" {
			w := bufio.NewWriter(os.Stdout)
			for _, arg := range os.Args[i+1:] {
				_, _ = w.WriteString(arg + "\n")
			}
			_ = w.Flush()
			os.Exit(0)
		}
	}
	os.Exit(2)
}

func TestLaunchRejectsMissingExecutable(t *testing.T) {
	// LaunchProfile 只能用于已验证来源；真实浏览器在此阶段不启动。
	root := t.TempDir()
	fixtureFile(t, filepath.Join(root, "Default", "Cookies"), "fixture")
	p := Profile{Browser: "chrome", ProfileDir: filepath.Join(root, "Default"), UserDataDir: root, StorePath: filepath.Join(root, "Default", "Cookies"), Executable: filepath.Join(root, "absent"), CanLaunchSelectedProfile: true}
	if err := LaunchProfile(p); err == nil {
		t.Fatal("missing executable accepted")
	}
}
