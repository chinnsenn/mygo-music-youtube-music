package browsersession

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

type launchFixtureReady struct {
	PID        int
	StdoutPipe bool
	StderrPipe bool
}

func TestLaunchBrowserSurvivesHelperExit(t *testing.T) {
	root := t.TempDir()
	fixtureFile(t, filepath.Join(root, "cookies.sqlite"), "synthetic stat-only store")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	helper := exec.CommandContext(ctx, os.Args[0])
	helper.Env = append(os.Environ(), "BROWSER_SESSION_LAUNCH_LIFECYCLE=helper", "BROWSER_SESSION_LAUNCH_ROOT="+root)
	defer func() {
		raw, err := os.ReadFile(filepath.Join(root, "ready.json"))
		if err != nil {
			return
		}
		var ready launchFixtureReady
		if json.Unmarshal(raw, &ready) != nil || ready.PID <= 0 {
			return
		}
		// PID 来自此测试启动的显式子进程；不查找/终止用户浏览器。
		if browser, err := os.FindProcess(ready.PID); err == nil {
			_ = browser.Kill()
		}
	}()
	if output, err := helper.CombinedOutput(); err != nil {
		t.Fatalf("synthetic helper exit: %v %q", err, output)
	}
	raw, err := os.ReadFile(filepath.Join(root, "ready.json"))
	if err != nil {
		t.Fatal(err)
	}
	var ready launchFixtureReady
	if err := json.Unmarshal(raw, &ready); err != nil {
		t.Fatal(err)
	}
	if helper.ProcessState == nil || !helper.ProcessState.Success() {
		t.Fatal("helper did not finish before browser work")
	}
	if ready.StdoutPipe || ready.StderrPipe {
		t.Fatal("browser retains helper-owned output pipes after helper exit")
	}
	fixtureFile(t, filepath.Join(root, "write-after-exit"), "go")
	completed, err := waitLaunchFixtureFile(ctx, filepath.Join(root, "survived"))
	if err != nil || string(completed) != "stdout and stderr written after helper exit" {
		t.Fatalf("browser did not survive: %q %v", completed, err)
	}
	fixtureFile(t, filepath.Join(root, "stop"), "stop")
	if _, err := waitLaunchFixtureFile(ctx, filepath.Join(root, "stopped")); err != nil {
		t.Fatal(err)
	}
}

// runLaunchLifecycleFixture 只由测试 TestMain 的显式环境分支调用。
func runLaunchLifecycleFixture(mode string) int {
	root := os.Getenv("BROWSER_SESSION_LAUNCH_ROOT")
	if root == "" || !filepath.IsAbs(root) {
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if mode == "helper" {
		if err := os.Setenv("BROWSER_SESSION_LAUNCH_LIFECYCLE", "browser"); err != nil {
			return 3
		}
		profile := Profile{Browser: "firefox", Platform: "darwin", ProfileDir: root, UserDataDir: root, StorePath: filepath.Join(root, "cookies.sqlite"), Executable: os.Args[0], CanLaunchSelectedProfile: true}
		if err := LaunchProfile(profile); err != nil {
			return 4
		}
		if _, err := waitLaunchFixtureFile(ctx, filepath.Join(root, "ready.json")); err != nil {
			return 5
		}
		return 0
	}
	if mode != "browser" || len(os.Args) != 4 || os.Args[1] != "--profile" || os.Args[2] != root || os.Args[3] != "https://music.youtube.com/" {
		return 6
	}
	stdout, err := os.Stdout.Stat()
	if err != nil {
		return 7
	}
	stderr, err := os.Stderr.Stat()
	if err != nil {
		return 8
	}
	ready := launchFixtureReady{PID: os.Getpid(), StdoutPipe: stdout.Mode()&os.ModeNamedPipe != 0, StderrPipe: stderr.Mode()&os.ModeNamedPipe != 0}
	raw, err := json.Marshal(ready)
	if err != nil || writeLaunchFixtureFile(filepath.Join(root, "ready.json"), raw) != nil {
		return 9
	}
	if _, err := waitLaunchFixtureFile(ctx, filepath.Join(root, "write-after-exit")); err != nil {
		return 10
	}
	if _, err := io.WriteString(os.Stdout, "synthetic browser stdout after helper exit\n"); err != nil {
		return 11
	}
	if _, err := io.WriteString(os.Stderr, "synthetic browser stderr after helper exit\n"); err != nil {
		return 12
	}
	if err := writeLaunchFixtureFile(filepath.Join(root, "survived"), []byte("stdout and stderr written after helper exit")); err != nil {
		return 13
	}
	if _, err := waitLaunchFixtureFile(ctx, filepath.Join(root, "stop")); err != nil {
		return 14
	}
	if err := writeLaunchFixtureFile(filepath.Join(root, "stopped"), []byte(strconv.Itoa(os.Getpid()))); err != nil {
		return 15
	}
	return 0
}

func writeLaunchFixtureFile(path string, content []byte) error {
	if err := os.WriteFile(path+".part", content, 0600); err != nil {
		return err
	}
	return os.Rename(path+".part", path)
}

func waitLaunchFixtureFile(ctx context.Context, path string) ([]byte, error) {
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		raw, err := os.ReadFile(path)
		if err == nil {
			return raw, nil
		}
		if !os.IsNotExist(err) {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}
