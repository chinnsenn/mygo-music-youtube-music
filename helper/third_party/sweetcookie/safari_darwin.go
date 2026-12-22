//go:build darwin && !ios

package sweetcookie

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"math"
	"os"
	"time"
)

// 保留原 binarycookies 格式；每个字符串按 offset 隔离，元数据不跨入 value。
func readSafari(ctx context.Context, path string) ([]Cookie, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsPermission(err) {
			return nil, &Error{Code: "permissionDenied"}
		}
		return nil, &Error{Code: "databaseUnreadable"}
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<20 {
		return nil, &Error{Code: "databaseUnreadable"}
	}
	var header [8]byte
	if _, err := io.ReadFull(f, header[:]); err != nil || string(header[:4]) != "cook" {
		return nil, &Error{Code: "databaseUnreadable"}
	}
	count := int(binary.BigEndian.Uint32(header[4:]))
	if count <= 0 || count > 16384 {
		return nil, &Error{Code: "databaseUnreadable"}
	}
	sizes := make([]uint32, count)
	if binary.Read(f, binary.BigEndian, &sizes) != nil {
		return nil, &Error{Code: "databaseUnreadable"}
	}
	offset := int64(8 + 4*count)
	var out []Cookie
	for _, size := range sizes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if size < 8 || offset+int64(size) > info.Size() {
			return nil, &Error{Code: "databaseUnreadable"}
		}
		page := io.NewSectionReader(f, offset, int64(size))
		offset += int64(size)
		var h [8]byte
		if _, err := page.ReadAt(h[:], 0); err != nil || binary.BigEndian.Uint32(h[:4]) != 0x10000 {
			return nil, &Error{Code: "databaseUnreadable"}
		}
		n := int(binary.LittleEndian.Uint32(h[4:]))
		if int64(8+4*n) > int64(size) {
			return nil, &Error{Code: "databaseUnreadable"}
		}
		for i := range n {
			var pos [4]byte
			if _, err := page.ReadAt(pos[:], int64(8+4*i)); err != nil {
				return nil, &Error{Code: "databaseUnreadable"}
			}
			start := int64(binary.LittleEndian.Uint32(pos[:]))
			var length [4]byte
			if start < int64(8+4*n) {
				return nil, &Error{Code: "databaseUnreadable"}
			}
			if _, err := page.ReadAt(length[:], start); err != nil {
				return nil, &Error{Code: "databaseUnreadable"}
			}
			size := int64(binary.LittleEndian.Uint32(length[:]))
			if size < 56 || start+size > page.Size() {
				return nil, &Error{Code: "databaseUnreadable"}
			}
			cookie, matched, err := safariReadRecord(ctx, io.NewSectionReader(page, start, size), path)
			if err != nil {
				return nil, err
			}
			if matched {
				out = append(out, cookie)
			}
			if len(out) > 128 {
				return nil, &Error{Code: "ambiguousCookies"}
			}
		}
	}
	return out, nil
}

func safariReadRecord(ctx context.Context, record *io.SectionReader, path string) (Cookie, bool, error) {
	bad := func() (Cookie, bool, error) { return Cookie{}, false, &Error{Code: "databaseUnreadable"} }
	var h [56]byte
	if _, err := record.ReadAt(h[:], 0); err != nil {
		return bad()
	}
	if int64(binary.LittleEndian.Uint32(h[:4])) != record.Size() {
		return bad()
	}
	offsets := [4]int64{}
	for i := range offsets {
		offsets[i] = int64(binary.LittleEndian.Uint32(h[16+4*i : 20+4*i]))
		if offsets[i] < 56 || offsets[i] >= record.Size() {
			return bad()
		}
		for j := range i {
			if offsets[j] == offsets[i] {
				return bad()
			}
		}
	}
	field := func(index int) (string, error) {
		end := record.Size()
		for _, offset := range offsets {
			if offset > offsets[index] && offset < end {
				end = offset
			}
		}
		return safariString(ctx, record, offsets[index], end)
	}
	host, err := field(0)
	if err != nil {
		return Cookie{}, false, err
	}
	name, err := field(1)
	if err != nil {
		return Cookie{}, false, err
	}
	cookiePath, err := field(2)
	if err != nil {
		return Cookie{}, false, err
	}
	expiry := math.Float64frombits(binary.LittleEndian.Uint64(h[40:48]))
	if math.IsNaN(expiry) || math.IsInf(expiry, 0) || expiry < 0 || expiry > 253402300799-978307200 {
		return bad()
	}
	var expires *time.Time
	if expiry > 0 {
		seconds, fraction := math.Modf(expiry)
		t := time.Unix(978307200+int64(seconds), int64(fraction*1e9))
		expires = &t
	}
	if !allowedMetadata(name, host, cookiePath, expires, time.Now()) {
		return Cookie{}, false, nil
	}
	value, err := field(3)
	if err != nil {
		return Cookie{}, false, err
	}
	if !safeValue(value) {
		return Cookie{}, false, &Error{Code: "cookieUnavailable"}
	}
	flags := binary.LittleEndian.Uint32(h[8:12])
	return Cookie{Name: name, Value: value, Domain: host, Path: "/", Secure: flags&1 != 0, HTTPOnly: flags&4 != 0, Expires: expires, Source: source(BrowserSafari, path)}, true, nil
}

func safariString(ctx context.Context, record io.ReaderAt, start, end int64) (string, error) {
	var chunk [128]byte
	var out bytes.Buffer
	for start < end {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n := int(min(int64(len(chunk)), end-start))
		if _, err := record.ReadAt(chunk[:n], start); err != nil {
			return "", &Error{Code: "databaseUnreadable"}
		}
		if nul := bytes.IndexByte(chunk[:n], 0); nul >= 0 {
			if out.Len()+nul > 32768 {
				return "", &Error{Code: "databaseUnreadable"}
			}
			out.Write(chunk[:nul])
			return out.String(), nil
		}
		if out.Len()+n > 32768 {
			return "", &Error{Code: "databaseUnreadable"}
		}
		out.Write(chunk[:n])
		start += int64(n)
	}
	return "", &Error{Code: "databaseUnreadable"}
}
