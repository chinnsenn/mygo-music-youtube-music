//go:build (!darwin && !linux && !windows) || ios || android

package sweetcookie

import (
	"context"
	"time"
)

func supportedEncryptedPrefix([]byte) bool { return false }
func newChromiumDecryptor(context.Context, chromiumVendor, string, time.Duration) (chromiumDecryptFunc, error) {
	return nil, &Error{Code: "unsupportedPlatform"}
}
