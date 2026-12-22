package browsersession

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/steipete/sweetcookie"
)

var youtubeCookieNames = []string{"SID", "HSID", "SSID", "APISID", "SAPISID", "LOGIN_INFO", "__Secure-1PSID", "__Secure-3PSID", "__Secure-1PAPISID", "__Secure-3PAPISID", "__Secure-1PSIDTS", "__Secure-3PSIDTS"}

func ImportSession(ctx context.Context, profile Profile) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, readFailure(err)
	}
	if !profile.CanImport || !validProfileID(profile.ID) || !knownBrowser(profile.Browser) || !filepath.IsAbs(profile.StorePath) || !within(profile.ProfileDir, profile.StorePath) {
		return Result{}, &ProtocolError{Code: "databaseUnreadable"}
	}
	installation := stableID(profile.Browser, identityPath(profile.UserDataDir, profile.Platform), identityPath(profile.Executable, profile.Platform))
	if profile.ID != stableID(installation, identityPath(profile.ProfileDir, profile.Platform), identityPath(profile.StorePath, profile.Platform)) {
		return Result{}, &ProtocolError{Code: "databaseUnreadable"}
	}
	browser := sweetcookie.Browser(profile.Browser)
	result, err := sweetcookie.Get(ctx, sweetcookie.Options{URL: SignInURL, Names: youtubeCookieNames, Browsers: []sweetcookie.Browser{browser}, Profiles: map[sweetcookie.Browser]string{browser: profile.StorePath}, UserDataDir: profile.UserDataDir, Mode: sweetcookie.ModeFirst, Timeout: 60 * time.Second})
	if err != nil {
		return Result{}, readFailure(err)
	}
	if len(result.Warnings) != 0 {
		return Result{}, &ProtocolError{Code: "cookieUnavailable"}
	}
	values := map[string]string{}
	for _, cookie := range result.Cookies {
		if cookie.Source.Browser != browser || cookie.Source.StorePath != profile.StorePath || cookie.Container.ID != 0 {
			return Result{}, &ProtocolError{Code: "ambiguousCookies"}
		}
		if cookie.Expires != nil && !cookie.Expires.After(time.Now()) {
			continue
		}
		if old, ok := values[cookie.Name]; ok && old != cookie.Value {
			return Result{}, &ProtocolError{Code: "ambiguousCookies"}
		}
		values[cookie.Name] = cookie.Value
	}
	var header strings.Builder
	for _, name := range youtubeCookieNames {
		value := values[name]
		if value == "" {
			continue
		}
		if header.Len() > 0 {
			header.WriteString("; ")
		}
		header.WriteString(name)
		header.WriteByte('=')
		header.WriteString(value)
	}
	if values["SAPISID"] == "" && values["__Secure-3PAPISID"] == "" {
		return Result{}, &ProtocolError{Code: "cookieUnavailable"}
	}
	return Success(header.String(), profile.Browser, profile.ID)
}

func readFailure(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return &ProtocolError{Code: "timeout"}
	}
	if errors.Is(err, context.Canceled) {
		return &ProtocolError{Code: "inputClosed"}
	}
	var fault *sweetcookie.Error
	if errors.As(err, &fault) {
		return &ProtocolError{Code: fault.Code}
	}
	return &ProtocolError{Code: "databaseUnreadable"}
}
