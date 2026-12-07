// Package domain defines Restoric's core entities. It has no dependencies on
// collectors, storage or I/O so that assessment logic stays pure.
package domain

import "time"

// Family is the kind of backup a recovery point is built from.
type Family string

const (
	FamilyPhysical Family = "physical"
	FamilyLogical  Family = "logical"
	FamilySnapshot Family = "snapshot"
)

// RecoveryPoint is everything needed to restore a cluster to one target.
// BaseHash binds drill evidence to the exact base artifact (ADR-0003).
type RecoveryPoint struct {
	Family     Family   `json:"family"`
	ID         string   `json:"id"`
	Target     string   `json:"target"`
	BaseHash   string   `json:"base_hash"`
	Components []string `json:"components"`
}

// Result is the outcome of one rule. Unknown never counts as pass.
type Result string

const (
	Pass    Result = "pass"
	Fail    Result = "fail"
	Unknown Result = "unknown"
)

// Finding is one rule evaluated against evidence.
type Finding struct {
	RuleID      string   `json:"rule_id"`
	RuleVersion int      `json:"rule_version"`
	FailureMode string   `json:"failure_mode"`
	Level       int      `json:"level"`
	Result      Result   `json:"result"`
	Explanation string   `json:"explanation"`
	Remedy      string   `json:"remedy,omitempty"`
	EvidenceIDs []string `json:"evidence_ids"`
}

// Verdict is the gate outcome against the policy threshold.
type Verdict string

const (
	Ready    Verdict = "READY"
	NotReady Verdict = "NOT_READY"
)

// Assessment is the reproducible result of assessing one recovery point.
type Assessment struct {
	Schema          string        `json:"schema"`
	RestoricVersion string        `json:"restoric_version"`
	RulesetVersion  string        `json:"ruleset_version"`
	AsOf            time.Time     `json:"as_of"`
	RecoveryPoint   RecoveryPoint `json:"recovery_point"`
	AssuranceLevel  int           `json:"assurance_level"`
	LevelName       string        `json:"level_name"`
	Confidence      float64       `json:"confidence"`
	Threshold       float64       `json:"threshold"`
	Verdict         Verdict       `json:"verdict"`
	Findings        []Finding     `json:"findings"`
	Gaps            []Finding     `json:"gaps"`
	EvidenceIDs     []string      `json:"evidence_ids"`
}

// LevelNames and Ceilings implement ADR-0002. Ceilings are policy, not
// measured probabilities.
var (
	LevelNames = []string{"Unknown", "Present", "Structurally sound", "Integrity verified", "Restore proven", "Data verified"}
	Ceilings   = []float64{0.00, 0.50, 0.80, 0.90, 0.97, 0.995}
)
