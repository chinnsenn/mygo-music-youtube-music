//go:build darwin && !ios

package sweetcookie

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"testing"
	"time"
)

type safariRangeReader struct {
	data                           []byte
	valueStart, valueEnd           int64
	forbidValue                    bool
	valueReads, metadataBlockReads int
}

func (r *safariRangeReader) ReadAt(b []byte, off int64) (int, error) {
	if off < r.valueEnd && off+int64(len(b)) > r.valueStart {
		r.valueReads++
		if r.forbidValue {
			return 0, errors.New("value read before metadata filter")
		}
	}
	if off >= 56 && off < r.valueStart && len(b) > 1 {
		r.metadataBlockReads++
	}
	return bytes.NewReader(r.data).ReadAt(b, off)
}
func safariRecordFixture(host, name, path, value string, expiry time.Time) ([]byte, int64) {
	strings := []string{host, name, path, value}
	record := make([]byte, 56)
	offsets := [4]uint32{}
	for i, s := range strings {
		offsets[i] = uint32(len(record))
		record = append(record, []byte(s)...)
		record = append(record, 0)
	}
	binary.LittleEndian.PutUint32(record[:4], uint32(len(record)))
	binary.LittleEndian.PutUint32(record[8:12], 5)
	for i, offset := range offsets {
		binary.LittleEndian.PutUint32(record[16+4*i:20+4*i], offset)
	}
	binary.LittleEndian.PutUint64(record[40:48], math.Float64bits(float64(expiry.Unix()-978307200)))
	return record, int64(offsets[3])
}
func TestSafariMetadataFilterNeverReadsExcludedValue(t *testing.T) {
	for _, c := range []struct {
		host, name, path string
		expiry           time.Time
	}{
		{".other.invalid", "SID", "/", time.Now().Add(time.Hour)}, {".youtube.com", "unrelated", "/", time.Now().Add(time.Hour)}, {".youtube.com", "SID", "/private", time.Now().Add(time.Hour)}, {"youtube.com", "SID", "/", time.Now().Add(time.Hour)}, {".youtube.com", "SID", "/", time.Unix(978307201, 0)},
	} {
		record, start := safariRecordFixture(c.host, c.name, c.path, "unread-value", c.expiry)
		reader := &safariRangeReader{data: record, valueStart: start, valueEnd: int64(len(record)), forbidValue: true}
		cookie, matched, err := safariReadRecord(context.Background(), io.NewSectionReader(reader, 0, int64(len(record))), "synthetic")
		if err != nil || matched || cookie.Value != "" || reader.valueReads != 0 {
			t.Fatalf("excluded value was touched: matched=%v reads=%d err=%v", matched, reader.valueReads, err)
		}
		if reader.metadataBlockReads == 0 {
			t.Fatal("metadata still uses one system read per byte")
		}
	}
}
func TestSafariSelectedValueUsesBoundedSections(t *testing.T) {
	record, start := safariRecordFixture(".youtube.com", "SAPISID", "/", "synthetic-value", time.Now().Add(time.Hour))
	reader := &safariRangeReader{data: record, valueStart: start, valueEnd: int64(len(record))}
	cookie, matched, err := safariReadRecord(context.Background(), io.NewSectionReader(reader, 0, int64(len(record))), "synthetic")
	if err != nil || !matched || cookie.Value != "synthetic-value" || reader.valueReads == 0 {
		t.Fatalf("selected binary cookie: %+v %v", cookie, err)
	}
}
