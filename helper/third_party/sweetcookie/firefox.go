package sweetcookie

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

type cookieMetadata struct {
	rowID            int64
	name, host, path string
	expiry           *time.Time
	secure, httpOnly bool
	sameSite         int64
}

func tableColumns(ctx context.Context, tx *sql.Tx, table string) (map[string]bool, error) {
	rows, err := tx.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
	if err != nil {
		return nil, &Error{Code: "databaseUnreadable"}
	}
	defer rows.Close()
	columns := map[string]bool{}
	for rows.Next() {
		var index, required, key int
		var name, kind string
		var def any
		if rows.Scan(&index, &name, &kind, &required, &def, &key) != nil {
			return nil, &Error{Code: "databaseUnreadable"}
		}
		columns[name] = true
	}
	if rows.Err() != nil || len(columns) == 0 {
		return nil, &Error{Code: "databaseUnreadable"}
	}
	return columns, nil
}

func readFirefox(ctx context.Context, path string) ([]Cookie, error) {
	db, tx, err := openSource(ctx, path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	defer tx.Rollback()
	columns, err := tableColumns(ctx, tx, "moz_cookies")
	if err != nil {
		return nil, err
	}
	for _, column := range []string{"name", "value", "host", "path", "expiry", "isSecure", "isHttpOnly", "sameSite", "originAttributes"} {
		if !columns[column] {
			return nil, &Error{Code: "databaseUnreadable"}
		}
	}
	var version int
	if tx.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version) != nil || version < 0 || version > 17 {
		return nil, &Error{Code: "databaseUnreadable"}
	}
	if version >= 15 && !columns["isPartitionedAttributeSet"] {
		return nil, &Error{Code: "databaseUnreadable"}
	}
	partition := ""
	if columns["isPartitionedAttributeSet"] {
		partition = ` AND isPartitionedAttributeSet = 0`
	}
	placeholders := strings.TrimRight(strings.Repeat("?,", len(youtubeNames)), ",")
	args := make([]any, len(youtubeNames))
	for i, name := range youtubeNames {
		args[i] = name
	}
	query := `SELECT rowid,name,host,path,expiry,isSecure,isHttpOnly,sameSite FROM moz_cookies WHERE name IN (` + placeholders + `) AND lower(host) IN ('.youtube.com','.music.youtube.com','music.youtube.com') AND path IN ('','/') AND originAttributes IN ('','^userContextId=0')` + partition
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, &Error{Code: "databaseUnreadable"}
	}
	now := time.Now()
	var metadata []cookieMetadata
	for rows.Next() {
		var m cookieMetadata
		var expiry int64
		var secure, httpOnly int
		if rows.Scan(&m.rowID, &m.name, &m.host, &m.path, &expiry, &secure, &httpOnly, &m.sameSite) != nil {
			_ = rows.Close()
			return nil, &Error{Code: "databaseUnreadable"}
		}
		if expiry < 0 {
			_ = rows.Close()
			return nil, &Error{Code: "databaseUnreadable"}
		}
		if expiry > 0 {
			var expires time.Time
			if version >= 16 {
				expires = time.UnixMilli(expiry)
			} else {
				expires = time.Unix(expiry, 0)
			}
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
	for _, m := range metadata {
		var value string
		if tx.QueryRowContext(ctx, `SELECT value FROM moz_cookies WHERE rowid=?`, m.rowID).Scan(&value) != nil {
			return nil, &Error{Code: "databaseUnreadable"}
		}
		if !safeValue(value) {
			return nil, &Error{Code: "cookieUnavailable"}
		}
		out = append(out, Cookie{Name: m.name, Value: value, Domain: m.host, Path: "/", Secure: m.secure, HTTPOnly: m.httpOnly, Expires: m.expiry, Source: source(BrowserFirefox, path)})
	}
	return out, nil
}
