// Package rules holds Restoric's rule catalogue. Rules are pure functions of
// evidence, the recovery point, policy and the as-of time.
package rules

import (
	"time"

	"github.com/buraktekin/restoric/internal/assessment/evidence"
	"github.com/buraktekin/restoric/internal/domain"
)

// Version identifies the ruleset; it is printed in every report.
const Version = "2026.12-v0.0.2"

// Policy holds tunable inputs that are not evidence.
type Policy struct {
	Threshold     float64
	DrillMaxAge   time.Duration
	TargetVersion string // PostgreSQL major the restore will run on; empty = auto
}

// DefaultPolicy matches ADR-0002 defaults.
func DefaultPolicy() Policy { return Policy{Threshold: 0.99, DrillMaxAge: 7 * 24 * time.Hour} }

// Ctx is everything a rule may look at.
type Ctx struct {
	RP     domain.RecoveryPoint
	Ev     evidence.Set
	Policy Policy
	AsOf   time.Time
}

// Rule is one check that rules out one failure mode.
type Rule struct {
	ID          string
	Version     int
	FailureMode string
	Level       int
	Eval        func(Ctx) Outcome
}

// Outcome is what Eval returns; the engine turns it into a Finding.
type Outcome struct {
	Result      domain.Result
	Explanation string
	Remedy      string
	EvidenceIDs []string
}

func pass(msg string, ids ...string) Outcome {
	return Outcome{Result: domain.Pass, Explanation: msg, EvidenceIDs: ids}
}

func fail(msg, remedy string, ids ...string) Outcome {
	return Outcome{Result: domain.Fail, Explanation: msg, Remedy: remedy, EvidenceIDs: ids}
}

func unknown(msg, remedy string, ids ...string) Outcome {
	return Outcome{Result: domain.Unknown, Explanation: msg, Remedy: remedy, EvidenceIDs: ids}
}

// For returns the ruleset for a backup family.
func For(f domain.Family) []Rule {
	switch f {
	case domain.FamilyPhysical:
		return append(physical(), drill()...)
	case domain.FamilyLogical:
		return append(logical(), drill()...)
	case domain.FamilySnapshot:
		return append(snapshot(), drill()...)
	}
	return nil
}

// decode returns the first evidence of kind decoded into v.
func decode[T any](c Ctx, kind string) (T, string, bool) {
	var v T
	e, ok := c.Ev.First(kind)
	if !ok || e.Decode(&v) != nil {
		return v, "", false
	}
	return v, e.ID, true
}
