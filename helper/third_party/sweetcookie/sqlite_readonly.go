package sweetcookie

import (
	"bytes"
	"context"
	"database/sql"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"unsafe"

	"modernc.org/libc"
	_ "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const readonlyVFSName = "sweetcookie-source-readonly"

var readonlyVFSOnce sync.Once
var readonlyVFSError error
var baseVFS uintptr
var readonlyVFS uintptr
var readonlyOpenCallback = readonlyOpen
var readonlyDeleteCallback = readonlyDelete

// 仅包装原生 VFS 的打开/删除权限；锁与 WAL 解析仍由原 SQLite 实现。
func registerReadonlyVFS() error {
	readonlyVFSOnce.Do(func() {
		tls := libc.NewTLS()
		defer tls.Close()
		baseVFS = sqlite3.Xsqlite3_vfs_find(tls, 0)
		if baseVFS == 0 {
			readonlyVFSError = &Error{Code: "databaseUnreadable"}
			return
		}
		readonlyVFS = sqlite3.Xsqlite3_malloc64(tls, uint64(unsafe.Sizeof(sqlite3.Tsqlite3_vfs{})))
		name, err := libc.CString(readonlyVFSName)
		if readonlyVFS == 0 || err != nil {
			readonlyVFSError = &Error{Code: "databaseUnreadable"}
			return
		}
		vfs := (*sqlite3.Tsqlite3_vfs)(unsafe.Pointer(readonlyVFS))
		*vfs = *(*sqlite3.Tsqlite3_vfs)(unsafe.Pointer(baseVFS))
		vfs.FpNext = 0
		vfs.FzName = name
		vfs.FxOpen = *(*uintptr)(unsafe.Pointer(&readonlyOpenCallback))
		vfs.FxDelete = *(*uintptr)(unsafe.Pointer(&readonlyDeleteCallback))
		if sqlite3.Xsqlite3_vfs_register(tls, readonlyVFS, 0) != sqlite3.SQLITE_OK {
			readonlyVFSError = &Error{Code: "databaseUnreadable"}
		}
	})
	return readonlyVFSError
}

func readonlyOpen(tls *libc.TLS, _ uintptr, name, file uintptr, flags int32, out uintptr) int32 {
	if name == 0 || flags&(sqlite3.SQLITE_OPEN_MAIN_DB|sqlite3.SQLITE_OPEN_WAL) == 0 {
		return sqlite3.SQLITE_CANTOPEN
	}
	// Windows SHM 使用 OPEN_ALWAYS；即使 readonly_shm 也可能创建文件。
	if (runtime.GOOS == "windows" || os.Geteuid() == 0) && flags&sqlite3.SQLITE_OPEN_WAL != 0 {
		return sqlite3.SQLITE_CANTOPEN
	}
	flags &^= sqlite3.SQLITE_OPEN_READWRITE | sqlite3.SQLITE_OPEN_CREATE | sqlite3.SQLITE_OPEN_DELETEONCLOSE
	flags |= sqlite3.SQLITE_OPEN_READONLY
	fn := (*sqlite3.Tsqlite3_vfs)(unsafe.Pointer(baseVFS)).FxOpen
	return (*(*func(*libc.TLS, uintptr, uintptr, uintptr, int32, uintptr) int32)(unsafe.Pointer(&fn)))(tls, baseVFS, name, file, flags, out)
}
func readonlyDelete(*libc.TLS, uintptr, uintptr, int32) int32 { return sqlite3.SQLITE_READONLY }

// 源连接无写入权限；readonly_shm 让原生 mmap 只读，缺 sidecar 不创建、不恢复。
func openSource(ctx context.Context, path string) (*sql.DB, *sql.Tx, error) {
	failure := func() (*sql.DB, *sql.Tx, error) { return nil, nil, &Error{Code: "databaseUnreadable"} }
	if !filepath.IsAbs(path) {
		return failure()
	}
	f, err := os.Open(path)
	if err != nil {
		return failure()
	}
	var header [100]byte
	_, err = io.ReadFull(f, header[:])
	info, statErr := f.Stat()
	_ = f.Close()
	if err != nil || statErr != nil || !info.Mode().IsRegular() || !bytes.Equal(header[:16], []byte("SQLite format 3\x00")) {
		return failure()
	}
	if header[18] != header[19] || (header[18] != 1 && header[18] != 2) {
		return failure()
	}
	if header[18] == 2 {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			return failure()
		}
		for suffix, min := range map[string]int64{"-wal": 32, "-shm": 32768} {
			side, err := os.Open(path + suffix)
			if err != nil {
				return failure()
			}
			info, err := side.Stat()
			_ = side.Close()
			if err != nil || !info.Mode().IsRegular() || info.Size() < min {
				return failure()
			}
		}
	} else if info, err := os.Stat(path + "-wal"); err == nil && info.Size() > 0 {
		return failure()
	}
	if info, err := os.Stat(path + "-journal"); err == nil && info.Size() > 0 {
		return failure()
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if err := registerReadonlyVFS(); err != nil {
		return failure()
	}
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(path), OmitHost: true}
	q := url.Values{"mode": {"ro"}, "vfs": {readonlyVFSName}, "readonly_shm": {"1"}, "_pragma": {"query_only(1)", "trusted_schema(0)", "temp_store(memory)"}}
	uri.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return failure()
	}
	db.SetMaxOpenConns(1)
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		_ = db.Close()
		return failure()
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema`).Scan(&count); err != nil {
		_ = tx.Rollback()
		_ = db.Close()
		return failure()
	}
	return db, tx, nil
}
