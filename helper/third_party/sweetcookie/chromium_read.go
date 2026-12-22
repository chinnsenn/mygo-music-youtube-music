package sweetcookie

import (
	"context"
	"strconv"
	"strings"
	"time"
)

type chromiumMetadata struct {
	cookieMetadata
	expires int64
}
type chromiumDecryptFunc func([]byte) ([]byte, error)

func readChromium(ctx context.Context, browser Browser, path string, opts Options) ([]Cookie, error) {
	db, tx, err := openSource(ctx, path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	defer tx.Rollback()
	columns, err := tableColumns(ctx, tx, "cookies")
	if err != nil {
		return nil, err
	}
	for _, column := range []string{"host_key", "name", "path", "expires_utc", "is_secure", "is_httponly", "value", "encrypted_value"} {
		if !columns[column] {
			return nil, &Error{Code: "databaseUnreadable"}
		}
	}
	var versionText string
	if tx.QueryRowContext(ctx, `SELECT value FROM meta WHERE key='version'`).Scan(&versionText) != nil {
		return nil, &Error{Code: "databaseUnreadable"}
	}
	version, err := strconv.ParseInt(versionText, 10, 64)
	if err != nil || version < 1 || version > 24 {
		return nil, &Error{Code: "databaseUnreadable"}
	}
	// v15+ 的分区列必须存在；不把未知 schema 当作无分区。
	if version >= 15 && !columns["top_frame_site_key"] {
		return nil, &Error{Code: "databaseUnreadable"}
	}
	// An empty top-level site is unpartitioned, even when its ancestor bit is true.
	partition := ""
	if columns["top_frame_site_key"] {
		partition = ` AND top_frame_site_key=''`
	}
	placeholders := strings.TrimRight(strings.Repeat("?,", len(youtubeNames)), ",")
	args := make([]any, len(youtubeNames))
	for i, name := range youtubeNames {
		args[i] = name
	}
	query := `SELECT rowid,name,host_key,path,expires_utc,is_secure,is_httponly FROM cookies WHERE name IN (` + placeholders + `) AND lower(host_key) IN ('.youtube.com','.music.youtube.com','music.youtube.com') AND path IN ('','/')` + partition
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, &Error{Code: "databaseUnreadable"}
	}
	var metadata []chromiumMetadata
	now := time.Now()
	for rows.Next() {
		var m chromiumMetadata
		var secure, httpOnly int
		if rows.Scan(&m.rowID, &m.name, &m.host, &m.path, &m.expires, &secure, &httpOnly) != nil {
			_ = rows.Close()
			return nil, &Error{Code: "databaseUnreadable"}
		}
		if m.expires != 0 {
			const epochMicros = int64(11644473600000000)
			if m.expires < epochMicros {
				_ = rows.Close()
				return nil, &Error{Code: "databaseUnreadable"}
			}
			expires := time.UnixMicro(m.expires - epochMicros)
			if expires.Year() > 9999 {
				_ = rows.Close()
				return nil, &Error{Code: "databaseUnreadable"}
			}
			m.expiry = &expires
		}
		m.secure, m.httpOnly = secure == 1, httpOnly == 1
		if allowedMetadata(m.name, m.host, m.path, m.expiry, now) {
			metadata = append(metadata, m)
		}
		if len(metadata) > 128 {
			_ = rows.Close()
			return nil, &Error{Code: "ambiguousCookies"}
		}
	}
	if rows.Err() != nil {
		_ = rows.Close()
		return nil, &Error{Code: "databaseUnreadable"}
	}
	_ = rows.Close()
	var out []Cookie
	var decrypt chromiumDecryptFunc
	for _, m := range metadata {
		var value string
		var encrypted []byte
		if tx.QueryRowContext(ctx, `SELECT value,encrypted_value FROM cookies WHERE rowid=?`, m.rowID).Scan(&value, &encrypted) != nil {
			return nil, &Error{Code: "databaseUnreadable"}
		}
		if len(encrypted) > 0 {
			if !supportedEncryptedPrefix(encrypted) {
				return nil, &Error{Code: "unsupportedEncryption"}
			}
			if value != "" {
				return nil, &Error{Code: "cookieUnavailable"}
			}
			if decrypt == nil {
				decrypt, err = newChromiumDecryptor(ctx, chromiumVendorForBrowser(browser), opts.UserDataDir, opts.Timeout)
				if err != nil {
					return nil, err
				}
			}
			plain, err := decrypt(encrypted)
			if err != nil {
				return nil, err
			}
			value, err = chromiumCookieValue(plain, m.host, version)
			clear(plain)
			clear(encrypted)
			if err != nil {
				return nil, err
			}
		}
		if !safeValue(value) {
			return nil, &Error{Code: "cookieUnavailable"}
		}
		out = append(out, Cookie{Name: m.name, Value: value, Domain: m.host, Path: "/", Secure: m.secure, HTTPOnly: m.httpOnly, Expires: m.expiry, Source: source(browser, path)})
	}
	return out, nil
}
