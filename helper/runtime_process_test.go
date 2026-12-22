package browsersession

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestHelperProcessProtocolWithRealReader(t *testing.T) {
	for _, mode := range []string{"success", "cancelled", "error", "invalidInput", "timeout", "abnormal"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			profile := firefoxCookieFixture(t, root)
			if mode == "error" {
				if err := os.WriteFile(profile.StorePath, []byte("synthetic invalid SQLite"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, os.Args[0])
			command.Env = append(os.Environ(), "BROWSER_SESSION_PROTOCOL_FIXTURE="+mode, "BROWSER_SESSION_PROTOCOL_ROOT="+root)
			request := "{\"protocol\":2,\"operation\":\"signIn\",\"language\":\"zh-CN\"}\n"
			if mode == "invalidInput" {
				request = "{bad JSON}\n"
			}
			command.Stdin = strings.NewReader(request)
			var stderr bytes.Buffer
			command.Stderr = &stderr
			output, err := command.Output()
			if mode == "abnormal" {
				if err == nil || len(output) != 0 {
					t.Fatal("abnormal exit became protocol success")
				}
				return
			}
			wantStatus, wantCode := "ok", ""
			switch mode {
			case "cancelled":
				wantStatus = "cancelled"
			case "error":
				wantStatus, wantCode = "error", "databaseUnreadable"
			case "invalidInput":
				wantStatus, wantCode = "error", "invalidRequest"
			case "timeout":
				wantStatus, wantCode = "error", "timeout"
			}
			if wantStatus == "error" {
				if err == nil || command.ProcessState.ExitCode() != 1 {
					t.Fatalf("error exit: %v", err)
				}
			} else if err != nil {
				t.Fatalf("helper exit: %v %s", err, stderr.String())
			}
			decoder := json.NewDecoder(bytes.NewReader(output))
			var result map[string]any
			if decoder.Decode(&result) != nil || result["protocol"] != float64(2) || result["status"] != wantStatus || strings.Count(string(output), "\n") != 1 {
				t.Fatalf("single result: %s", output)
			}
			var extra any
			if err := decoder.Decode(&extra); err != io.EOF {
				t.Fatal("result has trailing output")
			}
			if wantStatus == "ok" {
				if result["cookie"] != "SID=synthetic-sid; SAPISID=synthetic-sapisid" {
					t.Fatalf("real DB was not read: %+v", result)
				}
			} else if _, present := result["cookie"]; present {
				t.Fatal("non-success leaked cookie")
			}
			if wantCode != "" && result["code"] != wantCode {
				t.Fatalf("error distinction: %+v", result)
			}
			if strings.Contains(stderr.String(), "synthetic-sid") || strings.Contains(stderr.String(), root) {
				t.Fatal("process diagnostics leaked session or path")
			}
		})
	}
}

func TestHelperProcessKillDoesNotEmitCancelled(t *testing.T) {
	root := t.TempDir()
	firefoxCookieFixture(t, root)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, os.Args[0])
	command.Env = append(os.Environ(), "BROWSER_SESSION_PROTOCOL_FIXTURE=wait", "BROWSER_SESSION_PROTOCOL_ROOT="+root)
	command.Stdin = strings.NewReader("{\"protocol\":2,\"operation\":\"signIn\",\"language\":\"en\"}\n")
	var output bytes.Buffer
	command.Stdout = &output
	stderr, err := command.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(stderr).ReadString('\n'); err != nil || line != "fixtureReady\n" {
		_ = command.Process.Kill()
		_ = command.Wait()
		t.Fatalf("fixture readiness: %q %v", line, err)
	}
	if err := command.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := command.Wait(); err == nil || output.Len() != 0 {
		t.Fatal("kill was incorrectly reported as cancelled")
	}
}

// 同一生产 runRequest、Picker.View、ImportSession；只有测试来源/操作由此 test-only 分支提供。
func runProtocolFixture(mode, root string) int {
	if mode == "abnormal" {
		return 23
	}
	started := time.Now()
	if mode == "timeout" {
		started = started.Add(-RequestTimeout + 80*time.Millisecond)
	}
	return runRequest(context.Background(), started, os.Stdin, os.Stdout, func() ([]Browser, error) {
		installation := Installation{Browser: "firefox", Name: "Synthetic Firefox", Platform: "darwin", Root: root, Executable: filepath.Join(root, "fixture-browser")}
		profiles, err := DiscoverProfiles(installation)
		return []Browser{{Installation: installation, Profiles: profiles}}, err
	}, func(picker *Picker) error {
		tester := ui.NewTester(picker.View, 560, 440)
		if mode == "wait" || mode == "timeout" {
			if mode == "wait" {
				_, _ = io.WriteString(os.Stderr, "fixtureReady\n")
			}
			<-picker.ctx.Done()
			tester.Frame()
			return nil
		}
		if mode == "cancelled" {
			return tester.Click("取消")
		}
		profile, ok := tester.AccessByRole(ui.RoleRadio, "")
		if !ok {
			return io.ErrUnexpectedEOF
		}
		if err := tester.Click(profile.Name); err != nil {
			return err
		}
		tester.Key(0, ui.KeyHome)
		tester.Key(0, ui.KeySpace)
		if err := tester.Click("导入并记住"); err != nil {
			return err
		}
		picker.WaitForWork()
		tester.Frame()
		return nil
	})
}
