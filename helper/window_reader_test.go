package browsersession

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestWindowImportsRealSyntheticFirefoxStore(t *testing.T) {
	profile := firefoxCookieFixture(t, t.TempDir())
	session := NewSession(context.Background(), time.Now())
	defer session.Close()
	picker, err := NewPicker(session, []Browser{{Installation: Installation{Browser: "firefox", Name: "Synthetic Firefox"}, Profiles: []Profile{profile}}}, "en", PickerActions{Open: LaunchProfile, Import: ImportSession})
	if err != nil {
		t.Fatal(err)
	}
	tester := ui.NewTester(picker.View, 560, 440)
	choosePickerProfile(t, tester, 0)
	if err := tester.Click("Import and remember"); err != nil {
		t.Fatal(err)
	}
	picker.WaitForWork()
	tester.Frame()
	result := <-picker.Results()
	if result.Status() != "ok" || result.cookie != "SID=synthetic-sid; SAPISID=synthetic-sapisid" {
		t.Fatalf("real reader view result: %q %q", result.Status(), result.cookie)
	}
}
