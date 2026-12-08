package engine

import (
	"bytes"
	"testing"
	"time"

	"github.com/buraktekin/restoric/internal/assessment/evidence"
	"github.com/buraktekin/restoric/internal/assessment/report"
	"github.com/buraktekin/restoric/internal/assessment/rules"
	"github.com/buraktekin/restoric/internal/collectors/drill"
	"github.com/buraktekin/restoric/internal/domain"
)

var at = time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)

const base = "sha256:aaaa"

func healthy(t *testing.T) (domain.RecoveryPoint, evidence.Set) {
	t.Helper()
	var s evidence.Set
	add := func(kind string, p any) { s.Add(evidence.MustNew(kind, "x", "test", "0", at, p)) }
	add(evidence.KindPgbrBackup, evidence.PgbrBackup{Label: "F1", Type: "full", InInfo: true, ArchiveStart: "000000010000000000000003",
		ArchiveStop: "000000010000000000000003", SystemID: 42, PGVersion: "16", Cipher: "none", ManifestFound: true, ManifestMatchesInfo: true, StopTime: 10})
	add(evidence.KindPgbrBackups, evidence.PgbrBackups{Backups: []evidence.PgbrBackupRef{{Label: "F1", Type: "full", StopTime: 10}}})
	add(evidence.KindPgbrFiles, evidence.PgbrFiles{Checked: 10})
	add(evidence.KindPgbrConfig, evidence.PgbrConfig{Found: true, RetentionFull: 2})
	add(evidence.KindPgbrWAL, evidence.PgbrWAL{SegSize: 16 << 20, BackupTimeline: 1,
		Present: []string{"000000010000000000000003", "000000010000000000000004", "000000010000000000000005"},
		Checks:  []evidence.WALSegmentCheck{{Name: "000000010000000000000003", SHA1OK: true, SystemID: 42}}})
	add(evidence.KindEnv, evidence.Env{Installs: []evidence.PGInstall{{Major: "16", Version: "16.4", BinDir: "/bin"}}})
	return domain.RecoveryPoint{Family: domain.FamilyPhysical, ID: "demo/F1", BaseHash: base}, s
}

func addDrill(t *testing.T, s *evidence.Set, r evidence.DrillRecord, key []byte) {
	t.Helper()
	signed, err := drill.Sign(r, key)
	if err != nil {
		t.Fatal(err)
	}
	ok, why := drill.Verify(signed, key)
	s.Add(evidence.MustNew(evidence.KindDrill, r.BaseHash, "test", "0", at, evidence.Drill{Record: signed, SignatureValid: ok, SignatureProblem: why}))
}

func goodDrill() evidence.DrillRecord {
	return evidence.DrillRecord{Schema: drill.SchemaV1, BaseHash: base, Family: "physical", FinishedAt: at.Add(-time.Hour),
		ReachedConsistency: true, AcceptedConnections: true,
		Validations: []evidence.DrillValidation{{Check: "amcheck", Result: "pass"}, {Check: "full_read", Result: "pass"}}}
}

var key = []byte("0123456789abcdef0123")

func TestLevelsWithoutDrillStopAtThree(t *testing.T) {
	rp, s := healthy(t)
	a := Assess(rp, s, rules.DefaultPolicy(), at, "test")
	if a.AssuranceLevel != 3 || a.Confidence != 0.90 || a.Verdict != domain.NotReady {
		t.Fatalf("got level %d conf %v verdict %s; gaps %+v", a.AssuranceLevel, a.Confidence, a.Verdict, a.Gaps)
	}
}

func TestValidDrillReachesReady(t *testing.T) {
	rp, s := healthy(t)
	addDrill(t, &s, goodDrill(), key)
	a := Assess(rp, s, rules.DefaultPolicy(), at, "test")
	if a.AssuranceLevel != 5 || a.Verdict != domain.Ready {
		t.Fatalf("got level %d verdict %s gaps %+v", a.AssuranceLevel, a.Verdict, a.Gaps)
	}
}

func TestDrillCannotOutrankStructuralFailure(t *testing.T) {
	rp, s := healthy(t)
	addDrill(t, &s, goodDrill(), key)
	var gap evidence.Set
	for _, e := range s.Items {
		if e.Kind == evidence.KindPgbrWAL {
			e = evidence.MustNew(evidence.KindPgbrWAL, "x", "test", "0", at, evidence.PgbrWAL{SegSize: 16 << 20, BackupTimeline: 1,
				Present: []string{"000000010000000000000003", "000000010000000000000005"}})
		}
		gap.Add(e)
	}
	a := Assess(rp, gap, rules.DefaultPolicy(), at, "test")
	if a.AssuranceLevel != 1 || a.Verdict != domain.NotReady {
		t.Fatalf("WAL gap must cap at level 1, got %d", a.AssuranceLevel)
	}
}

func TestDrillRejections(t *testing.T) {
	cases := map[string]func(*evidence.DrillRecord, *[]byte){
		"other backup":   func(r *evidence.DrillRecord, _ *[]byte) { r.BaseHash = "sha256:bbbb" },
		"stale":          func(r *evidence.DrillRecord, _ *[]byte) { r.FinishedAt = at.Add(-8 * 24 * time.Hour) },
		"future":         func(r *evidence.DrillRecord, _ *[]byte) { r.FinishedAt = at.Add(time.Hour) },
		"failed check":   func(r *evidence.DrillRecord, _ *[]byte) { r.Validations[0].Result = "fail" },
		"missing check":  func(r *evidence.DrillRecord, _ *[]byte) { r.Validations = r.Validations[:1] },
		"no consistency": func(r *evidence.DrillRecord, _ *[]byte) { r.ReachedConsistency = false },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			rp, s := healthy(t)
			r, k := goodDrill(), key
			mutate(&r, &k)
			addDrill(t, &s, r, k)
			if a := Assess(rp, s, rules.DefaultPolicy(), at, "test"); a.Verdict == domain.Ready {
				t.Fatalf("%s: must not be READY", name)
			}
		})
	}
}

func TestDeterministicReport(t *testing.T) {
	rp, s := healthy(t)
	addDrill(t, &s, goodDrill(), key)
	var a, b bytes.Buffer
	if err := report.JSON(&a, Assess(rp, s, rules.DefaultPolicy(), at, "test")); err != nil {
		t.Fatal(err)
	}
	if err := report.JSON(&b, Assess(rp, s, rules.DefaultPolicy(), at, "test")); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Fatal("same inputs produced different reports")
	}
	var txt bytes.Buffer
	if err := report.Text(&txt, Assess(rp, s, rules.DefaultPolicy(), at, "test"), report.Options{}); err != nil || !bytes.Contains(txt.Bytes(), []byte("READY")) {
		t.Fatalf("text report: %v", err)
	}
}
