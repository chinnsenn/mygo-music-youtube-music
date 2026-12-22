//go:build darwin && !ios

package sweetcookie

import (
	"context"
	"strings"
	"time"
)

func supportedEncryptedPrefix(value []byte) bool { return hasChromiumVersionPrefix(value) }

func newChromiumDecryptor(ctx context.Context, vendor chromiumVendor, _ string, timeout time.Duration) (chromiumDecryptFunc, error) {
	readCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	password, err := secretCommand(readCtx, "/usr/bin/security", "find-generic-password", "-w", "-a", vendor.safeStorageAccount, "-s", vendor.safeStorageService)
	if err != nil {
		return nil, err
	}
	password = strings.TrimSpace(password)
	if password == "" {
		return nil, &Error{Code: "cookieUnavailable"}
	}
	key := chromiumDeriveAESCBCKey(password, chromiumAESCBCIterationsMacOS)
	return func(encrypted []byte) ([]byte, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		plain, err := chromiumDecryptAESCBC(encrypted, key)
		if err != nil {
			return nil, &Error{Code: "cookieUnavailable"}
		}
		return plain, nil
	}, nil
}
