// Package pgbrtest builds small, valid pgBackRest repositories on disk for
// tests. The layout follows what pgBackRest 2.x writes for a POSIX repository.
package pgbrtest

import (
	"bytes"
	"compress/gzip"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// SystemID is the cluster identifier written into every fake WAL header.
const SystemID uint64 = 7705468639895252357

// Options describes the repository to build. Zero values give a healthy
// gzip-compressed full backup "F1" of PostgreSQL 16 with 16 MiB segments.
type Options struct {
	Stanza      string // default "demo"
	PGVersion   string // default "16"
	Compress    string // "gz" (default), "none", or "zst"/"lz4" (stored raw)
	SegSize     uint64 // default 16 MiB; written into each WAL header
	Segments    []int  // segment numbers to archive on timeline 1 (default 3..5)
	SegmentTLI  uint32 // timeline of archived segments (default 1)
	StartSeg    int    // backup-archive-start segment number (default 3)
	StopSeg     int    // backup-archive-stop segment number (default StartSeg)
	Bundle      bool   // mark files as bundled (unsupported by restoric)
	WithDiff    bool   // add a diff backup "F1_D1" referencing F1
	ForeignSeg  int    // if >0, this segment gets another cluster's system id
	Retention   int    // if >0, write pgbackrest.conf with repo1-retention-full
	CipherPass  bool   // in pgbackrest.conf
	ExtraConfig string // appended to pgbackrest.conf [global]
}

// Repo is a built repository.
type Repo struct {
	Path   string
	Config string // path to pgbackrest.conf, "" if not written
	Stanza string
}

func (o *Options) defaults() {
	if o.Stanza == "" {
		o.Stanza = "demo"
	}
	if o.PGVersion == "" {
		o.PGVersion = "16"
	}
	if o.Compress == "" {
		o.Compress = "gz"
	}
	if o.SegSize == 0 {
		o.SegSize = 16 << 20
	}
	if o.StartSeg == 0 {
		o.StartSeg = 3
	}
	if o.StopSeg == 0 {
		o.StopSeg = o.StartSeg
	}
	if o.Segments == nil {
		o.Segments = []int{3, 4, 5}
	}
	if o.SegmentTLI == 0 {
		o.SegmentTLI = 1
	}
}

// Ext returns the file extension pgBackRest uses for a compression type.
func Ext(compress string) string {
	switch compress {
	case "none":
		return ""
	case "gz":
		return ".gz"
	case "bz2":
		return ".bz2"
	}
	return "." + compress
}

// Compress compresses b the way pgBackRest stores it, for "gz" and "none".
// Other types (zst, lz4) have no standard-library encoder: callers get the
// raw bytes under the right extension, which restoric must report as
// unverifiable rather than corrupt.
func Compress(t testing.TB, compress string, b []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	switch compress {
	case "gz":
		w := gzip.NewWriter(&buf)
		if _, err := w.Write(b); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	return b
}

// SHA1 returns the hex SHA-1 of b.
func SHA1(b []byte) string { s := sha1.Sum(b); return hex.EncodeToString(s[:]) }

// SegName names segment n on a timeline for a segment size.
func SegName(tli uint32, n int, segSize uint64) string {
	per := uint64(0x100000000) / segSize
	return fmt.Sprintf("%08X%08X%08X", tli, uint64(n)/per, uint64(n)%per)
}

// WALSegment returns fake segment content with a valid long page header.
func WALSegment(n int, sysID uint64, segSize uint64) []byte {
	seg := make([]byte, 8192)
	binary.LittleEndian.PutUint16(seg[0:], 0xD116)
	binary.LittleEndian.PutUint16(seg[2:], 0x0002) // XLP_LONG_HEADER
	binary.LittleEndian.PutUint32(seg[4:], 1)
	binary.LittleEndian.PutUint64(seg[24:], sysID)
	binary.LittleEndian.PutUint32(seg[32:], uint32(segSize))
	binary.LittleEndian.PutUint32(seg[36:], 8192)
	seg[100] = byte(n)
	return seg
}

// Write writes a file, creating directories.
func Write(t testing.TB, path string, b []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// ArchiveDir is the directory holding timeline 1, log id 0 segments.
func (r Repo) ArchiveDir(pgVersion string) string {
	return filepath.Join(r.Path, "archive", r.Stanza, pgVersion+"-1", "0000000100000000")
}

// Build writes the repository under a fresh temp directory.
func Build(t testing.TB, o Options) Repo {
	t.Helper()
	o.defaults()
	root := t.TempDir()
	r := Repo{Path: root, Stanza: o.Stanza}
	ext := Ext(o.Compress)
	archive := filepath.Join(root, "archive", o.Stanza)
	Write(t, filepath.Join(archive, "archive.info"), []byte(fmt.Sprintf("[db]\ndb-id=1\ndb-system-id=%d\ndb-version=\"%s\"\n", SystemID, o.PGVersion)))
	for _, n := range o.Segments {
		sys := SystemID
		if n == o.ForeignSeg {
			sys = 42
		}
		seg := WALSegment(n, sys, o.SegSize)
		name := SegName(o.SegmentTLI, n, o.SegSize)
		Write(t, filepath.Join(archive, o.PGVersion+"-1", name[:16], name+"-"+SHA1(seg)+ext), Compress(t, o.Compress, seg))
	}

	start, stop := SegName(1, o.StartSeg, o.SegSize), SegName(1, o.StopSeg, o.SegSize)
	backup := filepath.Join(root, "backup", o.Stanza)
	content := []byte(o.PGVersion + "\n")
	stored := Compress(t, o.Compress, content)
	Write(t, filepath.Join(backup, "F1", "pg_data", "PG_VERSION"+ext), stored)
	fileEntry := fmt.Sprintf(`{"checksum":"%s","rck":"%s","size":%d}`, SHA1(content), SHA1(stored), len(content))
	if o.Bundle {
		fileEntry = fmt.Sprintf(`{"bni":1,"bno":0,"checksum":"%s","size":%d}`, SHA1(content), len(content))
	}
	compressFlag := "true"
	if o.Compress == "none" {
		compressFlag = "false"
	}
	manifest := func(label string, ref string) string {
		entry := fileEntry
		if ref != "" {
			entry = strings.Replace(entry, "{", fmt.Sprintf(`{"reference":"%s",`, ref), 1)
		}
		return fmt.Sprintf(`[backup]
backup-archive-start="%s"
backup-archive-stop="%s"
backup-label="%s"
backup-lsn-start="0/%X000028"
backup-lsn-stop="0/%X000100"

[backup:db]
db-system-id=%d
db-version="%s"

[backup:option]
option-compress=%s
option-compress-type="%s"

[target:file]
pg_data/PG_VERSION=%s
`, start, stop, label, o.StartSeg, o.StopSeg, SystemID, o.PGVersion, compressFlag, o.Compress, entry)
	}
	Write(t, filepath.Join(backup, "F1", "backup.manifest"), []byte(manifest("F1", "")))
	info := func(typ string, stopTime int, refs string) string {
		return fmt.Sprintf(`{"backup-archive-start":"%s","backup-archive-stop":"%s","backup-error":false,`+
			`"backup-lsn-start":"0/%X000028","backup-lsn-stop":"0/%X000100",%s"backup-timestamp-stop":%d,"backup-type":"%s"}`,
			start, stop, o.StartSeg, o.StopSeg, refs, stopTime, typ)
	}
	current := "F1=" + info("full", 100, "") + "\n"
	if o.WithDiff {
		Write(t, filepath.Join(backup, "F1_D1", "backup.manifest"), []byte(manifest("F1_D1", "F1")))
		current += "F1_D1=" + info("diff", 200, `"backup-reference":["F1"],`) + "\n"
	}
	Write(t, filepath.Join(backup, "backup.info"), []byte(fmt.Sprintf("[backup:current]\n%s\n[db]\ndb-id=1\ndb-system-id=%d\ndb-version=\"%s\"\n", current, SystemID, o.PGVersion)))

	if o.Retention > 0 || o.CipherPass || o.ExtraConfig != "" {
		conf := "[global]\nrepo1-path=" + root + "\n"
		if o.Retention > 0 {
			conf += fmt.Sprintf("repo1-retention-full=%d\n", o.Retention)
		}
		if o.CipherPass {
			conf += "repo1-cipher-pass=secret\n"
		}
		conf += o.ExtraConfig
		r.Config = filepath.Join(root, "pgbackrest.conf")
		Write(t, r.Config, []byte(conf))
	}
	return r
}
