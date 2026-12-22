//go:build !windows

package sweetcookie

import (
	"context"
	"os"
	"os/exec"
	"reflect"
	"testing"
)

func TestLinuxSecretLookupUsesOriginalAndNativeSchema(t *testing.T) {
	cases := []struct {
		browser Browser
		desktop string
		want    [][]string
	}{
		{BrowserChrome, "GNOME", [][]string{{"secret-tool", "lookup", "application", "chrome"}}},
		{BrowserChromium, "GNOME", [][]string{{"secret-tool", "lookup", "application", "chromium"}}},
		{BrowserBrave, "GNOME", [][]string{{"secret-tool", "lookup", "service", "Brave Safe Storage", "username", "Brave"}}},
		{BrowserChrome, "KDE", [][]string{{"dbus-send", "--session", "--print-reply=literal", "--dest=org.kde.kwalletd6", "/modules/kwalletd6", "org.kde.KWallet.networkWallet"}, {"kwallet-query", "--read-password", "Chrome Safe Storage", "--folder", "Chrome Keys", "synthetic-wallet"}}},
	}
	for _, c := range cases {
		t.Run(string(c.browser)+c.desktop, func(t *testing.T) {
			t.Setenv("XDG_CURRENT_DESKTOP", c.desktop)
			t.Setenv("KDE_FULL_SESSION", "")
			t.Setenv("KDE_SESSION_VERSION", "6")
			old := execCommandContext
			t.Cleanup(func() { execCommandContext = old })
			var got [][]string
			execCommandContext = func(ctx context.Context, name string, args ...string) *exec.Cmd {
				got = append(got, append([]string{name}, args...))
				reply := "synthetic-key"
				if name == "dbus-send" {
					reply = "synthetic-wallet"
				}
				command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestLookupReplyFixture$")
				command.Env = append(os.Environ(), "SWEETCOOKIE_LOOKUP_REPLY="+reply)
				return command
			}
			password, err := linuxSafeStoragePassword(context.Background(), chromiumVendorForBrowser(c.browser))
			if err != nil || password != "synthetic-key" || !reflect.DeepEqual(got, c.want) {
				t.Fatalf("lookup schema/arguments: %v %v", got, err)
			}
		})
	}
}
func TestLookupReplyFixture(t *testing.T) {
	reply := os.Getenv("SWEETCOOKIE_LOOKUP_REPLY")
	if reply == "" {
		t.Skip("explicit synthetic lookup process")
	}
	_, _ = os.Stdout.WriteString(reply + "\n")
	os.Exit(0)
}
