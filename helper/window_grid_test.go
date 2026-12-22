package browsersession

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWindowGridResponsiveKeyboardAndExplicitRead(t *testing.T) {
	reads := 0
	p, tt := pickerFixture(t, func(context.Context, Profile) (Result, error) {
		reads++
		return Result{}, nil
	})
	first, ok := tt.AccessByRole(ui.RoleRadio, "Same — /fixture/Default")
	if !ok || first.Checked {
		t.Fatal("first profile must be an unselected radio")
	}
	second, ok := tt.AccessByRole(ui.RoleRadio, "Same — /fixture/Profile 1")
	if !ok || second.Checked || first.Bounds.Y != second.Bounds.Y || first.Bounds.X >= second.Bounds.X {
		t.Fatal("profiles are not reachable as two peer grid columns")
	}
	if b, ok := tt.AccessByRole(ui.RoleButton, "Import and remember"); !ok || !b.Disabled {
		t.Fatal("unselected grid enabled import")
	}
	if err := tt.Click(first.Name); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnd)
	tt.Key(0, ui.KeyEnter)
	if current, ok := tt.AccessByRole(ui.RoleRadio, second.Name); !ok || !current.Checked || !current.Focused {
		t.Fatal("End did not focus/select the second profile")
	}
	if reads != 0 {
		t.Fatal("radio selection or Enter read credentials")
	}
	tt.SetSize(340, 340)
	first, _ = tt.AccessByRole(ui.RoleRadio, first.Name)
	second, _ = tt.AccessByRole(ui.RoleRadio, second.Name)
	if first.Bounds.X != second.Bounds.X || first.Bounds.Y >= second.Bounds.Y {
		t.Fatal("narrow window did not stack profile cards")
	}
	tt.Key(0, ui.KeyHome)
	tt.Key(0, ui.KeyEnd)
	if current, ok := tt.AccessByRole(ui.RoleRadio, second.Name); !ok || current.Offscreen || !current.Checked {
		t.Fatal("keyboard choice did not reveal the narrow-window card")
	}
	for _, label := range []string{"Cancel", "Import and remember"} {
		button, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok || button.Offscreen || button.Bounds.X < 0 || button.Bounds.Y+button.Bounds.H > 340 {
			t.Fatalf("narrow window clipped %s", label)
		}
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if result := <-p.Results(); result.Status() != "cancelled" || reads != 0 {
		t.Fatal("cancelled grid imported credentials")
	}
}
