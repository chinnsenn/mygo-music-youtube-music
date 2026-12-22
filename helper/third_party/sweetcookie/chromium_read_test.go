//go:build darwin && !ios

package sweetcookie

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func chromiumFixtureDB(t *testing.T) (string, *sql.DB) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "Cookies")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`CREATE TABLE meta(key TEXT,value TEXT);INSERT INTO meta VALUES('version','24');CREATE TABLE cookies(name TEXT,host_key TEXT,path TEXT,expires_utc INTEGER,is_secure INTEGER,is_httponly INTEGER,value TEXT,encrypted_value BLOB,top_frame_site_key TEXT,has_cross_site_ancestor INTEGER);`)
	if err != nil {
		t.Fatal(err)
	}
	return path, db
}
func getFixtureOptions(path string) Options {
	return Options{URL: TargetURL, Names: youtubeNames, Browsers: []Browser{BrowserChrome}, Profiles: map[Browser]string{BrowserChrome: path}, Timeout: time.Second}
}
func encryptedFixture(host, value string) []byte {
	hash := sha256.Sum256([]byte(host))
	plain := append(hash[:], []byte(value)...)
	padding := aes.BlockSize - len(plain)%aes.BlockSize
	plain = append(plain, bytes.Repeat([]byte{byte(padding)}, padding)...)
	key := chromiumDeriveAESCBCKey("synthetic-key", chromiumAESCBCIterationsMacOS)
	block, _ := aes.NewCipher(key)
	encrypted := make([]byte, len(plain)+3)
	copy(encrypted, "v10")
	cipher.NewCBCEncrypter(block, []byte(chromiumAESCBCIV)).CryptBlocks(encrypted[3:], plain)
	return encrypted
}
func TestChromiumFiltersBeforePermissionAndDecryption(t *testing.T) {
	path, db := chromiumFixtureDB(t)
	future := int64(11644473600000000) + time.Now().Add(time.Hour).UnixMicro()
	for _, r := range []struct {
		name, host, path, partition string
		expiry                      int64
		cross                       int
	}{
		// Ancestor=true alone is not partitioned; keep this rejection case nonempty.
		// The legal empty-site/ancestor=true signing row is covered separately.
		{"SID", "youtube.com", "/", "", future, 0}, {"unrelated", ".youtube.com", "/", "", future, 0}, {"SID", ".other.invalid", "/", "", future, 0}, {"SID", ".youtube.com", "/private", "", future, 0}, {"SID", ".youtube.com", "/", "https://other.invalid", future, 0}, {"SID", ".youtube.com", "/", "", 11644473601000000, 0}, {"SID", ".youtube.com", "/", "https://youtube.com", future, 1},
	} {
		if _, err := db.Exec(`INSERT INTO cookies VALUES(?,?,?,?,1,1,'',?, ?,?)`, r.name, r.host, r.path, r.expiry, []byte("v20-not-readable"), r.partition, r.cross); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO cookies VALUES('SAPISID','.youtube.com','/',?,1,1,'plain-synthetic',X'','','0')`, future); err != nil {
		t.Fatal(err)
	}
	old := execCommandContext
	t.Cleanup(func() { execCommandContext = old })
	execCommandContext = func(context.Context, string, ...string) *exec.Cmd {
		t.Fatal("filtered row touched permission tool")
		return nil
	}
	result, err := Get(context.Background(), getFixtureOptions(path))
	if err != nil || len(result.Cookies) != 1 || result.Cookies[0].Value != "plain-synthetic" {
		t.Fatalf("filtered reader: %+v %v", result, err)
	}
}
func TestChromiumInvalidTargetEncryptionFailsClosed(t *testing.T) {
	for _, encrypted := range [][]byte{[]byte("opaque plaintext disguise"), []byte("v20-app-bound")} {
		path, db := chromiumFixtureDB(t)
		if _, err := db.Exec(`INSERT INTO cookies VALUES('SAPISID','.youtube.com','/',0,1,1,'',?,'',0)`, encrypted); err != nil {
			t.Fatal(err)
		}
		result, err := Get(context.Background(), getFixtureOptions(path))
		var fault *Error
		if !errors.As(err, &fault) || fault.Code != "unsupportedEncryption" || len(result.Cookies) != 0 {
			t.Fatalf("encrypted target accepted: %+v %v", result, err)
		}
	}
}
func TestChromiumCipherAndHostHashBinding(t *testing.T) {
	path, db := chromiumFixtureDB(t)
	encrypted := encryptedFixture(".youtube.com", "synthetic-sapisid")
	if _, err := db.Exec(`INSERT INTO cookies VALUES('SAPISID','.youtube.com','/',0,1,1,'',?,'',0)`, encrypted); err != nil {
		t.Fatal(err)
	}
	old := execCommandContext
	t.Cleanup(func() { execCommandContext = old })
	execCommandContext = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		if name != "/usr/bin/security" {
			t.Fatalf("non-system keychain executable: %s", name)
		}
		command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSyntheticSecretTool$")
		command.Env = append(os.Environ(), "SWEETCOOKIE_SECRET_FIXTURE=1", "GORACE=atexit_sleep_ms=0")
		return command
	}
	result, err := Get(context.Background(), getFixtureOptions(path))
	if err != nil || len(result.Cookies) != 1 || result.Cookies[0].Value != "synthetic-sapisid" {
		t.Fatalf("AES baseline import: %+v %v", result, err)
	}
	wrong := encryptedFixture(".other.invalid", "synthetic-sapisid")
	if _, err := db.Exec(`UPDATE cookies SET encrypted_value=?`, wrong); err != nil {
		t.Fatal(err)
	}
	result, err = Get(context.Background(), getFixtureOptions(path))
	if err == nil || len(result.Cookies) != 0 {
		t.Fatal("wrong host hash became success")
	}
}
func TestSyntheticSecretTool(t *testing.T) {
	if os.Getenv("SWEETCOOKIE_SECRET_FIXTURE") != "1" {
		t.Skip("explicit test-only secret tool")
	}
	_, _ = os.Stdout.WriteString("synthetic-key\n")
	os.Exit(0)
}
