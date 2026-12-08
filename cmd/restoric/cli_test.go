package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/buraktekin/restoric/internal/assessment/evidence"
	"github.com/buraktekin/restoric/internal/collectors/pgbackrest/pgbrtest"
	"github.com/buraktekin/restoric/internal/domain"
)

// fakePG creates a bin dir whose postgres reports the given major and whose
// pg_config points at a share dir with the given extensions.
func fakePG(t *testing.T, major string, exts ...string) string {
	t.Helper()
	root := t.TempDir()
	bin, share := filepath.Join(root, "bin"), filepath.Join(root, "share")
	for _, d := range []string{bin, filepath.Join(share, "extension")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range exts {
		if err := os.WriteFile(filepath.Join(share, "extension", e+".control"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	scripts := map[string]string{
		"postgres":  fmt.Sprintf("#!/bin/sh\necho 'postgres (PostgreSQL) %s.3'\n", major),
		"pg_config": fmt.Sprintf("#!/bin/sh\necho '%s'\n", share),
	}
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return bin
}

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errw bytes.Buffer
	code := run(args, &out, &errw)
	return code, out.String(), errw.String()
}

func assessment(t *testing.T, out string) domain.Assessment {
	t.Helper()
	var a domain.Assessment
	if err := json.Unmarshal([]byte(out), &a); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	return a
}

func finding(a domain.Assessment, id string) domain.Finding {
	for _, f := range a.Findings {
		if f.RuleID == id {
			return f
		}
	}
	return domain.Finding{}
}

func TestAssessPgbackrestJSON(t *testing.T) {
	r := pgbrtest.Build(t, pgbrtest.Options{Retention: 2})
	pg := fakePG(t, "16")
	code, out, errs := runCLI(t, "assess", "pgbackrest", "--repo", r.Path, "--stanza", "demo", "--config", r.Config, "--pg-bin", pg, "--format", "json")
	if code != 1 {
		t.Fatalf("exit %d, stderr %s", code, errs)
	}
	a := assessment(t, out)
	if a.Schema != "restoric.assessment/v1" || a.AssuranceLevel != 3 || a.Verdict != domain.NotReady || a.Confidence != 0.90 {
		t.Fatalf("assessment level %d verdict %s conf %v gaps %+v", a.AssuranceLevel, a.Verdict, a.Confidence, a.Gaps)
	}
	if f := finding(a, "F04"); f.Result != domain.Pass || !strings.Contains(f.Explanation, "16.3") {
		t.Fatalf("F04 %+v", f)
	}
}

func TestAssessPgbackrestText(t *testing.T) {
	r := pgbrtest.Build(t, pgbrtest.Options{Retention: 2})
	code, out, _ := runCLI(t, "assess", "pgbackrest", "--repo", r.Path, "--stanza", "demo", "--config", r.Config, "--pg-bin", fakePG(t, "16"), "--color", "never")
	if code != 1 || !strings.Contains(out, "NOT_READY") || !strings.Contains(out, "level 3/5") || strings.Contains(out, "\x1b[") {
		t.Fatalf("exit %d\n%s", code, out)
	}
}

func TestDrillSignVerifyAndReady(t *testing.T) {
	t.Setenv("RESTORIC_DRILL_KEY", "test-key-0123456789abcdef")
	r := pgbrtest.Build(t, pgbrtest.Options{Retention: 2})
	pg := fakePG(t, "16")
	_, out, _ := runCLI(t, "assess", "pgbackrest", "--repo", r.Path, "--stanza", "demo", "--config", r.Config, "--pg-bin", pg, "--format", "json")
	base := assessment(t, out).RecoveryPoint.BaseHash

	dir := t.TempDir()
	rec := evidence.DrillRecord{Schema: "restoric.drill/v1", BaseHash: base, Family: "physical", Target: "end",
		StartedAt: time.Now().UTC().Add(-time.Hour).Truncate(time.Second), FinishedAt: time.Now().UTC().Add(-time.Minute).Truncate(time.Second),
		ReachedConsistency: true, AcceptedConnections: true, Runner: evidence.DrillRunner{Name: "test"},
		Validations: []evidence.DrillValidation{{Check: "amcheck", Result: "pass"}, {Check: "full_read", Result: "pass"}}}
	raw, _ := json.Marshal(rec)
	unsigned := filepath.Join(dir, "unsigned.json")
	signed := filepath.Join(dir, "signed.json")
	if err := os.WriteFile(unsigned, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := runCLI(t, "drill", "verify", "--in", unsigned); code != 2 || !strings.Contains(errs, "unsigned") {
		t.Fatalf("unsigned verify: %d %s", code, errs)
	}
	if code, _, errs := runCLI(t, "drill", "sign", "--in", unsigned, "--out", signed); code != 0 {
		t.Fatalf("sign: %s", errs)
	}
	if code, out, _ := runCLI(t, "drill", "verify", "--in", signed); code != 0 || !strings.Contains(out, "valid") {
		t.Fatalf("verify: %d %s", code, out)
	}
	if code, out, _ := runCLI(t, "drill", "sign", "--in", unsigned); code != 0 || !strings.Contains(out, "hmac-sha256:") {
		t.Fatalf("sign to stdout: %d %s", code, out)
	}

	bundle := filepath.Join(dir, "evidence.json")
	code, out, errs := runCLI(t, "assess", "pgbackrest", "--repo", r.Path, "--stanza", "demo", "--config", r.Config,
		"--pg-bin", pg, "--drill", signed, "--format", "json", "--save-evidence", bundle)
	if code != 0 {
		t.Fatalf("exit %d %s %s", code, errs, out)
	}
	if a := assessment(t, out); a.Verdict != domain.Ready || a.AssuranceLevel != 5 {
		t.Fatalf("not ready: %+v", a.Gaps)
	}

	// Replay is deterministic and reaches the same verdict.
	c1, r1, _ := runCLI(t, "replay", "--evidence", bundle, "--format", "json")
	c2, r2, _ := runCLI(t, "replay", "--evidence", bundle, "--format", "json")
	if c1 != 0 || c2 != 0 || r1 != r2 || assessment(t, r1).Verdict != domain.Ready {
		t.Fatalf("replay differs or not READY: %d %d", c1, c2)
	}
	// Replaying far in the future: the drill is stale.
	if code, out, _ := runCLI(t, "replay", "--evidence", bundle, "--format", "json", "--as-of", "2099-01-01T00:00:00Z"); code != 1 ||
		finding(assessment(t, out), "F05a").Result != domain.Unknown {
		t.Fatalf("stale replay: %d", code)
	}
	// Wrong key: drill is ignored.
	t.Setenv("RESTORIC_DRILL_KEY", "another-key-0123456789")
	if code, _, _ := runCLI(t, "assess", "pgbackrest", "--repo", r.Path, "--stanza", "demo", "--config", r.Config, "--pg-bin", pg, "--drill", signed); code != 1 {
		t.Fatalf("wrong key accepted: %d", code)
	}
}

func TestAssessDumpAndSnapshot(t *testing.T) {
	dir := t.TempDir()
	dump := filepath.Join(dir, "a.sql")
	content := "--\n-- PostgreSQL database dump\n--\n-- Dumped from database version 16.2\nCREATE ROLE r;\nSELECT 1;\n--\n-- PostgreSQL database dump complete\n--\n"
	if err := os.WriteFile(dump, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errs := runCLI(t, "assess", "dump", "--file", dump, "--pg-bin", fakePG(t, "17"), "--format", "json")
	if code != 1 {
		t.Fatalf("exit %d %s", code, errs)
	}
	a := assessment(t, out)
	if finding(a, "L01").Result != domain.Pass || finding(a, "L03").Result != domain.Pass || finding(a, "L06").Result != domain.Unknown {
		t.Fatalf("findings %+v", a.Findings)
	}

	td := "../../internal/collectors/snapshot/testdata/"
	if code, out, _ := runCLI(t, "assess", "snapshot", "--manifest", td+"missing-wal.json", "--format", "json"); code != 1 ||
		finding(assessment(t, out), "S01").Result != domain.Fail {
		t.Fatalf("snapshot manifest: %d", code)
	}
	code, out, _ = runCLI(t, "assess", "snapshot", "--k8s", td+"k8s-cnpg.json", "--backup", "pg-main-20261107",
		"--method", "cold", "--pg-version", "16", "--expect-roles", "data,wal", "--format", "json", "--pg-bin", fakePG(t, "16"))
	if code != 1 || finding(assessment(t, out), "S03").Result != domain.Fail {
		t.Fatalf("snapshot k8s: %d", code)
	}
}

func TestErrorExitCodes(t *testing.T) {
	r := pgbrtest.Build(t, pgbrtest.Options{})
	cases := [][]string{
		{},
		{"nope"},
		{"assess"},
		{"assess", "nope"},
		{"assess", "pgbackrest"},
		{"assess", "pgbackrest", "--repo", r.Path},
		{"assess", "pgbackrest", "--repo", r.Path, "--stanza", "demo", "--bogus"},
		{"assess", "pgbackrest", "--repo", r.Path, "--stanza", "demo", "--format", "xml"},
		{"assess", "pgbackrest", "--repo", r.Path, "--stanza", "demo", "--color", "rainbow"},
		{"assess", "pgbackrest", "--repo", r.Path, "--stanza", "demo", "--as-of", "yesterday"},
		{"assess", "pgbackrest", "--repo", r.Path, "--stanza", "demo", "--drill", "/nonexistent.json"},
		{"assess", "pgbackrest", "--repo", r.Path, "--stanza", "demo", "--save-evidence", "/nonexistent/dir/e.json"},
		{"assess", "dump"},
		{"assess", "dump", "--file", "/nonexistent.dump"},
		{"assess", "snapshot"},
		{"assess", "snapshot", "--manifest", "/nonexistent.json"},
		{"replay"},
		{"replay", "--evidence", "/nonexistent.json"},
		{"drill"},
		{"drill", "frob", "--in", "x"},
		{"drill", "verify", "--in", "/nonexistent.json"},
	}
	for _, args := range cases {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			if code, out, _ := runCLI(t, args...); code != 2 {
				t.Fatalf("exit %d, want 2\n%s", code, out)
			}
		})
	}
}

func TestReplayRejectsOtherSchema(t *testing.T) {
	p := filepath.Join(t.TempDir(), "b.json")
	if err := os.WriteFile(p, []byte(`{"schema":"other","items":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := runCLI(t, "replay", "--evidence", p); code != 2 || !strings.Contains(errs, "schema") {
		t.Fatalf("exit %d %s", code, errs)
	}
	if err := os.WriteFile(p, []byte(`{not json`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := runCLI(t, "replay", "--evidence", p); code != 2 {
		t.Fatalf("exit %d", code)
	}
}

func TestHelpAndVersion(t *testing.T) {
	for _, a := range [][]string{{"help"}, {"--help"}, {"-h"}} {
		if code, out, _ := runCLI(t, a...); code != 0 || !strings.Contains(out, "Exit codes") {
			t.Fatalf("%v: %d", a, code)
		}
	}
	if code, out, _ := runCLI(t, "version"); code != 0 || !strings.Contains(out, "ruleset") {
		t.Fatalf("version: %d %s", code, out)
	}
}

func TestThresholdChangesVerdictOnly(t *testing.T) {
	r := pgbrtest.Build(t, pgbrtest.Options{Retention: 2})
	pg := fakePG(t, "16")
	code, out, _ := runCLI(t, "assess", "pgbackrest", "--repo", r.Path, "--stanza", "demo", "--config", r.Config, "--pg-bin", pg, "--threshold", "0.9", "--format", "json")
	if a := assessment(t, out); code != 0 || a.Verdict != domain.Ready || a.AssuranceLevel != 3 {
		t.Fatalf("exit %d %+v", code, a)
	}
}
