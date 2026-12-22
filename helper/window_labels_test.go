package browsersession

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestWindowDistinguishesSameNamesAndSameBasenames(t *testing.T) {
	session := NewSession(context.Background(), time.Now())
	defer session.Close()
	profiles := []Profile{{ID: strings.Repeat("a", 64), InstallationID: strings.Repeat("1", 64), Browser: "firefox", Name: "Same", ProfileDir: "/synthetic/one/default", CanImport: true}, {ID: strings.Repeat("b", 64), InstallationID: strings.Repeat("1", 64), Browser: "firefox", Name: "Same", ProfileDir: "/synthetic/two/default", CanImport: true}}
	browsers := []Browser{{Installation: Installation{Browser: "firefox", Name: "Firefox", Root: "/synthetic/one/firefox"}, Profiles: profiles}, {Installation: Installation{Browser: "firefox", Name: "Firefox", Root: "/synthetic/two/firefox"}}}
	selected := make(chan Profile, 1)
	picker, err := NewPicker(session, browsers, "en", PickerActions{Open: func(Profile) error { t.Fatal("unverified launch"); return nil }, Import: func(_ context.Context, profile Profile) (Result, error) {
		selected <- profile
		return Success("SAPISID=synthetic", profile.Browser, profile.ID)
	}})
	if err != nil {
		t.Fatal(err)
	}
	tester := ui.NewTester(picker.View, 560, 440)
	if err := tester.Click("Browser"); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"Firefox — one/firefox", "Firefox — two/firefox"} {
		if !tester.HasText(label) {
			t.Fatalf("browser roots indistinguishable: %q", tester.Texts())
		}
	}
	tester.Key(0, ui.KeyHome)
	tester.Key(0, ui.KeyEnter)
	for _, label := range []string{"one/default", "two/default"} {
		if !tester.HasText(label) {
			t.Fatalf("same-name same-basename profiles indistinguishable: %q", tester.Texts())
		}
	}
	if err := tester.Click("Same — /synthetic/two/default"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("Import and remember"); err != nil {
		t.Fatal(err)
	}
	picker.WaitForWork()
	tester.Frame()
	if profile := <-selected; profile.ID != strings.Repeat("b", 64) {
		t.Fatal("visible second profile choice reached wrong import source")
	}
}
