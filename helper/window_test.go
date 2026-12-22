package browsersession

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func pickerFixture(t *testing.T, importer func(context.Context, Profile) (Result, error)) (*Picker, *ui.Tester) {
	t.Helper()
	s := NewSession(context.Background(), time.Now())
	t.Cleanup(s.Close)
	browsers := []Browser{
		{Installation: Installation{Browser: "chrome", Name: "Chrome"}, Profiles: []Profile{
			{ID: strings.Repeat("a", 64), InstallationID: strings.Repeat("1", 64), Browser: "chrome", Name: "Same", ProfileDir: "/fixture/Default", CanImport: true, LaunchReason: "Selected profile launch is unverified."},
			{ID: strings.Repeat("b", 64), InstallationID: strings.Repeat("1", 64), Browser: "chrome", Name: "Same", ProfileDir: "/fixture/Profile 1", CanImport: true, LaunchReason: "Selected profile launch is unverified."},
		}},
		{Installation: Installation{Browser: "firefox", Name: "Firefox"}, Profiles: []Profile{{ID: strings.Repeat("c", 64), InstallationID: strings.Repeat("2", 64), Browser: "firefox", Name: "Same", ProfileDir: "/fixture/firefox", CanImport: true, LaunchReason: "Selected profile launch is unverified."}}},
	}
	p, err := NewPicker(s, browsers, "en", PickerActions{Open: func(Profile) error { t.Error("unverified browser launched"); return nil }, Import: importer})
	if err != nil {
		t.Fatal(err)
	}
	return p, ui.NewTester(p.View, 560, 440)
}

func choosePickerProfile(t *testing.T, tt *ui.Tester, index int) {
	t.Helper()
	first, ok := tt.AccessByRole(ui.RoleRadio, "")
	if !ok {
		t.Fatal("profile grid has no keyboard-selectable radio")
	}
	if err := tt.Click(first.Name); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyHome)
	for range index {
		tt.Key(0, ui.KeyDown)
	}
	tt.Key(0, ui.KeySpace)
}

func TestWindowExplicitChoiceAndImport(t *testing.T) {
	calls := make(chan Profile, 1)
	finished := make(chan struct{})
	p, tt := pickerFixture(t, func(ctx context.Context, profile Profile) (Result, error) {
		calls <- profile
		defer close(finished)
		return Success("SID=synthetic", profile.Browser, profile.ID)
	})
	select {
	case <-calls:
		t.Fatal("enumeration imported without click")
	default:
	}
	if err := tt.Click("Browser"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyHome)
	tt.Key(0, ui.KeyEnter)
	choosePickerProfile(t, tt, 1)
	button, ok := tt.AccessByRole(ui.RoleButton, "Open in browser")
	if !ok || !button.Disabled {
		t.Fatal("unverified open button enabled")
	}
	if err := tt.Click("Import and remember"); err != nil {
		t.Fatal(err)
	}
	selected := <-calls
	if selected.ID != strings.Repeat("b", 64) {
		t.Fatal("same-named profile selection confused")
	}
	<-finished
	// 后台完成只在下一帧应用；不 sleep，不在后台修改 UI 状态。
	p.WaitForWork()
	tt.Frame()
	select {
	case r := <-p.Results():
		if r.Status() != "ok" {
			t.Fatalf("import status %q", r.Status())
		}
	default:
		t.Fatal("missing import result")
	}
}

func TestWindowCancellationDiscardsLateResult(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	p, tt := pickerFixture(t, func(ctx context.Context, profile Profile) (Result, error) {
		close(started)
		<-release
		return Success("SID=synthetic", profile.Browser, profile.ID)
	})
	choosePickerProfile(t, tt, 0)
	if err := tt.Click("Import and remember"); err != nil {
		t.Fatal(err)
	}
	<-started
	if b, ok := tt.AccessByRole(ui.RoleButton, "Import and remember"); !ok || !b.Disabled {
		t.Fatal("duplicate import was not disabled")
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if r := <-p.Results(); r.Status() != "cancelled" {
		t.Fatal("cancel became success")
	}
	close(release)
	p.WaitForWork()
	tt.Frame()
	select {
	case <-p.Results():
		t.Fatal("late import produced another result")
	default:
	}
}

func TestWindowEscapePopupAndSafeFailure(t *testing.T) {
	p, tt := pickerFixture(t, func(context.Context, Profile) (Result, error) {
		return Result{}, errors.New("secret Cookie=must-not-appear")
	})
	if err := tt.Click("Browser"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	select {
	case <-p.Results():
		t.Fatal("popup Escape cancelled whole window")
	default:
	}
	choosePickerProfile(t, tt, 0)
	if err := tt.Click("Import and remember"); err != nil {
		t.Fatal(err)
	}
	p.WaitForWork()
	tt.Frame()
	r := <-p.Results()
	if r.Status() != "error" || strings.Contains(strings.Join(tt.Texts(), " "), "must-not-appear") {
		t.Fatal("unsafe error or missing failure")
	}
}

func TestWindowExpiredRequestDoesNotRead(t *testing.T) {
	s := NewSession(context.Background(), time.Now().Add(-241*time.Second))
	defer s.Close()
	p, err := NewPicker(s, nil, "en", PickerActions{Open: func(Profile) error { return nil }, Import: func(context.Context, Profile) (Result, error) { t.Fatal("expired import"); return Result{}, nil }})
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(p.View, 560, 440)
	if r := <-p.Results(); r.Status() != "error" {
		t.Fatal("timeout reported as cancellation")
	}
	if b, ok := tt.AccessByRole(ui.RoleButton, "Import and remember"); !ok || !b.Disabled {
		t.Fatal("expired controls active")
	}
}
