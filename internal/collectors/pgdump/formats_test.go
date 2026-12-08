package pgdump

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/buraktekin/restoric/internal/assessment/evidence"
)

// fakePgRestore writes a stand-in pg_restore: "--list" prints a TOC, a data
// read either succeeds or fails depending on failRead.
func fakePgRestore(t *testing.T, failList, failRead bool) string {
	t.Helper()
	script := "#!/bin/sh\n"
	if failList {
		script += "echo 'pg_restore: error: input file does not appear to be a valid archive' >&2; exit 1\n"
	} else {
		script += `if [ "$1" = "--list" ]; then
cat <<'TOC'
;
; Archive created at 2026-12-08 21:00:00 CET
;     dbname: shop
;     Dumped from database version: 18.1 (Ubuntu 18.1-1.pgdg24.04+2)
;     Dumped by pg_dump version: 18.1
;
2; 3079 16385 EXTENSION - pgcrypto
3; 0 0 COMMENT - EXTENSION pgcrypto
4; 3079 16390 EXTENSION - pg_trgm
TOC
exit 0
fi
`
		if failRead {
			script += "echo 'pg_restore: error: could not read from input file: end of file' >&2; exit 1\n"
		} else {
			script += "exit 0\n"
		}
	}
	p := filepath.Join(t.TempDir(), "pg_restore")
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func dumpOf(t *testing.T, o Options) (evidence.Dump, evidence.Set) {
	t.Helper()
	o.Now = time.Unix(0, 0)
	_, set, err := Collect(o)
	if err != nil {
		t.Fatal(err)
	}
	var d evidence.Dump
	e, _ := set.First(evidence.KindDump)
	if err := e.Decode(&d); err != nil {
		t.Fatal(err)
	}
	return d, set
}

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCustomArchiveWithPgRestore(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "a.dump", "PGDMP\x01\x0e\x00payload")
	d, _ := dumpOf(t, Options{Path: p, PgRestore: fakePgRestore(t, false, false)})
	if d.Format != "custom" || d.TOCReadable == nil || !*d.TOCReadable || d.FullRead == nil || !*d.FullRead {
		t.Fatalf("dump %+v", d)
	}
	if d.DumpedFromVersion != "18.1" || strings.Join(d.Extensions, ",") != "pg_trgm,pgcrypto" {
		t.Fatalf("version %q extensions %v", d.DumpedFromVersion, d.Extensions)
	}
}

func TestCustomArchiveReadFailure(t *testing.T) {
	p := writeFile(t, t.TempDir(), "a.dump", "PGDMP\x01")
	d, _ := dumpOf(t, Options{Path: p, PgRestore: fakePgRestore(t, false, true)})
	if d.FullRead == nil || *d.FullRead || !strings.Contains(d.FullReadError, "end of file") {
		t.Fatalf("dump %+v", d)
	}
}

func TestCustomArchiveTOCFailureSkipsFullRead(t *testing.T) {
	p := writeFile(t, t.TempDir(), "a.dump", "PGDMP\x01")
	d, _ := dumpOf(t, Options{Path: p, PgRestore: fakePgRestore(t, true, false)})
	if d.TOCReadable == nil || *d.TOCReadable || d.FullRead != nil || !strings.Contains(d.TOCError, "valid archive") {
		t.Fatalf("dump %+v", d)
	}
}

func TestSkipFullRead(t *testing.T) {
	p := writeFile(t, t.TempDir(), "a.dump", "PGDMP\x01")
	d, _ := dumpOf(t, Options{Path: p, PgRestore: fakePgRestore(t, false, false), SkipFullRead: true})
	if d.FullRead != nil {
		t.Fatal("full read ran despite SkipFullRead")
	}
}

func TestNoPgRestoreLeavesTOCUnknown(t *testing.T) {
	p := writeFile(t, t.TempDir(), "a.dump", "PGDMP\x01")
	d, _ := dumpOf(t, Options{Path: p})
	if d.TOCReadable != nil || d.FullRead != nil {
		t.Fatalf("dump %+v", d)
	}
}

func TestTarFormat(t *testing.T) {
	header := make([]byte, 512)
	copy(header[257:], "ustar")
	p := writeFile(t, t.TempDir(), "a.tar", string(header))
	d, _ := dumpOf(t, Options{Path: p})
	if d.Format != "tar" {
		t.Fatalf("format %q", d.Format)
	}
}

func TestDirectoryFormatHashIsStable(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a.dir")
	writeFile(t, dir, "toc.dat", "PGDMP")
	writeFile(t, dir, "3001.dat.gz", "data")
	d1, _ := dumpOf(t, Options{Path: dir})
	d2, _ := dumpOf(t, Options{Path: dir})
	if d1.Format != "directory" || d1.SHA256 != d2.SHA256 || d1.Size != 9 {
		t.Fatalf("dir dump %+v vs %+v", d1, d2)
	}
	writeFile(t, dir, "3001.dat.gz", "DATA")
	d3, _ := dumpOf(t, Options{Path: dir})
	if d3.SHA256 == d1.SHA256 {
		t.Fatal("hash did not change with content")
	}
}

func TestDirectoryWithoutTOCIsUnknown(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "x", "y")
	d, _ := dumpOf(t, Options{Path: dir})
	if d.Format != "unknown" {
		t.Fatalf("format %q", d.Format)
	}
}

func TestSidecarDiscoveryAndExplicit(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "a.sql", body+"--\n-- PostgreSQL database dump complete\n--\n\n\\unrestrict KEY1\n")
	raw, _ := os.ReadFile(p)
	sum := sha256.Sum256(raw)
	writeFile(t, dir, "a.sql.sha256", hex.EncodeToString(sum[:])+"  a.sql\n")
	d, _ := dumpOf(t, Options{Path: p})
	if d.ChecksumMatch == nil || !*d.ChecksumMatch || !strings.HasSuffix(d.ChecksumFile, "a.sql.sha256") {
		t.Fatalf("auto sidecar %+v", d)
	}
	other := writeFile(t, dir, "custom.sum", strings.ToUpper(hex.EncodeToString(sum[:]))+"\n")
	d, _ = dumpOf(t, Options{Path: p, Checksum: other})
	if d.ChecksumMatch == nil || !*d.ChecksumMatch {
		t.Fatal("explicit, upper-case sidecar must match")
	}
	empty := writeFile(t, dir, "empty.sum", "")
	d, _ = dumpOf(t, Options{Path: p, Checksum: empty})
	if d.ChecksumMatch == nil || *d.ChecksumMatch {
		t.Fatal("empty sidecar must not match")
	}
	d, _ = dumpOf(t, Options{Path: p, Checksum: filepath.Join(dir, "missing.sum")})
	if d.ChecksumMatch == nil || *d.ChecksumMatch {
		t.Fatal("missing explicit sidecar must not match")
	}
}

func TestGlobals(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "a.dump", "PGDMP")
	g := writeFile(t, dir, "globals.sql", "CREATE ROLE a;\nALTER ROLE a;\nCREATE ROLE b;\n")
	_, set := dumpOf(t, Options{Path: p, Globals: g})
	var gl evidence.Globals
	e, ok := set.First(evidence.KindGlobals)
	if !ok || e.Decode(&gl) != nil || !gl.Found || gl.Roles != 2 {
		t.Fatalf("globals %+v", gl)
	}
	_, set = dumpOf(t, Options{Path: p, Globals: filepath.Join(dir, "missing.sql")})
	e, _ = set.First(evidence.KindGlobals)
	if e.Decode(&gl) != nil || gl.Found {
		t.Fatal("missing globals reported as found")
	}
}

func TestPlainClusterDump(t *testing.T) {
	p := writeFile(t, t.TempDir(), "all.sql", "--\n-- PostgreSQL database cluster dump\n--\n\nCREATE ROLE x;\n\n--\n-- PostgreSQL database cluster dump complete\n--\n\n")
	d, _ := dumpOf(t, Options{Path: p})
	if d.Format != "plain" || !d.HeaderOK || !d.FooterOK || !d.ContainsRoles {
		t.Fatalf("dump %+v", d)
	}
}

func TestMissingFileIsAnError(t *testing.T) {
	if _, _, err := Collect(Options{Path: filepath.Join(t.TempDir(), "nope")}); err == nil {
		t.Fatal("expected error")
	}
}

func TestFirstLine(t *testing.T) {
	if got := firstLine([]byte("  a\nb\n")); got != "a" {
		t.Fatalf("got %q", got)
	}
	if got := firstLine(nil); got != "" {
		t.Fatalf("got %q", got)
	}
}

func FuzzPlainDumpParsing(f *testing.F) {
	f.Add(body + "-- PostgreSQL database dump complete\n\\unrestrict KEY1\n")
	f.Add("\\restrict A\n\\unrestrict B\n")
	f.Add("--\n-- PostgreSQL database dump\n")
	f.Fuzz(func(t *testing.T, content string) {
		p := filepath.Join(t.TempDir(), "f.sql")
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		var d evidence.Dump
		if err := sniff(p, &d); err != nil {
			return // over-long lines are reported, not crashed on
		}
		if d.FooterOK && !strings.Contains(content, "dump complete") {
			t.Fatalf("footer accepted without completion marker: %q", content)
		}
	})
}
