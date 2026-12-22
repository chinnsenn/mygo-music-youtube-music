//go:build !darwin || ios

package sweetcookie

import "context"

func readSafari(context.Context, string) ([]Cookie, error) {
	return nil, &Error{Code: "unsupportedPlatform"}
}
