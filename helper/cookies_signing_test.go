package browsersession

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

func TestCookieOnePartyOnlyCannotBecomeSuccessfulSession(t *testing.T) {
	profile := firefoxCookieFixture(t, t.TempDir())
	db, err := sql.Open("sqlite", profile.StorePath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`UPDATE moz_cookies SET name='__Secure-1PAPISID' WHERE name='SAPISID'`)
	_ = db.Close()
	if err != nil {
		t.Fatal(err)
	}
	result, err := ImportSession(context.Background(), profile)
	var fault *ProtocolError
	if !errors.As(err, &fault) || fault.Code != "cookieUnavailable" || result.Status() == "ok" {
		t.Fatalf("unsupported 1P-only signing material accepted: %q %v", result.Status(), err)
	}
}
