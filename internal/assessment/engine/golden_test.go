package engine

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/buraktekin/restoric/internal/assessment/evidence"
	"github.com/buraktekin/restoric/internal/assessment/report"
	"github.com/buraktekin/restoric/internal/assessment/rules"
	"github.com/buraktekin/restoric/internal/domain"
)

var update = flag.Bool("update", false, "rewrite golden files")

// golden compares got with testdata/name, or rewrites it with -update.
func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	p := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(p, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("%v (run: go test ./internal/assessment/engine -run Golden -update)", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s differs from golden file; if the change is intended, run with -update.\n--- got ---\n%s", name, got)
	}
}

func TestGoldenReports(t *testing.T) {
	cases := map[string]func(t *testing.T) (domain.RecoveryPoint, evidence.Set){
		"not-ready": healthy,
		"ready": func(t *testing.T) (domain.RecoveryPoint, evidence.Set) {
			rp, s := healthy(t)
			addDrill(t, &s, goodDrill(), key)
			return rp, s
		},
		"wal-gap": func(t *testing.T) (domain.RecoveryPoint, evidence.Set) {
			rp, s := healthy(t)
			var out evidence.Set
			for _, e := range s.Items {
				if e.Kind == evidence.KindPgbrWAL {
					e = evidence.MustNew(evidence.KindPgbrWAL, "x", "test", "0", at, evidence.PgbrWAL{SegSize: 16 << 20, BackupTimeline: 1,
						Present: []string{"000000010000000000000003", "000000010000000000000005"},
						Checks:  []evidence.WALSegmentCheck{{Name: "000000010000000000000003", SHA1OK: true, SystemID: 42}}})
				}
				out.Add(e)
			}
			return rp, out
		},
	}
	for name, mk := range cases {
		t.Run(name, func(t *testing.T) {
			rp, s := mk(t)
			a := Assess(rp, s, rules.DefaultPolicy(), at, "golden")
			var j, txt, col bytes.Buffer
			if err := report.JSON(&j, a); err != nil {
				t.Fatal(err)
			}
			if err := report.Text(&txt, a, report.Options{}); err != nil {
				t.Fatal(err)
			}
			if err := report.Text(&col, a, report.Options{Color: true}); err != nil {
				t.Fatal(err)
			}
			golden(t, name+".json", j.Bytes())
			golden(t, name+".txt", txt.Bytes())
			golden(t, name+".ansi", col.Bytes())
		})
	}
}
