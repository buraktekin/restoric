package report

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/buraktekin/restoric/internal/domain"
)

func sample() domain.Assessment {
	return domain.Assessment{
		RestoricVersion: "0.0.1", RulesetVersion: "r", AsOf: time.Unix(0, 0).UTC(),
		RecoveryPoint:  domain.RecoveryPoint{Family: domain.FamilyPhysical, ID: "demo/F1", Target: "end", BaseHash: "sha256:0123456789abcdef0123456789"},
		AssuranceLevel: 1, LevelName: "Present", Confidence: 0.5, Threshold: 0.99, Verdict: domain.NotReady,
		Findings: []domain.Finding{
			{RuleID: "F01", Level: 1, Result: domain.Pass, FailureMode: "missing", Explanation: "present"},
			{RuleID: "P04", Level: 2, Result: domain.Fail, FailureMode: "gap", Explanation: "WAL gap", Remedy: "take a backup"},
			{RuleID: "F03", Level: 2, Result: domain.Unknown, FailureMode: "retention", Explanation: "unknown"},
		},
		Gaps: []domain.Finding{{RuleID: "P04", Level: 2, Remedy: "take a backup"}},
	}
}

func TestTextPlainHasNoEscapes(t *testing.T) {
	var b bytes.Buffer
	if err := Text(&b, sample(), Options{}); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"NOT_READY", "50.0%", "PASS", "FAIL", " ?? ", "next steps", "take a backup", "sha256:0123456789abcdef…"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "\x1b[") {
		t.Fatal("plain output contains ANSI escapes")
	}
}

func TestTextColor(t *testing.T) {
	var b bytes.Buffer
	if err := Text(&b, sample(), Options{Color: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "\x1b[31m") || !strings.Contains(b.String(), "\x1b[32m") {
		t.Fatal("expected red and green escapes")
	}
}

func TestLowerKeepsAcronyms(t *testing.T) {
	for in, want := range map[string]string{"WAL gap": "WAL gap", "Backup missing": "backup missing", "": ""} {
		if got := lower(in); got != want {
			t.Errorf("lower(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRemediesDeduplicated(t *testing.T) {
	a := sample()
	a.Gaps = []domain.Finding{{RuleID: "F05a", Remedy: "run a drill"}, {RuleID: "F05b", Remedy: "run a drill"}}
	var b bytes.Buffer
	if err := Text(&b, a, Options{}); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(b.String(), "run a drill"); n != 1 || !strings.Contains(b.String(), "F05a+F05b") {
		t.Fatalf("remedy printed %d times:\n%s", n, b.String())
	}
}

func TestBar(t *testing.T) {
	if got := bar(0.9); strings.Count(got, "█") != 27 || strings.Count(got, "░") != 3 {
		t.Fatalf("bar(0.9) = %s", got)
	}
	if got := bar(0); strings.Count(got, "░") != barWidth {
		t.Fatalf("bar(0) = %s", got)
	}
}
