package browsersession

import (
	"bufio"
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestCookieWALReadsLatestWithoutWritingSource(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("WAL reads are deliberately refused on Windows and for root")
	}
	profile := firefoxCookieFixture(t, t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	writer := exec.CommandContext(ctx, os.Args[0])
	writer.Env = append(os.Environ(), "BROWSER_SESSION_COOKIE_WRITER_DB="+profile.StorePath)
	input, err := writer.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := writer.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = input.Close()
		if err := writer.Wait(); err != nil {
			t.Errorf("synthetic writer: %v", err)
		}
	}()
	line, err := bufio.NewReader(output).ReadString('\n')
	if err != nil || line != "ready\n" {
		t.Fatalf("writer readiness: %q %v", line, err)
	}
	before := map[string][32]byte{}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		before[suffix] = fileDigest(t, profile.StorePath+suffix)
	}
	result, err := ImportSession(ctx, profile)
	if err != nil || result.cookie != "SID=synthetic-sid; SAPISID=wal-fresh-sapisid" {
		t.Fatalf("latest WAL value: %q %v", result.cookie, err)
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if before[suffix] != fileDigest(t, profile.StorePath+suffix) {
			t.Fatalf("reader modified source%s", suffix)
		}
	}
	// 有 WAL、无 SHM 的独立合成来源必须拒绝，不能创建或静默丢 WAL。
	missing := filepath.Join(t.TempDir(), "cookies.sqlite")
	for _, suffix := range []string{"", "-wal"} {
		raw, err := os.ReadFile(profile.StorePath + suffix)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(missing+suffix, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	copyProfile := profile
	copyProfile.ProfileDir = filepath.Dir(missing)
	copyProfile.UserDataDir = filepath.Dir(missing)
	copyProfile.StorePath = missing
	copyProfile.InstallationID = stableID(copyProfile.Browser, identityPath(copyProfile.UserDataDir, copyProfile.Platform), identityPath(copyProfile.Executable, copyProfile.Platform))
	copyProfile.ID = stableID(copyProfile.InstallationID, identityPath(copyProfile.ProfileDir, copyProfile.Platform), identityPath(missing, copyProfile.Platform))
	if _, err := ImportSession(ctx, copyProfile); err == nil {
		t.Fatal("missing SHM silently accepted WAL")
	}
	if _, err := os.Stat(missing + "-shm"); !os.IsNotExist(err) {
		t.Fatal("reader created SHM")
	}
}

func runCookieWriterFixture(path string) int {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return 2
	}
	defer db.Close()
	if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA wal_autocheckpoint=0; UPDATE moz_cookies SET value='wal-fresh-sapisid' WHERE name='SAPISID'`); err != nil {
		return 3
	}
	fmt.Println("ready")
	_, _ = bufio.NewReader(os.Stdin).ReadByte()
	return 0
}
