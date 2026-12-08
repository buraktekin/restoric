package pgbackrest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/buraktekin/restoric/internal/assessment/evidence"
	"github.com/buraktekin/restoric/internal/collectors/pgbackrest/pgbrtest"
	"github.com/buraktekin/restoric/internal/domain"
)

type collected struct {
	rp     domain.RecoveryPoint
	backup evidence.PgbrBackup
	files  evidence.PgbrFiles
	wal    evidence.PgbrWAL
	conf   evidence.PgbrConfig
	hasCfg bool
}

func collectRepo(t *testing.T, r pgbrtest.Repo, set string) collected {
	t.Helper()
	rp, ev, err := Collect(Options{Repo: r.Path, Stanza: r.Stanza, Set: set, ConfigPath: r.Config, Now: time.Unix(0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	var c collected
	c.rp = rp
	decode := func(kind string, v any) bool {
		e, ok := ev.First(kind)
		if ok {
			if err := e.Decode(v); err != nil {
				t.Fatal(err)
			}
		}
		return ok
	}
	decode(evidence.KindPgbrBackup, &c.backup)
	decode(evidence.KindPgbrFiles, &c.files)
	decode(evidence.KindPgbrWAL, &c.wal)
	c.hasCfg = decode(evidence.KindPgbrConfig, &c.conf)
	return c
}

func TestCompressionTypes(t *testing.T) {
	for _, comp := range []string{"gz", "none"} {
		t.Run(comp, func(t *testing.T) {
			c := collectRepo(t, pgbrtest.Build(t, pgbrtest.Options{Compress: comp}), "")
			if c.files.Checked != 1 || c.files.MissingCount+c.files.MismatchCount != 0 || c.files.Unsupported != "" {
				t.Fatalf("files %+v", c.files)
			}
			for _, ch := range c.wal.Checks {
				if !ch.SHA1OK || ch.Problem != "" || ch.Unverifiable != "" || ch.SystemID != pgbrtest.SystemID {
					t.Fatalf("wal check %+v", ch)
				}
			}
		})
	}
}

func TestUnsupportedCompressionIsUnverifiableNotCorrupt(t *testing.T) {
	for _, comp := range []string{"zst", "lz4"} {
		t.Run(comp, func(t *testing.T) {
			c := collectRepo(t, pgbrtest.Build(t, pgbrtest.Options{Compress: comp}), "")
			if len(c.wal.Present) != 3 {
				t.Fatalf("segments must still be listed: %v", c.wal.Present)
			}
			for _, ch := range c.wal.Checks {
				if ch.Unverifiable == "" || ch.Problem != "" {
					t.Fatalf("want unverifiable, got %+v", ch)
				}
			}
			// Repository file checksums (rck) cover the stored bytes, so files verify.
			if c.files.MismatchCount != 0 || c.files.Checked != 1 {
				t.Fatalf("files %+v", c.files)
			}
			if c.wal.SegSizeSource != "default" {
				t.Fatalf("seg size source %q", c.wal.SegSizeSource)
			}
		})
	}
}

func TestSegmentSizeFromHeader(t *testing.T) {
	r := pgbrtest.Build(t, pgbrtest.Options{SegSize: 64 << 20, Segments: []int{62, 63, 64, 65}, StartSeg: 63})
	c := collectRepo(t, r, "")
	if c.wal.SegSize != 64<<20 || c.wal.SegSizeSource != "wal_header" {
		t.Fatalf("seg size %d from %q", c.wal.SegSize, c.wal.SegSizeSource)
	}
	want := []string{"00000001000000000000003F", "000000010000000100000000", "000000010000000100000001"}
	if strings.Join(c.wal.Present, ",") != strings.Join(want, ",") {
		t.Fatalf("present %v, want %v (segment 62 precedes the backup start)", c.wal.Present, want)
	}
}

func TestBundledRepositoryIsUnsupported(t *testing.T) {
	c := collectRepo(t, pgbrtest.Build(t, pgbrtest.Options{Bundle: true}), "")
	if !strings.Contains(c.files.Unsupported, "bundling") {
		t.Fatalf("files %+v", c.files)
	}
}

func TestDiffBackupUsesReferencedFiles(t *testing.T) {
	r := pgbrtest.Build(t, pgbrtest.Options{WithDiff: true})
	c := collectRepo(t, r, "")
	if c.backup.Label != "F1_D1" || c.backup.Type != "diff" || len(c.backup.References) != 1 {
		t.Fatalf("latest must be the diff: %+v", c.backup)
	}
	if c.files.Checked != 1 || c.files.MissingCount != 0 || c.files.MismatchCount != 0 {
		t.Fatalf("referenced file not resolved in F1: %+v", c.files)
	}
	if c.rp.ID != "demo/F1_D1" || len(c.rp.Components) < 2 {
		t.Fatalf("recovery point %+v", c.rp)
	}
	full := collectRepo(t, r, "F1")
	if full.backup.Label != "F1" || full.rp.BaseHash == c.rp.BaseHash {
		t.Fatal("explicit --set must select F1 with its own base hash")
	}
}

func TestForeignSegmentSystemID(t *testing.T) {
	c := collectRepo(t, pgbrtest.Build(t, pgbrtest.Options{ForeignSeg: 4}), "")
	if c.wal.Checks[1].SystemID != 42 || !c.wal.Checks[1].SHA1OK {
		t.Fatalf("foreign segment %+v", c.wal.Checks[1])
	}
}

func TestTimelinesAndHistory(t *testing.T) {
	r := pgbrtest.Build(t, pgbrtest.Options{})
	dir := r.ArchiveDir("16")
	seg := pgbrtest.WALSegment(6, pgbrtest.SystemID, 16<<20)
	tl2 := pgbrtest.SegName(2, 6, 16<<20)
	pgbrtest.Write(t, filepath.Join(filepath.Dir(dir), "0000000200000000", tl2+"-"+pgbrtest.SHA1(seg)+".gz"), pgbrtest.Compress(t, "gz", seg))
	pgbrtest.Write(t, filepath.Join(filepath.Dir(dir), "00000002.history"), []byte("1\t0/6000000\tno recovery target specified\n"))
	pgbrtest.Write(t, filepath.Join(dir, "000000010000000000000006.partial-0123.gz"), []byte("x"))
	pgbrtest.Write(t, filepath.Join(dir, "000000010000000000000003.00000028.backup"), []byte("x"))
	c := collectRepo(t, r, "")
	if len(c.wal.HigherTimelines) != 1 || c.wal.HigherTimelines[0] != 2 || len(c.wal.HistoryFiles) != 1 {
		t.Fatalf("timelines %+v history %+v", c.wal.HigherTimelines, c.wal.HistoryFiles)
	}
	if len(c.wal.Present) != 3 {
		t.Fatalf(".partial and .backup files must be ignored: %v", c.wal.Present)
	}
}

func TestConfig(t *testing.T) {
	c := collectRepo(t, pgbrtest.Build(t, pgbrtest.Options{Retention: 3, CipherPass: true}), "")
	if !c.hasCfg || !c.conf.Found || c.conf.RetentionFull != 3 || !c.conf.CipherPassSet {
		t.Fatalf("config %+v", c.conf)
	}
	missing := readConfig(filepath.Join(t.TempDir(), "nope.conf"))
	if missing.Found {
		t.Fatal("missing config reported as found")
	}
}

func TestManifestDisagreement(t *testing.T) {
	r := pgbrtest.Build(t, pgbrtest.Options{})
	p := filepath.Join(r.Path, "backup/demo/F1/backup.manifest")
	raw, _ := os.ReadFile(p)
	pgbrtest.Write(t, p, []byte(strings.Replace(string(raw), `backup-lsn-stop="0/3000100"`, `backup-lsn-stop="0/9000100"`, 1)))
	c := collectRepo(t, r, "")
	if c.backup.ManifestMatchesInfo || len(c.backup.ManifestProblems) != 1 || !strings.Contains(c.backup.ManifestProblems[0], "lsn-stop") {
		t.Fatalf("backup %+v", c.backup)
	}
}

func TestMissingManifest(t *testing.T) {
	r := pgbrtest.Build(t, pgbrtest.Options{})
	if err := os.Remove(filepath.Join(r.Path, "backup/demo/F1/backup.manifest")); err != nil {
		t.Fatal(err)
	}
	c := collectRepo(t, r, "")
	if c.backup.ManifestFound || c.rp.BaseHash != "" || c.files.Checked != 0 {
		t.Fatalf("backup %+v files %+v", c.backup, c.files)
	}
}

func TestCollectErrors(t *testing.T) {
	base := func(t *testing.T) pgbrtest.Repo { return pgbrtest.Build(t, pgbrtest.Options{}) }
	cases := map[string]func(t *testing.T) (pgbrtest.Repo, Options){
		"missing repository": func(t *testing.T) (pgbrtest.Repo, Options) {
			return pgbrtest.Repo{}, Options{Repo: filepath.Join(t.TempDir(), "x"), Stanza: "demo"}
		},
		"unknown stanza": func(t *testing.T) (pgbrtest.Repo, Options) {
			r := base(t)
			return r, Options{Repo: r.Path, Stanza: "other"}
		},
		"unknown set": func(t *testing.T) (pgbrtest.Repo, Options) {
			r := base(t)
			return r, Options{Repo: r.Path, Stanza: "demo", Set: "nope"}
		},
		"garbage backup.info": func(t *testing.T) (pgbrtest.Repo, Options) {
			r := base(t)
			pgbrtest.Write(t, filepath.Join(r.Path, "backup/demo/backup.info"), []byte("\x00\x01binary"))
			return r, Options{Repo: r.Path, Stanza: "demo"}
		},
		"no current backups": func(t *testing.T) (pgbrtest.Repo, Options) {
			r := base(t)
			pgbrtest.Write(t, filepath.Join(r.Path, "backup/demo/backup.info"), []byte("[db]\ndb-id=1\n"))
			return r, Options{Repo: r.Path, Stanza: "demo"}
		},
		"broken backup.info JSON": func(t *testing.T) (pgbrtest.Repo, Options) {
			r := base(t)
			pgbrtest.Write(t, filepath.Join(r.Path, "backup/demo/backup.info"), []byte("[backup:current]\nF1={not json\n[db]\ndb-id=1\n"))
			return r, Options{Repo: r.Path, Stanza: "demo"}
		},
		"missing archive.info": func(t *testing.T) (pgbrtest.Repo, Options) {
			r := base(t)
			if err := os.Remove(filepath.Join(r.Path, "archive/demo/archive.info")); err != nil {
				t.Fatal(err)
			}
			return r, Options{Repo: r.Path, Stanza: "demo"}
		},
	}
	for name, mk := range cases {
		t.Run(name, func(t *testing.T) {
			_, o := mk(t)
			o.Now = time.Unix(0, 0)
			if _, _, err := Collect(o); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestSkipFlags(t *testing.T) {
	r := pgbrtest.Build(t, pgbrtest.Options{})
	_, ev, err := Collect(Options{Repo: r.Path, Stanza: "demo", SkipFileVerify: true, SkipWALVerify: true, Now: time.Unix(0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := ev.First(evidence.KindPgbrFiles); ok {
		t.Fatal("file evidence despite --skip-file-verify")
	}
	var w evidence.PgbrWAL
	e, _ := ev.First(evidence.KindPgbrWAL)
	if err := e.Decode(&w); err != nil || len(w.Checks) != 0 || len(w.Present) != 3 {
		t.Fatalf("wal %+v", w)
	}
}

func TestINIParser(t *testing.T) {
	in := "# comment\n; also\n[a]\nk=v\n k2 = v2 \nnovalue\n\n[b:c]\nx=\"1\"\n"
	m := parseINI([]byte(in))
	if get(m, "a", "k") != "v" || get(m, "a", "k2") != "v2" || unquote(get(m, "b:c", "x")) != "1" || get(m, "a", "missing") != "" {
		t.Fatalf("parsed %+v", m)
	}
}

func FuzzParseINI(f *testing.F) {
	f.Add([]byte("[backup:current]\nF1={\"a\":1}\n[db]\ndb-id=1\n"))
	f.Add([]byte("[\n=\n[]\n"))
	f.Fuzz(func(t *testing.T, b []byte) {
		for sec, kvs := range parseINI(b) {
			for _, e := range kvs {
				if strings.ContainsAny(e.Key, "\n") || strings.Contains(sec, "\n") {
					t.Fatalf("newline leaked into %q/%q", sec, e.Key)
				}
			}
		}
	})
}
