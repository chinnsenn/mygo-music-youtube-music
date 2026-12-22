package sweetcookie

import (
	"context"
	"path/filepath"
	"strings"
	"time"
)

const TargetURL = "https://music.youtube.com/"

var youtubeNames = []string{"SID", "HSID", "SSID", "APISID", "SAPISID", "LOGIN_INFO", "__Secure-1PSID", "__Secure-3PSID", "__Secure-1PAPISID", "__Secure-3PAPISID", "__Secure-1PSIDTS", "__Secure-3PSIDTS"}

type Error struct{ Code string }

func (e *Error) Error() string { return "sweetcookie: " + e.Code }

// 本地适配仅服务固定站点、固定白名单、唯一明确 DB；无跨来源或全站导出模式。
func Get(ctx context.Context, opts Options) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if opts.URL != TargetURL || len(opts.Browsers) != 1 || len(opts.Profiles) != 1 || len(opts.Origins) != 0 || opts.AllowAllHosts || opts.IncludeExpired || opts.Debug || len(opts.Inline.JSON) != 0 || opts.Inline.Base64 != "" || opts.Inline.File != "" {
		return Result{}, &Error{Code: "invalidRequest"}
	}
	if len(opts.Names) != len(youtubeNames) {
		return Result{}, &Error{Code: "invalidRequest"}
	}
	seen := map[string]bool{}
	for _, name := range opts.Names {
		if !allowedName(name) || seen[name] {
			return Result{}, &Error{Code: "invalidRequest"}
		}
		seen[name] = true
	}
	browser := opts.Browsers[0]
	path := opts.Profiles[browser]
	if !filepath.IsAbs(path) {
		return Result{}, &Error{Code: "invalidRequest"}
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 60 * time.Second
	}
	var cookies []Cookie
	var err error
	switch browser {
	case BrowserFirefox:
		cookies, err = readFirefox(ctx, path)
	case BrowserSafari:
		cookies, err = readSafari(ctx, path)
	case BrowserChrome, BrowserChromium, BrowserEdge, BrowserBrave, BrowserArc, BrowserVivaldi, BrowserOpera:
		cookies, err = readChromium(ctx, browser, path, opts)
	default:
		err = &Error{Code: "unsupportedPlatform"}
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if err != nil {
		return Result{}, err
	}
	return Result{Cookies: cookies}, nil
}

func allowedName(name string) bool {
	for _, allowed := range youtubeNames {
		if name == allowed {
			return true
		}
	}
	return false
}
func allowedMetadata(name, host, path string, expiry *time.Time, now time.Time) bool {
	if !allowedName(name) || (expiry != nil && !expiry.After(now)) {
		return false
	}
	if path != "" && path != "/" {
		return false
	}
	switch strings.ToLower(host) {
	case ".youtube.com", ".music.youtube.com", "music.youtube.com":
		return true
	}
	return false
}
func safeValue(value string) bool {
	if value == "" || len(value) > 32<<10 {
		return false
	}
	for i := range len(value) {
		b := value[i]
		if !(b == 0x21 || b >= 0x23 && b <= 0x2b || b >= 0x2d && b <= 0x3a || b >= 0x3c && b <= 0x5b || b >= 0x5d && b <= 0x7e) {
			return false
		}
	}
	return true
}
func source(browser Browser, path string) Source {
	return Source{Browser: browser, Profile: filepath.Base(filepath.Dir(path)), StorePath: path}
}
