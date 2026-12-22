package browsersession

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func selectedRuntimeResult(t *testing.T, ctx context.Context, started time.Time, request string, discover func() ([]Browser, error), present func(*Picker) error) (int, map[string]any) {
	t.Helper()
	var output bytes.Buffer
	exit := runRequest(ctx, started, io.NopCloser(strings.NewReader(request+"\n")), &output, discover, present)
	decoder := json.NewDecoder(&output)
	var result map[string]any
	if err := decoder.Decode(&result); err != nil || result["protocol"] != float64(2) {
		t.Fatalf("protocol2 runtime result: %+v %v", result, err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		t.Fatalf("extra terminal result: %v", err)
	}
	return exit, result
}

func TestRuntimeSelectedImportsExactSourceWithoutPicker(t *testing.T) {
	first := firefoxCookieFixture(t, t.TempDir())
	selected := firefoxCookieFixture(t, t.TempDir())
	db, err := sql.Open("sqlite", selected.StorePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE moz_cookies SET value='remembered-signing' WHERE name='SAPISID'`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	beforeFirst, beforeSelected := fileDigest(t, first.StorePath), fileDigest(t, selected.StorePath)
	request := `{"protocol":2,"operation":"importSelected","language":"en","browser":"firefox","profile":"` + selected.ID + `"}`
	exit, result := selectedRuntimeResult(t, context.Background(), time.Now(), request, func() ([]Browser, error) {
		return []Browser{{Installation: Installation{Browser: "firefox"}, Profiles: []Profile{first, selected}}}, nil
	}, func(*Picker) error {
		t.Fatal("automatic selected import presented a Picker")
		return nil
	})
	if exit != 0 || result["status"] != "ok" || result["browser"] != "firefox" || result["profile"] != selected.ID || result["cookie"] != "SID=synthetic-sid; SAPISID=remembered-signing" {
		t.Fatalf("wrong remembered source result: exit=%d result=%+v", exit, result)
	}
	if beforeFirst != fileDigest(t, first.StorePath) || beforeSelected != fileDigest(t, selected.StorePath) {
		t.Fatal("selected import changed a source database")
	}
}

func TestRuntimeSelectedUnavailableNeverFallsBack(t *testing.T) {
	profile := firefoxCookieFixture(t, t.TempDir())
	db, err := sql.Open("sqlite", profile.StorePath)
	if err != nil {
		t.Fatal(err)
	}
	// Any fallback into this valid source would fail value Scan rather than
	// return profileUnavailable. No real source or permission tool is involved.
	if _, err := db.Exec(`UPDATE moz_cookies SET value=NULL WHERE name='SAPISID'`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, browser, id string
		profiles          []Profile
	}{
		{"missing", "firefox", strings.Repeat("b", 64), []Profile{profile}},
		{"duplicate", "firefox", profile.ID, []Profile{profile, profile}},
		{"other_brand", "chrome", profile.ID, []Profile{profile}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := `{"protocol":2,"operation":"importSelected","language":"zh-CN","browser":"` + tc.browser + `","profile":"` + tc.id + `"}`
			exit, result := selectedRuntimeResult(t, context.Background(), time.Now(), request, func() ([]Browser, error) {
				return []Browser{{Installation: Installation{Browser: "firefox"}, Profiles: tc.profiles}}, nil
			}, func(*Picker) error {
				t.Fatal("unavailable remembered source presented a Picker")
				return nil
			})
			if exit != 1 || result["status"] != "error" || result["code"] != "profileUnavailable" {
				t.Fatalf("source changed or unavailable misclassified: exit=%d result=%+v", exit, result)
			}
			if _, leaked := result["cookie"]; leaked {
				t.Fatal("unavailable source returned credentials")
			}
		})
	}
}

func TestRuntimeSelectedCancellationAndDeadlineDoNotRead(t *testing.T) {
	for _, expired := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		started, code := time.Now(), "inputClosed"
		if expired {
			started, code = started.Add(-RequestTimeout-time.Second), "timeout"
		} else {
			cancel()
		}
		request := `{"protocol":2,"operation":"importSelected","language":"en","browser":"chrome","profile":"` + strings.Repeat("a", 64) + `"}`
		exit, result := selectedRuntimeResult(t, ctx, started, request, func() ([]Browser, error) {
			t.Fatal("cancelled selected request performed discovery or cookie reads")
			return nil, nil
		}, func(*Picker) error {
			t.Fatal("cancelled selected request presented a Picker")
			return nil
		})
		cancel()
		if exit != 1 || result["code"] != code {
			t.Fatalf("cancel/deadline: exit=%d result=%+v want=%s", exit, result, code)
		}
	}
}

func TestRuntimeRememberedSignInPreselection(t *testing.T) {
	first := firefoxCookieFixture(t, t.TempDir())
	remembered := firefoxCookieFixture(t, t.TempDir())
	request := `{"protocol":2,"operation":"signIn","language":"en","browser":"firefox","profile":"` + remembered.ID + `"}`
	exit, result := selectedRuntimeResult(t, context.Background(), time.Now(), request, func() ([]Browser, error) {
		return []Browser{{Installation: Installation{Browser: "firefox", Name: "Firefox"}, Profiles: []Profile{first, remembered}}}, nil
	}, func(picker *Picker) error {
		tester := ui.NewTester(picker.View, 560, 440)
		picker.WaitForWork()
		tester.Frame()
		select {
		case <-picker.Results():
			t.Fatal("remembered preselection imported without explicit click")
		default:
		}
		button, ok := tester.AccessByRole(ui.RoleButton, "Import and remember")
		if !ok || button.Disabled {
			t.Fatal("remembered source was not preselected for explicit import")
		}
		if err := tester.Click("Import and remember"); err != nil {
			return err
		}
		picker.WaitForWork()
		tester.Frame()
		return nil
	})
	if exit != 0 || result["status"] != "ok" || result["profile"] != remembered.ID {
		t.Fatalf("manual remembered selection: exit=%d result=%+v", exit, result)
	}
}

func TestRuntimeRememberedMissingPreselectionRemainsManual(t *testing.T) {
	profile := firefoxCookieFixture(t, t.TempDir())
	request := `{"protocol":2,"operation":"signIn","language":"en","browser":"firefox","profile":"` + strings.Repeat("b", 64) + `"}`
	exit, result := selectedRuntimeResult(t, context.Background(), time.Now(), request, func() ([]Browser, error) {
		return []Browser{{Installation: Installation{Browser: "firefox", Name: "Firefox"}, Profiles: []Profile{profile}}}, nil
	}, func(picker *Picker) error {
		tester := ui.NewTester(picker.View, 560, 440)
		if !tester.HasText("The remembered profile is unavailable. Select a profile to import and remember.") {
			t.Fatal("missing remembered source was not explained in the manual Picker")
		}
		button, ok := tester.AccessByRole(ui.RoleButton, "Import and remember")
		if !ok || !button.Disabled {
			t.Fatal("missing preselection silently selected another source")
		}
		return tester.Click("Cancel")
	})
	if exit != 0 || result["status"] != "cancelled" {
		t.Fatalf("manual cancellation: exit=%d result=%+v", exit, result)
	}
}
