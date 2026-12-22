package browsersession

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

func TestCookieIgnoredRowsNeverFetchValues(t *testing.T) {
	profile := firefoxCookieFixture(t, t.TempDir())
	db, err := sql.Open("sqlite", profile.StorePath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`UPDATE moz_cookies SET value=NULL WHERE value NOT IN ('synthetic-sid','synthetic-sapisid')`)
	_ = db.Close()
	if err != nil {
		t.Fatal(err)
	}
	result, err := ImportSession(context.Background(), profile)
	if err != nil || result.cookie != "SID=synthetic-sid; SAPISID=synthetic-sapisid" {
		t.Fatalf("excluded value fetched: %q %v", result.cookie, err)
	}
}
func TestCookieFirefoxMillisecondsAndConflictingSession(t *testing.T) {
	profile := firefoxCookieFixture(t, t.TempDir())
	db, err := sql.Open("sqlite", profile.StorePath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`PRAGMA user_version=16; UPDATE moz_cookies SET expiry=expiry*1000;`)
	_ = db.Close()
	if err != nil {
		t.Fatal(err)
	}
	if result, err := ImportSession(context.Background(), profile); err != nil || result.Status() != "ok" {
		t.Fatalf("known millisecond schema: %v", err)
	}
	db, err = sql.Open("sqlite", profile.StorePath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO moz_cookies VALUES('SAPISID','another-account','.youtube.com','/',?,1,1,1,'',0)`, time.Now().Add(time.Hour).UnixMilli())
	_ = db.Close()
	if err != nil {
		t.Fatal(err)
	}
	_, err = ImportSession(context.Background(), profile)
	var fault *ProtocolError
	if !errors.As(err, &fault) || fault.Code != "ambiguousCookies" {
		t.Fatalf("mixed session accepted: %v", err)
	}
}
