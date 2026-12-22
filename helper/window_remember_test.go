package browsersession

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWindowRememberImportConsentInteraction(t *testing.T) {
	calls := make(chan Profile, 1)
	picker, tester := pickerFixture(t, func(_ context.Context, profile Profile) (Result, error) {
		calls <- profile
		return Success("SAPISID=synthetic-consent", profile.Browser, profile.ID)
	})
	if !tester.HasText("Import remembers this profile for automatic reads in future sessions. Cached email is not your YouTube Music identity.") {
		t.Fatal("automatic-read authorization is absent from the actual Picker surface")
	}
	button, ok := tester.AccessByRole(ui.RoleButton, "Import and remember")
	if !ok || !button.Disabled {
		t.Fatal("remembered import should require an explicit profile choice")
	}
	picker.WaitForWork()
	tester.Frame()
	select {
	case <-calls:
		t.Fatal("rendering authorization text read credentials")
	default:
	}
	choosePickerProfile(t, tester, 1)
	if err := tester.Click("Import and remember"); err != nil {
		t.Fatal(err)
	}
	picker.WaitForWork()
	tester.Frame()
	profile := <-calls
	result := <-picker.Results()
	if result.Status() != "ok" || result.profile != profile.ID || result.cookie != "SAPISID=synthetic-consent" {
		t.Fatalf("explicit consent committed a different source: %+v", result)
	}
}
