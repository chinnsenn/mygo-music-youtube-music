//go:build !windows

package sweetcookie

import (
	"context"
	"os"
	"strings"
)

// KWallet 参数沿用 v0.1.0；Secret Service 使用原 go-keyring 或已核实 Chromium schema。
func linuxSafeStoragePassword(ctx context.Context, vendor chromiumVendor) (string, error) {
	if strings.Contains(strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP")), "kde") || os.Getenv("KDE_FULL_SESSION") != "" {
		service, path := "org.kde.kwalletd", "/modules/kwalletd"
		switch os.Getenv("KDE_SESSION_VERSION") {
		case "6":
			service, path = "org.kde.kwalletd6", "/modules/kwalletd6"
		case "5":
			service, path = "org.kde.kwalletd5", "/modules/kwalletd5"
		}
		wallet, err := secretCommand(ctx, "dbus-send", "--session", "--print-reply=literal", "--dest="+service, path, "org.kde.KWallet.networkWallet")
		if err != nil {
			return "", err
		}
		wallet = strings.TrimSpace(strings.ReplaceAll(wallet, "\"", ""))
		if wallet == "" || strings.ContainsAny(wallet, "\x00\r\n") {
			return "", &Error{Code: "cookieUnavailable"}
		}
		password, err := secretCommand(ctx, "kwallet-query", "--read-password", vendor.safeStorageService, "--folder", vendor.safeStorageAccount+" Keys", wallet)
		return strings.TrimSpace(password), err
	}
	args := []string{"lookup", "service", vendor.safeStorageService, "username", vendor.safeStorageAccount}
	switch vendor.browser {
	case BrowserChrome:
		args = []string{"lookup", "application", "chrome"}
	case BrowserChromium:
		args = []string{"lookup", "application", "chromium"}
	}
	password, err := secretCommand(ctx, "secret-tool", args...)
	return strings.TrimSpace(password), err
}
