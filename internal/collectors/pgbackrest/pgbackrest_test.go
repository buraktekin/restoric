package pgbackrest

import (
	"bytes"
	"compress/gzip"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/buraktekin/restoric/internal/assessment/engine"
	"github.com/buraktekin/restoric/internal/assessment/evidence"
	"github.com/buraktekin/restoric/internal/assessment/rules"
)

const sysID = 7705468639895252357

func gz(t *testing.T, b []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sha(b []byte) string { s := sha1.Sum(b); return hex.EncodeToString(s[:]) }

func write(t *testing.T, path string, b []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// fakeRepo builds a minimal pgBackRest 2.50-format repository.
func fakeRepo(t *testing.T, segs []int) string {
	t.Helper()
	repo := t.TempDir()
	write(t, filepath.Join(repo, "archive/demo/archive.info"), []byte("[db]\ndb-id=1\ndb-version=\"16\"\n"))
	for _, n := range segs {
		seg := make([]byte, 8192)
		binary.LittleEndian.PutUint16(seg[0:], 0xD113)
		binary.LittleEndian.PutUint32(seg[4:], 1)
		binary.LittleEndian.PutUint64(seg[24:], sysID)
		seg[100] = byte(n)
		name := fmt.Sprintf("0000000100000000%08X", n)
		write(t, filepath.Join(repo, "archive/demo/16-1/0000000100000000", name+"-"+sha(seg)+".gz"), gz(t, seg))
	}
	file := gz(t, []byte("16\n"))
	write(t, filepath.Join(repo, "backup/demo/F1/pg_data/PG_VERSION.gz"), file)
	info := `{"backup-archive-start":"000000010000000000000003","backup-archive-stop":"000000010000000000000003","backup-error":false,` +
		`"backup-lsn-start":"0/3000028","backup-lsn-stop":"0/3000100","backup-timestamp-stop":100,"backup-type":"full"}`
	write(t, filepath.Join(repo, "backup/demo/backup.info"), []byte(fmt.Sprintf("[backup:current]\nF1=%s\n\n[db]\ndb-id=1\ndb-system-id=%d\ndb-version=\"16\"\n", info, uint64(sysID))))
	man := fmt.Sprintf(`[backup]
backup-archive-start="000000010000000000000003"
backup-archive-stop="000000010000000000000003"
backup-lsn-start="0/3000028"
backup-lsn-stop="0/3000100"

[backup:db]
db-system-id=%d

[backup:option]
option-compress=true
option-compress-type="gz"

[target:file]
pg_data/PG_VERSION={"checksum":"%s","rck":"%s","size":3}
`, uint64(sysID), sha([]byte("16\n")), sha(file))
	write(t, filepath.Join(repo, "backup/demo/F1/backup.manifest"), []byte(man))
	return repo
}

func collect(t *testing.T, repo string) (evidence.PgbrWAL, evidence.PgbrFiles, evidence.Set) {
	t.Helper()
	rp, set, err := Collect(Options{Repo: repo, Stanza: "demo", Now: time.Unix(0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	if rp.BaseHash == "" || rp.ID != "demo/F1" {
		t.Fatalf("recovery point %+v", rp)
	}
	var w evidence.PgbrWAL
	var f evidence.PgbrFiles
	e, _ := set.First(evidence.KindPgbrWAL)
	_ = e.Decode(&w)
	e, _ = set.First(evidence.KindPgbrFiles)
	_ = e.Decode(&f)
	return w, f, set
}

func TestHealthyRepository(t *testing.T) {
	repo := fakeRepo(t, []int{2, 3, 4, 5})
	w, f, set := collect(t, repo)
	if len(w.Present) != 3 || len(w.Checks) != 3 || !w.Checks[0].SHA1OK || w.Checks[0].SystemID != sysID {
		t.Fatalf("wal %+v", w)
	}
	if f.Checked != 1 || f.MissingCount+f.MismatchCount != 0 {
		t.Fatalf("files %+v", f)
	}
	set.Add(evidence.MustNew(evidence.KindEnv, "h", "t", "0", time.Unix(0, 0), evidence.Env{Installs: []evidence.PGInstall{{Major: "16"}}}))
	rp, _, _ := Collect(Options{Repo: repo, Stanza: "demo", Now: time.Unix(0, 0)})
	a := engine.Assess(rp, set, rules.DefaultPolicy(), time.Unix(10, 0), "t")
	// F03 is unknown without --config, so level 1 is the honest ceiling here.
	if a.AssuranceLevel != 1 {
		t.Fatalf("level %d, gaps %+v", a.AssuranceLevel, a.Gaps)
	}
}

func TestDetectsGapAndCorruption(t *testing.T) {
	repo := fakeRepo(t, []int{3, 5})
	w, _, _ := collect(t, repo)
	if len(w.Present) != 2 || w.Present[1] != "000000010000000000000005" {
		t.Fatalf("present %v", w.Present)
	}
	write(t, filepath.Join(repo, "backup/demo/F1/pg_data/PG_VERSION.gz"), gz(t, []byte("17\n")))
	_, f, _ := collect(t, repo)
	if f.MismatchCount != 1 {
		t.Fatalf("corruption not detected: %+v", f)
	}
	if err := os.Remove(filepath.Join(repo, "backup/demo/F1/pg_data/PG_VERSION.gz")); err != nil {
		t.Fatal(err)
	}
	_, f, _ = collect(t, repo)
	if f.MissingCount != 1 {
		t.Fatalf("missing file not detected: %+v", f)
	}
}

func TestSetMustExist(t *testing.T) {
	repo := fakeRepo(t, []int{3})
	if _, _, err := Collect(Options{Repo: repo, Stanza: "demo", Set: "nope", Now: time.Unix(0, 0)}); err == nil {
		t.Fatal("expected error for unknown set")
	}
}
