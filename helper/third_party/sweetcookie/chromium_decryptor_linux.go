//go:build linux && !android

package sweetcookie

import (
	"context"
	"strings"
	"time"
)

func supportedEncryptedPrefix(value []byte) bool { return hasChromiumVersionPrefix(value) }

func newChromiumDecryptor(ctx context.Context, vendor chromiumVendor, _ string, timeout time.Duration) (chromiumDecryptFunc, error) {
	var protectedKey []byte
	basicKey := chromiumDeriveAESCBCKey("peanuts", chromiumAESCBCIterationsLinux)
	return func(encrypted []byte) ([]byte, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !supportedEncryptedPrefix(encrypted) {
			return nil, &Error{Code: "unsupportedEncryption"}
		}
		key := basicKey
		if string(encrypted[:3]) == "v11" {
			if protectedKey == nil {
				readCtx, cancel := context.WithTimeout(ctx, timeout)
				password, err := linuxSafeStoragePassword(readCtx, vendor)
				cancel()
				if err != nil {
					return nil, err
				}
				password = strings.TrimSpace(password)
				if password == "" {
					return nil, &Error{Code: "cookieUnavailable"}
				}
				protectedKey = chromiumDeriveAESCBCKey(password, chromiumAESCBCIterationsLinux)
			}
			key = protectedKey
		}
		plain, err := chromiumDecryptAESCBC(encrypted, key)
		if err != nil {
			return nil, &Error{Code: "cookieUnavailable"}
		}
		return plain, nil
	}, nil
}
