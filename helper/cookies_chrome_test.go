package browsersession

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCookieChromePartitionSigningSelection(t *testing.T) {
	// This is only the public metadata/import regression. The encrypted v10
	// counterpart lives in sweetcookie, where its synthetic secret tool can be
	// intercepted without adding a production injection or touching Keychain.
	for _, tc := range []struct {
		name      string
		partition string
		cross     int
	}{
		{"unpartitioned_cross0", "", 0},
		{"unpartitioned_cross1", "", 1},
		{"partitioned_cross0", "https://youtube.com", 0},
		{"partitioned_cross1", "https://youtube.com", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			exe := fixtureFile(t, filepath.Join(root, "browser"), "synthetic executable metadata")
			data := filepath.Join(root, "data")
			profileDir := filepath.Join(data, "Profile 1")
			if err := os.MkdirAll(filepath.Join(profileDir, "Network"), 0700); err != nil {
				t.Fatal(err)
			}
			store := filepath.Join(profileDir, "Network", "Cookies")
			db, err := sql.Open("sqlite", store)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = db.Close() })
			if _, err := db.Exec(`CREATE TABLE meta(key TEXT,value TEXT);INSERT INTO meta VALUES('version','24');CREATE TABLE cookies(name TEXT,host_key TEXT,path TEXT,expires_utc INTEGER,is_secure INTEGER,is_httponly INTEGER,value TEXT,encrypted_value BLOB,top_frame_site_key TEXT,has_cross_site_ancestor INTEGER);`); err != nil {
				t.Fatal(err)
			}
			var value any = "synthetic-signing"
			var encrypted []byte
			if tc.partition != "" {
				// If a partition row reaches value Scan it fails on NULL, and its
				// unsupported ciphertext cannot trigger a real security command.
				value = nil
				encrypted = []byte("v20-not-readable")
			}
			future := int64(11644473600000000) + time.Now().Add(time.Hour).UnixMicro()
			if _, err := db.Exec(`INSERT INTO cookies VALUES('SAPISID','.youtube.com','/',?,1,1,?,?,?,?)`, future, value, encrypted, tc.partition, tc.cross); err != nil {
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			fixtureFile(t, filepath.Join(data, "Local State"), `{"profile":{"last_used":"Profile 1","info_cache":{"Profile 1":{"name":"Fixture"}}}}`)
			profiles, err := DiscoverProfiles(Installation{Browser: "chrome", Name: "Chrome", Platform: "darwin", Root: data, Executable: exe})
			if err != nil || len(profiles) != 1 || profiles[0].StorePath != store || !profiles[0].CanImport {
				t.Fatalf("synthetic Chrome discovery: %+v %v", profiles, err)
			}
			before := fileDigest(t, store)
			result, err := ImportSession(context.Background(), profiles[0])
			if tc.partition != "" {
				var fault *ProtocolError
				if !errors.As(err, &fault) || fault.Code != "cookieUnavailable" || result.cookie != "" {
					t.Fatalf("partitioned signing row was not filtered before value read: result=%+v err=%v", result, err)
				}
			} else {
				if err != nil {
					var fault *ProtocolError
					if errors.As(err, &fault) {
						t.Fatalf("expected ok for sole unpartitioned signing row, got ProtocolError.Code=%q", fault.Code)
					}
					t.Fatalf("unexpected import failure: %v", err)
				}
				if result.Status() != "ok" || result.cookie != "SAPISID=synthetic-signing" {
					t.Fatalf("wrong Chrome session candidate: %+v", result)
				}
			}
			if before != fileDigest(t, store) {
				t.Fatal("import changed synthetic source database")
			}
			for _, suffix := range []string{"-wal", "-shm", "-journal"} {
				if _, err := os.Stat(store + suffix); !os.IsNotExist(err) {
					t.Fatalf("import created synthetic source sidecar %s: %v", suffix, err)
				}
			}
		})
	}
}
