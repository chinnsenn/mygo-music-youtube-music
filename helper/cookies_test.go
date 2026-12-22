package browsersession

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func firefoxCookieFixture(t *testing.T, root string) Profile {
	t.Helper()
	exe := fixtureFile(t, filepath.Join(root, "fixture-browser"), "synthetic installation")
	profile := filepath.Join(root, "Profiles", "default")
	if err := os.MkdirAll(profile, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(profile, "cookies.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE moz_cookies(name TEXT,value TEXT,host TEXT,path TEXT,expiry INTEGER,isSecure INTEGER,isHttpOnly INTEGER,sameSite INTEGER,originAttributes TEXT,isPartitionedAttributeSet INTEGER); PRAGMA user_version=15;`)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name, value, host, path, attrs string
		expiry                         int64
		partition                      int
	}{
		{"SID", "synthetic-sid", ".youtube.com", "/", "", time.Now().Add(time.Hour).Unix(), 0},
		{"SAPISID", "synthetic-sapisid", ".youtube.com", "/", "", time.Now().Add(time.Hour).Unix(), 0},
		{"SID", "wrong-host-only", "youtube.com", "/", "", time.Now().Add(time.Hour).Unix(), 0},
		{"SID", "wrong-container", ".youtube.com", "/", "^userContextId=1", time.Now().Add(time.Hour).Unix(), 0},
		{"SID", "wrong-partition", ".youtube.com", "/", "^partitionKey=https%3A%2F%2Fother.invalid", time.Now().Add(time.Hour).Unix(), 1},
		{"SID", "expired", ".youtube.com", "/", "", 1, 0},
		{"SID", "wrong-path", ".youtube.com", "/private", "", time.Now().Add(time.Hour).Unix(), 0},
		{"private", "not-whitelisted", ".youtube.com", "/", "", time.Now().Add(time.Hour).Unix(), 0},
		{"SID", "wrong-domain", ".other.invalid", "/", "", time.Now().Add(time.Hour).Unix(), 0},
	} {
		if _, err := db.Exec(`INSERT INTO moz_cookies VALUES(?,?,?,?,?,1,1,1,?,?)`, row.name, row.value, row.host, row.path, row.expiry, row.attrs, row.partition); err != nil {
			t.Fatal(err)
		}
	}
	fixtureFile(t, filepath.Join(root, "profiles.ini"), "[Profile0]\nName=Fixture\nPath=Profiles/default\nIsRelative=1\n")
	profiles, err := DiscoverProfiles(Installation{Browser: "firefox", Platform: "darwin", Root: root, Executable: exe})
	if err != nil || len(profiles) != 1 {
		t.Fatalf("fixture discovery: %+v %v", profiles, err)
	}
	return profiles[0]
}

func TestCookieRestrictedFirefoxRead(t *testing.T) {
	profile := firefoxCookieFixture(t, t.TempDir())
	before := fileDigest(t, profile.StorePath)
	result, err := ImportSession(context.Background(), profile)
	if err != nil || result.Status() != "ok" || result.cookie != "SID=synthetic-sid; SAPISID=synthetic-sapisid" {
		t.Fatalf("restricted session: %q %v", result.cookie, err)
	}
	if before != fileDigest(t, profile.StorePath) {
		t.Fatal("reader modified source database")
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(profile.StorePath + suffix); !os.IsNotExist(err) {
			t.Fatal("reader created source sidecar")
		}
	}
}

func TestCookieFailuresStayStructured(t *testing.T) {
	profile := firefoxCookieFixture(t, t.TempDir())
	if err := os.WriteFile(profile.StorePath, []byte("secret-broken-database"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := ImportSession(context.Background(), profile)
	var fault *ProtocolError
	if !errors.As(err, &fault) || fault.Code != "databaseUnreadable" || strings.Contains(err.Error(), profile.StorePath) || strings.Contains(err.Error(), "secret") {
		t.Fatalf("unsafe reader error: %v", err)
	}
}

func fileDigest(t *testing.T, path string) [32]byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(data)
}
