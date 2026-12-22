package browsersession

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

func TestCookieKnownFirefoxSchemaRequiresPartitionMetadata(t *testing.T) {
	profile := firefoxCookieFixture(t, t.TempDir())
	db, err := sql.Open("sqlite", profile.StorePath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`ALTER TABLE moz_cookies DROP COLUMN isPartitionedAttributeSet`)
	_ = db.Close()
	if err != nil {
		t.Fatal(err)
	}
	_, err = ImportSession(context.Background(), profile)
	var fault *ProtocolError
	if !errors.As(err, &fault) || fault.Code != "databaseUnreadable" {
		t.Fatalf("schema without partition metadata was accepted: %v", err)
	}
}
