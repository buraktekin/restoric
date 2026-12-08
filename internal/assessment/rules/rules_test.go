package rules

import (
	"strings"
	"testing"
	"time"

	"github.com/buraktekin/restoric/internal/assessment/evidence"
	"github.com/buraktekin/restoric/internal/domain"
)

var at = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// ev builds an evidence item; kinds and payloads mirror the collectors.
func ev(kind string, payload any) evidence.Evidence {
	return evidence.MustNew(kind, "s", "test", "0", at, payload)
}

func ctx(items ...evidence.Evidence) Ctx {
	return Ctx{RP: domain.RecoveryPoint{BaseHash: "sha256:base"}, Ev: evidence.Set{Items: items}, Policy: DefaultPolicy(), AsOf: at}
}

type ruleCase struct {
	name     string
	rule     func(Ctx) Outcome
	c        Ctx
	want     domain.Result
	contains string
}

func runCases(t *testing.T, cases []ruleCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.rule(tc.c)
			if got.Result != tc.want {
				t.Fatalf("result = %s, want %s (%s)", got.Result, tc.want, got.Explanation)
			}
			if tc.contains != "" && !strings.Contains(got.Explanation, tc.contains) {
				t.Fatalf("explanation %q does not contain %q", got.Explanation, tc.contains)
			}
			if got.Result != domain.Pass && got.Explanation == "" {
				t.Fatal("non-pass outcome without explanation")
			}
		})
	}
}

// --- physical -------------------------------------------------------------

func backupItem(mut func(*evidence.PgbrBackup)) evidence.Evidence {
	b := evidence.PgbrBackup{Label: "F", Type: "full", InInfo: true, ArchiveStart: "000000010000000000000003",
		ArchiveStop: "000000010000000000000004", SystemID: 42, PGVersion: "16", Cipher: "none",
		ManifestFound: true, ManifestMatchesInfo: true, StopTime: 10}
	if mut != nil {
		mut(&b)
	}
	return ev(evidence.KindPgbrBackup, b)
}

func walItem(present []string, mut func(*evidence.PgbrWAL)) evidence.Evidence {
	w := evidence.PgbrWAL{SegSize: 16 << 20, BackupTimeline: 1, Present: present}
	for _, p := range present {
		w.Checks = append(w.Checks, evidence.WALSegmentCheck{Name: p, SHA1OK: true, SystemID: 42})
	}
	if mut != nil {
		mut(&w)
	}
	return ev(evidence.KindPgbrWAL, w)
}

func segs(from, to int) []string {
	var out []string
	for i := from; i <= to; i++ {
		out = append(out, "0000000100000000"+strings.ToUpper(hex8(i)))
	}
	return out
}

func hex8(i int) string {
	const digits = "0123456789abcdef"
	b := make([]byte, 8)
	for k := 7; k >= 0; k-- {
		b[k] = digits[i&15]
		i >>= 4
	}
	return string(b)
}

func envEv(installs ...evidence.PGInstall) evidence.Evidence {
	return ev(evidence.KindEnv, evidence.Env{Host: "h", Installs: installs})
}

var pg16 = evidence.PGInstall{Major: "16", Version: "16.4", BinDir: "/pg16", Extensions: []string{"amcheck", "pgcrypto"}}
var pg18 = evidence.PGInstall{Major: "18", Version: "18.1", BinDir: "/pg18", Extensions: []string{"amcheck"}}

func TestPhysicalRules(t *testing.T) {
	healthyWAL := walItem(segs(3, 7), nil)
	runCases(t, []ruleCase{
		{"F01 pass", pF01, ctx(backupItem(nil)), domain.Pass, "present"},
		{"F01 not in info", pF01, ctx(backupItem(func(b *evidence.PgbrBackup) { b.InInfo = false })), domain.Fail, "not listed"},
		{"F01 error flag", pF01, ctx(backupItem(func(b *evidence.PgbrBackup) { b.ErrorFlag = true })), domain.Fail, "flagged"},
		{"F01 no evidence", pF01, ctx(), domain.Fail, ""},

		{"P01 pass", pP01, ctx(backupItem(nil)), domain.Pass, "consistent"},
		{"P01 no manifest", pP01, ctx(backupItem(func(b *evidence.PgbrBackup) { b.ManifestFound = false })), domain.Fail, "not found"},
		{"P01 mismatch", pP01, ctx(backupItem(func(b *evidence.PgbrBackup) {
			b.ManifestMatchesInfo, b.ManifestProblems = false, []string{"lsn-stop"}
		})), domain.Fail, "disagrees"},

		{"P03 pass", pP03, ctx(backupItem(nil), healthyWAL), domain.Pass, "2 WAL segments"},
		{"P03 missing", pP03, ctx(backupItem(nil), walItem([]string{segs(3, 3)[0], segs(5, 7)[0]}, nil)), domain.Fail, "first: 000000010000000000000004"},
		{"P03 no WAL evidence", pP03, ctx(backupItem(nil)), domain.Unknown, "not inspected"},
		{"P03 invalid range", pP03, ctx(backupItem(func(b *evidence.PgbrBackup) { b.ArchiveStart = "bogus" }), healthyWAL), domain.Fail, "invalid"},

		{"P04 pass", pP04, ctx(backupItem(nil), healthyWAL), domain.Pass, "contiguous"},
		{"P04 gap", pP04, ctx(backupItem(nil), walItem(append(segs(3, 5), segs(7, 8)...), nil)), domain.Fail, "first missing: 000000010000000000000006"},
		{"P04 nothing archived", pP04, ctx(backupItem(nil), walItem(nil, nil)), domain.Fail, "no WAL"},
		{"P04 no WAL evidence", pP04, ctx(backupItem(nil)), domain.Unknown, ""},
		{"P04 crosses log id boundary", pP04, ctx(
			backupItem(func(b *evidence.PgbrBackup) {
				b.ArchiveStart, b.ArchiveStop = "0000000100000000000000FE", "0000000100000000000000FF"
			}),
			walItem([]string{"0000000100000000000000FE", "0000000100000000000000FF", "000000010000000100000000"}, nil)), domain.Pass, ""},
		{"P04 64MB segments cross log id", pP04, ctx(
			backupItem(func(b *evidence.PgbrBackup) {
				b.ArchiveStart, b.ArchiveStop = "00000001000000000000003E", "00000001000000000000003F"
			}),
			walItem([]string{"00000001000000000000003E", "00000001000000000000003F", "000000010000000100000000"},
				func(w *evidence.PgbrWAL) { w.SegSize = 64 << 20 })), domain.Pass, "(2 segments)"},
		{"P04 64MB segments, 16MB math would be wrong", pP04, ctx(
			backupItem(func(b *evidence.PgbrBackup) {
				b.ArchiveStart, b.ArchiveStop = "00000001000000000000003F", "00000001000000000000003F"
			}),
			walItem([]string{"00000001000000000000003F", "000000010000000100000001"},
				func(w *evidence.PgbrWAL) { w.SegSize = 64 << 20 })), domain.Fail, "000000010000000100000000"},

		{"P05 single timeline", pP05, ctx(healthyWAL), domain.Pass, "single timeline"},
		{"P05 later timeline", pP05, ctx(walItem(segs(3, 4), func(w *evidence.PgbrWAL) { w.HigherTimelines = []uint32{3, 2} })), domain.Unknown, "[2 3]"},
		{"P05 history missing", pP05, ctx(walItem(nil, func(w *evidence.PgbrWAL) { w.BackupTimeline = 2 })), domain.Fail, "00000002.history"},
		{"P05 history present", pP05, ctx(walItem(nil, func(w *evidence.PgbrWAL) { w.BackupTimeline, w.HistoryFiles = 2, []uint32{2} })), domain.Pass, ""},
		{"P05 no evidence", pP05, ctx(), domain.Unknown, ""},

		{"P07 pass", pP07, ctx(backupItem(nil), healthyWAL), domain.Pass, "matches in all 5"},
		{"P07 foreign cluster", pP07, ctx(backupItem(nil), walItem(segs(3, 4), func(w *evidence.PgbrWAL) { w.Checks[1].SystemID = 7 })), domain.Fail, "system id 7"},
		{"P07 checksum failure still compares header", pP07, ctx(backupItem(nil), walItem(segs(3, 4), func(w *evidence.PgbrWAL) {
			w.Checks[1].SHA1OK, w.Checks[1].Problem = false, "SHA1 mismatch"
		})), domain.Pass, ""},
		{"P07 some headers unreadable", pP07, ctx(backupItem(nil), walItem(segs(3, 4), func(w *evidence.PgbrWAL) {
			w.Checks[1] = evidence.WALSegmentCheck{Name: w.Checks[1].Name, Unverifiable: "zst"}
		})), domain.Unknown, "1 could not be read"},
		{"P07 no header readable", pP07, ctx(backupItem(nil), walItem(segs(3, 3), func(w *evidence.PgbrWAL) {
			w.Checks[0] = evidence.WALSegmentCheck{Name: w.Checks[0].Name, Unverifiable: "zst"}
		})), domain.Unknown, "no WAL header"},
		{"P07 not verified", pP07, ctx(backupItem(nil), walItem(segs(3, 3), func(w *evidence.PgbrWAL) { w.Checks = nil })), domain.Unknown, ""},

		{"P08 pass", pP08, ctx(healthyWAL), domain.Pass, "5 archived"},
		{"P08 checksum mismatch", pP08, ctx(walItem(segs(3, 4), func(w *evidence.PgbrWAL) {
			w.Checks[0].SHA1OK, w.Checks[0].Problem = false, "SHA1 mismatch"
		})), domain.Fail, "SHA1 mismatch"},
		{"P08 failure beats unverifiable", pP08, ctx(walItem(segs(3, 4), func(w *evidence.PgbrWAL) {
			w.Checks[0].Unverifiable = "zst"
			w.Checks[1].SHA1OK, w.Checks[1].Problem = false, "truncated"
		})), domain.Fail, ""},
		{"P08 unverifiable", pP08, ctx(walItem(segs(3, 4), func(w *evidence.PgbrWAL) {
			w.Checks[0] = evidence.WALSegmentCheck{Name: w.Checks[0].Name, Unverifiable: "unsupported: zst decompression not built in"}
		})), domain.Unknown, "1 of 2"},
		{"P08 skipped", pP08, ctx(walItem(segs(3, 3), func(w *evidence.PgbrWAL) { w.Checks = nil })), domain.Unknown, ""},

		{"F03 pass", pF03, ctx(backupItem(nil), ev(evidence.KindPgbrConfig, evidence.PgbrConfig{Found: true, RetentionFull: 2}),
			ev(evidence.KindPgbrBackups, evidence.PgbrBackups{Backups: []evidence.PgbrBackupRef{{Label: "F", Type: "full", StopTime: 10}, {Label: "F2", Type: "full", StopTime: 20}}})),
			domain.Pass, "expires after 1 more"},
		{"F03 diff counts its full", pF03, ctx(backupItem(func(b *evidence.PgbrBackup) { b.Label, b.Type, b.References = "D", "diff", []string{"F"} }),
			ev(evidence.KindPgbrConfig, evidence.PgbrConfig{Found: true, RetentionFull: 1}),
			ev(evidence.KindPgbrBackups, evidence.PgbrBackups{Backups: []evidence.PgbrBackupRef{{Label: "F", Type: "full", StopTime: 10}, {Label: "D", Type: "diff", StopTime: 20}}})),
			domain.Pass, "expires after 1 more"},
		{"F03 no retention", pF03, ctx(backupItem(nil), ev(evidence.KindPgbrConfig, evidence.PgbrConfig{Found: true})), domain.Fail, "not set"},
		{"F03 no config", pF03, ctx(backupItem(nil)), domain.Unknown, ""},
		{"F03 config unreadable", pF03, ctx(backupItem(nil), ev(evidence.KindPgbrConfig, evidence.PgbrConfig{Found: false})), domain.Unknown, ""},

		{"P02 pass", pP02, ctx(ev(evidence.KindPgbrFiles, evidence.PgbrFiles{Checked: 9})), domain.Pass, "all 9"},
		{"P02 missing", pP02, ctx(ev(evidence.KindPgbrFiles, evidence.PgbrFiles{Checked: 9, MissingCount: 1, Missing: []string{"a"}})), domain.Fail, "1 file(s) missing"},
		{"P02 mismatch", pP02, ctx(ev(evidence.KindPgbrFiles, evidence.PgbrFiles{Checked: 9, MismatchCount: 2})), domain.Fail, "2 corrupted"},
		{"P02 unsupported layout", pP02, ctx(ev(evidence.KindPgbrFiles, evidence.PgbrFiles{Unsupported: "bundling"})), domain.Unknown, "bundling"},
		{"P02 skipped", pP02, ctx(), domain.Unknown, ""},

		{"F02 unencrypted", pF02, ctx(backupItem(nil)), domain.Pass, "not encrypted"},
		{"F02 encrypted with key", pF02, ctx(backupItem(func(b *evidence.PgbrBackup) { b.Cipher = "aes-256-cbc" }),
			ev(evidence.KindPgbrConfig, evidence.PgbrConfig{Found: true, CipherPassSet: true})), domain.Pass, ""},
		{"F02 encrypted without key", pF02, ctx(backupItem(func(b *evidence.PgbrBackup) { b.Cipher = "aes-256-cbc" })), domain.Fail, ""},

		{"F04 pass", pF04, ctx(backupItem(nil), envEv(pg16)), domain.Pass, "16.4"},
		{"F04 major missing", pF04, ctx(backupItem(nil), envEv(pg18)), domain.Fail, "found: 18"},
		{"F04 no env", pF04, ctx(backupItem(nil)), domain.Unknown, ""},
	})
}

func TestF04TargetVersionMustMatchPhysicalMajor(t *testing.T) {
	c := ctx(backupItem(nil), envEv(pg16, pg18))
	c.Policy.TargetVersion = "18"
	if got := pF04(c); got.Result != domain.Fail || !strings.Contains(got.Explanation, "same major") {
		t.Fatalf("got %+v", got)
	}
}

// --- logical --------------------------------------------------------------

func bptr(b bool) *bool { return &b }

func dumpEv(mut func(*evidence.Dump)) evidence.Evidence {
	d := evidence.Dump{Path: "a.dump", Size: 100, Format: "custom", DumpedFromVersion: "16.4",
		TOCReadable: bptr(true), FullRead: bptr(true), ChecksumMatch: bptr(true), ChecksumFile: "a.dump.sha256"}
	if mut != nil {
		mut(&d)
	}
	return ev(evidence.KindDump, d)
}

func plain(header, footer bool) func(*evidence.Dump) {
	return func(d *evidence.Dump) {
		d.Format, d.HeaderOK, d.FooterOK, d.TOCReadable, d.FullRead = "plain", header, footer, nil, nil
	}
}

func TestLogicalRules(t *testing.T) {
	globals := ev(evidence.KindGlobals, evidence.Globals{Found: true, Roles: 3})
	runCases(t, []ruleCase{
		{"F01 pass", lF01, ctx(dumpEv(nil)), domain.Pass, "custom-format"},
		{"F01 empty", lF01, ctx(dumpEv(func(d *evidence.Dump) { d.Size = 0 })), domain.Fail, "empty"},
		{"F01 unknown format", lF01, ctx(dumpEv(func(d *evidence.Dump) { d.Format = "unknown" })), domain.Fail, "not a recognised"},
		{"F01 no evidence", lF01, ctx(), domain.Fail, ""},

		{"L01 archive TOC ok", lL01, ctx(dumpEv(nil)), domain.Pass, "table of contents"},
		{"L01 archive TOC broken", lL01, ctx(dumpEv(func(d *evidence.Dump) { d.TOCReadable, d.TOCError = bptr(false), "bad" })), domain.Fail, "bad"},
		{"L01 archive no pg_restore", lL01, ctx(dumpEv(func(d *evidence.Dump) { d.TOCReadable = nil })), domain.Unknown, ""},
		{"L01 plain complete", lL01, ctx(dumpEv(plain(true, true))), domain.Pass, "footer"},
		{"L01 plain truncated", lL01, ctx(dumpEv(plain(true, false))), domain.Fail, "truncated"},
		{"L01 plain no header", lL01, ctx(dumpEv(plain(false, true))), domain.Fail, "header"},
		{"L01 no evidence", lL01, ctx(), domain.Unknown, ""},

		{"L02 roles in dump", lL02, ctx(dumpEv(func(d *evidence.Dump) { d.ContainsRoles = true })), domain.Pass, ""},
		{"L02 globals file", lL02, ctx(dumpEv(nil), globals), domain.Pass, "3 role"},
		{"L02 globals without roles", lL02, ctx(dumpEv(nil), ev(evidence.KindGlobals, evidence.Globals{Found: true})), domain.Fail, ""},
		{"L02 globals file missing", lL02, ctx(dumpEv(nil), ev(evidence.KindGlobals, evidence.Globals{Found: false})), domain.Unknown, ""},
		{"L02 no globals", lL02, ctx(dumpEv(nil)), domain.Unknown, "no globals"},

		{"L03 same major", lL03, ctx(dumpEv(nil), envEv(pg16)), domain.Pass, "into 16"},
		{"L03 newer host picked", lL03, ctx(dumpEv(nil), envEv(pg18)), domain.Pass, "into 18"},
		{"L03 older host", lL03, ctx(dumpEv(func(d *evidence.Dump) { d.DumpedFromVersion = "18.1" }), envEv(pg16)), domain.Fail, "older 16"},
		{"L03 no version", lL03, ctx(dumpEv(func(d *evidence.Dump) { d.DumpedFromVersion = "" }), envEv(pg16)), domain.Unknown, ""},
		{"L03 no env", lL03, ctx(dumpEv(nil)), domain.Unknown, ""},

		{"L05 archive read", lL05, ctx(dumpEv(nil)), domain.Pass, "every data block"},
		{"L05 archive read fails", lL05, ctx(dumpEv(func(d *evidence.Dump) { d.FullRead, d.FullReadError = bptr(false), "EOF" })), domain.Fail, "EOF"},
		{"L05 archive skipped", lL05, ctx(dumpEv(func(d *evidence.Dump) { d.FullRead = nil })), domain.Unknown, ""},
		{"L05 plain complete", lL05, ctx(dumpEv(plain(true, true))), domain.Pass, ""},
		{"L05 plain truncated", lL05, ctx(dumpEv(plain(true, false))), domain.Fail, ""},

		{"L06 match", lL06, ctx(dumpEv(nil)), domain.Pass, "a.dump.sha256"},
		{"L06 mismatch", lL06, ctx(dumpEv(func(d *evidence.Dump) { d.ChecksumMatch = bptr(false) })), domain.Fail, ""},
		{"L06 no sidecar", lL06, ctx(dumpEv(func(d *evidence.Dump) { d.ChecksumMatch = nil })), domain.Unknown, "sidecar"},

		{"L04 no extensions", lL04, ctx(dumpEv(nil)), domain.Pass, "no extensions"},
		{"L04 available", lL04, ctx(dumpEv(func(d *evidence.Dump) { d.Extensions = []string{"pgcrypto"} }), envEv(pg16)), domain.Pass, "pgcrypto"},
		{"L04 missing", lL04, ctx(dumpEv(func(d *evidence.Dump) { d.Extensions = []string{"postgis", "pgcrypto"} }), envEv(pg16)), domain.Fail, "postgis"},
		{"L04 no env", lL04, ctx(dumpEv(func(d *evidence.Dump) { d.Extensions = []string{"pgcrypto"} })), domain.Unknown, ""},
	})
}

func TestL04UsesTargetVersion(t *testing.T) {
	c := ctx(dumpEv(func(d *evidence.Dump) { d.Extensions = []string{"pgcrypto"} }), envEv(pg16, pg18))
	if got := lL04(c); got.Result != domain.Fail {
		t.Fatalf("newest install (18) lacks pgcrypto, got %+v", got)
	}
	c.Policy.TargetVersion = "16"
	if got := lL04(c); got.Result != domain.Pass {
		t.Fatalf("target 16 has pgcrypto, got %+v", got)
	}
}

func TestL03TargetVersionNotInstalled(t *testing.T) {
	c := ctx(dumpEv(nil), envEv(pg16))
	c.Policy.TargetVersion = "18"
	if got := lL03(c); got.Result != domain.Fail {
		t.Fatalf("got %+v", got)
	}
}

// --- snapshot -------------------------------------------------------------

func setEv(mut func(*evidence.SnapshotSet)) evidence.Evidence {
	tr := true
	s := evidence.SnapshotSet{Name: "n", Method: "crash_consistent", ConsistencyGroup: &tr, PGVersion: "16",
		ExpectedRoles: []string{"data", "wal"},
		Volumes: []evidence.SnapshotVolume{
			{Role: "data", Name: "d", ID: "1", Ready: true, CreatedAt: at, Encrypted: bptr(false)},
			{Role: "wal", Name: "w", ID: "2", Ready: true, CreatedAt: at.Add(3 * time.Second), Encrypted: bptr(false)},
		}}
	if mut != nil {
		mut(&s)
	}
	return ev(evidence.KindSnapshotSet, s)
}

func TestSnapshotRules(t *testing.T) {
	runCases(t, []ruleCase{
		{"F01 pass", sF01, ctx(setEv(nil)), domain.Pass, "2 volume"},
		{"F01 empty", sF01, ctx(setEv(func(s *evidence.SnapshotSet) { s.Volumes = nil })), domain.Fail, ""},
		{"F01 unlabelled volume", sF01, ctx(setEv(func(s *evidence.SnapshotSet) { s.Volumes[0].Role = "" })), domain.Fail, "lacks"},

		{"S01 pass", sS01, ctx(setEv(nil)), domain.Pass, "data, wal"},
		{"S01 missing wal", sS01, ctx(setEv(func(s *evidence.SnapshotSet) { s.Volumes = s.Volumes[:1] })), domain.Fail, "wal"},
		{"S01 missing tablespace", sS01, ctx(setEv(func(s *evidence.SnapshotSet) { s.ExpectedRoles = append(s.ExpectedRoles, "tablespace:ts1") })), domain.Fail, "tablespace:ts1"},
		{"S01 layout unknown", sS01, ctx(setEv(func(s *evidence.SnapshotSet) { s.ExpectedRoles = nil })), domain.Unknown, ""},

		{"S02 consistency group", sS02, ctx(setEv(nil)), domain.Pass, "consistency group"},
		{"S02 backup api", sS02, ctx(setEv(func(s *evidence.SnapshotSet) { s.Method = "backup_api" })), domain.Pass, ""},
		{"S02 cold", sS02, ctx(setEv(func(s *evidence.SnapshotSet) { s.Method = "cold" })), domain.Pass, ""},
		{"S02 single volume", sS02, ctx(setEv(func(s *evidence.SnapshotSet) { s.ConsistencyGroup, s.Volumes = nil, s.Volumes[:1] })), domain.Pass, "atomic"},
		{"S02 split volumes", sS02, ctx(setEv(func(s *evidence.SnapshotSet) { s.ConsistencyGroup = nil })), domain.Fail, "3s"},
		{"S02 cg false", sS02, ctx(setEv(func(s *evidence.SnapshotSet) { s.ConsistencyGroup = bptr(false) })), domain.Fail, ""},
		{"S02 unknown method", sS02, ctx(setEv(func(s *evidence.SnapshotSet) { s.Method = "" })), domain.Unknown, ""},

		{"S05 crash consistent", sS05, ctx(setEv(nil)), domain.Pass, ""},
		{"S05 backup api needs WAL", sS05, ctx(setEv(func(s *evidence.SnapshotSet) { s.Method = "backup_api" })), domain.Unknown, ""},

		{"S03 ready", sS03, ctx(setEv(nil)), domain.Pass, ""},
		{"S03 not ready", sS03, ctx(setEv(func(s *evidence.SnapshotSet) { s.Volumes[1].Ready = false })), domain.Fail, "w (wal)"},

		{"F02 unencrypted", sF02, ctx(setEv(nil)), domain.Pass, ""},
		{"F02 key accessible", sF02, ctx(setEv(func(s *evidence.SnapshotSet) {
			for i := range s.Volumes {
				s.Volumes[i].Encrypted, s.Volumes[i].KeyAccessible = bptr(true), bptr(true)
			}
		})), domain.Pass, ""},
		{"F02 key not confirmed", sF02, ctx(setEv(func(s *evidence.SnapshotSet) { s.Volumes[0].Encrypted = bptr(true) })), domain.Fail, "d is encrypted"},
		{"F02 unknown", sF02, ctx(setEv(func(s *evidence.SnapshotSet) { s.Volumes[0].Encrypted = nil })), domain.Unknown, ""},

		{"F04 pass", sF04, ctx(setEv(nil), envEv(pg16)), domain.Pass, ""},
		{"F04 missing", sF04, ctx(setEv(nil), envEv(pg18)), domain.Fail, ""},
		{"F04 no env", sF04, ctx(setEv(nil)), domain.Unknown, ""},
	})
}

// --- drill ----------------------------------------------------------------

func drillEv(mut func(*evidence.Drill)) evidence.Evidence {
	d := evidence.Drill{SignatureValid: true, Record: evidence.DrillRecord{
		BaseHash: "sha256:base", FinishedAt: at.Add(-time.Hour), ReachedConsistency: true, AcceptedConnections: true,
		Runner:      evidence.DrillRunner{Name: "r"},
		Validations: []evidence.DrillValidation{{Check: "amcheck", Result: "pass"}, {Check: "full_read", Result: "pass"}},
	}}
	if mut != nil {
		mut(&d)
	}
	return ev(evidence.KindDrill, d)
}

func TestDrillRules(t *testing.T) {
	runCases(t, []ruleCase{
		{"F05a pass", drillRestored, ctx(drillEv(nil)), domain.Pass, "running server"},
		{"F05a none", drillRestored, ctx(), domain.Unknown, "no drill evidence"},
		{"F05a bad signature", drillRestored, ctx(drillEv(func(d *evidence.Drill) { d.SignatureValid, d.SignatureProblem = false, "mismatch" })), domain.Unknown, "mismatch"},
		{"F05a other backup", drillRestored, ctx(drillEv(func(d *evidence.Drill) { d.Record.BaseHash = "sha256:other" })), domain.Unknown, "not this recovery point"},
		{"F05a stale", drillRestored, ctx(drillEv(func(d *evidence.Drill) { d.Record.FinishedAt = at.Add(-8 * 24 * time.Hour) })), domain.Unknown, "older than"},
		{"F05a future", drillRestored, ctx(drillEv(func(d *evidence.Drill) { d.Record.FinishedAt = at.Add(time.Minute) })), domain.Unknown, "after the as-of"},
		{"F05a not consistent", drillRestored, ctx(drillEv(func(d *evidence.Drill) { d.Record.ReachedConsistency = false })), domain.Fail, ""},
		{"F05a no connections", drillRestored, ctx(drillEv(func(d *evidence.Drill) { d.Record.AcceptedConnections = false })), domain.Fail, ""},
		{"F05a newest valid wins", drillRestored, ctx(
			drillEv(func(d *evidence.Drill) {
				d.Record.ReachedConsistency = false
				d.Record.FinishedAt = at.Add(-2 * time.Hour)
			}),
			drillEv(nil)), domain.Pass, ""},

		{"F05b pass", drillValidated, ctx(drillEv(nil)), domain.Pass, "all 2"},
		{"F05b failed check", drillValidated, ctx(drillEv(func(d *evidence.Drill) { d.Record.Validations[1].Result = "fail" })), domain.Fail, "full_read"},
		{"F05b failed custom check", drillValidated, ctx(drillEv(func(d *evidence.Drill) {
			d.Record.Validations = append(d.Record.Validations, evidence.DrillValidation{Check: "custom_1", Result: "fail"})
		})), domain.Fail, "custom_1"},
		{"F05b amcheck missing", drillValidated, ctx(drillEv(func(d *evidence.Drill) { d.Record.Validations = d.Record.Validations[1:] })), domain.Unknown, "amcheck"},
		{"F05b none", drillValidated, ctx(), domain.Unknown, ""},
	})
}

func TestCatalogueIsWellFormed(t *testing.T) {
	for _, f := range []domain.Family{domain.FamilyPhysical, domain.FamilyLogical, domain.FamilySnapshot} {
		seen := map[string]bool{}
		rules := For(f)
		if len(rules) == 0 {
			t.Fatalf("%s: no rules", f)
		}
		for _, r := range rules {
			if seen[r.ID] {
				t.Errorf("%s: duplicate rule %s", f, r.ID)
			}
			seen[r.ID] = true
			if r.Level < 1 || r.Level > 5 || r.Version < 1 || r.FailureMode == "" || r.Eval == nil {
				t.Errorf("%s: malformed rule %+v", f, r)
			}
		}
		for _, need := range []string{"F05a", "F05b"} {
			if !seen[need] {
				t.Errorf("%s: missing %s", f, need)
			}
		}
	}
	if For("other") != nil {
		t.Fatal("unknown family must have no rules")
	}
}

// Every rule must be total: on empty evidence it returns an outcome, never panics.
func TestRulesHandleEmptyEvidence(t *testing.T) {
	for _, f := range []domain.Family{domain.FamilyPhysical, domain.FamilyLogical, domain.FamilySnapshot} {
		for _, r := range For(f) {
			o := r.Eval(ctx())
			if o.Result == domain.Pass && r.Level > 1 && r.ID != "L04" && r.ID != "F02" {
				t.Errorf("%s %s passes with no evidence: %s", f, r.ID, o.Explanation)
			}
		}
	}
}
