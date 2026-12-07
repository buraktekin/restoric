// Package engine assesses a recovery point. Assess is a pure function: no
// clock, filesystem or network access, so results are reproducible.
package engine

import (
	"sort"
	"time"

	"github.com/buraktekin/restoric/internal/assessment/evidence"
	"github.com/buraktekin/restoric/internal/assessment/rules"
	"github.com/buraktekin/restoric/internal/domain"
)

// Schema identifies the assessment report format.
const Schema = "restoric.assessment/v1"

// Assess evaluates every rule for the recovery point's family.
func Assess(rp domain.RecoveryPoint, ev evidence.Set, p rules.Policy, asOf time.Time, version string) domain.Assessment {
	ctx := rules.Ctx{RP: rp, Ev: ev, Policy: p, AsOf: asOf.UTC()}
	var findings []domain.Finding
	for _, r := range rules.For(rp.Family) {
		o := r.Eval(ctx)
		ids := append([]string(nil), o.EvidenceIDs...)
		sort.Strings(ids)
		ids = dedupe(ids)
		findings = append(findings, domain.Finding{
			RuleID: r.ID, RuleVersion: r.Version, FailureMode: r.FailureMode, Level: r.Level,
			Result: o.Result, Explanation: o.Explanation, Remedy: o.Remedy, EvidenceIDs: ids,
		})
	}
	sort.SliceStable(findings, func(i, j int) bool { return findings[i].Level < findings[j].Level })

	level := 0
	for l := 1; l < len(domain.Ceilings); l++ {
		ok := true
		for _, f := range findings {
			if f.Level <= l && f.Result != domain.Pass {
				ok = false
				break
			}
		}
		if !ok {
			break
		}
		level = l
	}
	var gaps []domain.Finding
	for _, f := range findings {
		if f.Result != domain.Pass {
			gaps = append(gaps, f)
		}
	}
	conf := domain.Ceilings[level]
	v := domain.NotReady
	if conf >= p.Threshold {
		v = domain.Ready
	}
	return domain.Assessment{
		Schema: Schema, RestoricVersion: version, RulesetVersion: rules.Version, AsOf: asOf.UTC(),
		RecoveryPoint: rp, AssuranceLevel: level, LevelName: domain.LevelNames[level],
		Confidence: conf, Threshold: p.Threshold, Verdict: v,
		Findings: findings, Gaps: gaps, EvidenceIDs: ev.IDs(),
	}
}

func dedupe(s []string) []string {
	out := s[:0]
	for i, v := range s {
		if v == "" || (i > 0 && v == s[i-1]) {
			continue
		}
		out = append(out, v)
	}
	return out
}
