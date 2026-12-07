package rules

import (
	"fmt"
	"strings"

	"github.com/buraktekin/restoric/internal/assessment/evidence"
)

// drill returns the F05 rules shared by every family (ADR-0003).
func drill() []Rule {
	return []Rule{
		{ID: "F05a", Version: 1, Level: 4, FailureMode: "Restore never proven for this recovery point", Eval: drillRestored},
		{ID: "F05b", Version: 1, Level: 5, FailureMode: "Restored data never validated", Eval: drillValidated},
	}
}

const drillRemedy = "Run a restore drill of this exact base artifact (see scripts/drill-pgbackrest.sh) and pass its signed record with --drill."

// validDrill returns the newest drill record that is bound, signed and fresh.
func validDrill(c Ctx) (evidence.DrillRecord, string, string) {
	var reasons []string
	var best evidence.DrillRecord
	bestID := ""
	for _, e := range c.Ev.All(evidence.KindDrill) {
		var d evidence.Drill
		if e.Decode(&d) != nil {
			reasons = append(reasons, "unreadable drill evidence")
			continue
		}
		r := d.Record
		switch {
		case !d.SignatureValid:
			reasons = append(reasons, "signature invalid: "+d.SignatureProblem)
		case r.BaseHash != c.RP.BaseHash:
			reasons = append(reasons, fmt.Sprintf("drill was for %s, not this recovery point", short(r.BaseHash)))
		case r.FinishedAt.After(c.AsOf):
			reasons = append(reasons, "drill finished after the as-of time")
		case c.AsOf.Sub(r.FinishedAt) > c.Policy.DrillMaxAge:
			reasons = append(reasons, fmt.Sprintf("drill is older than %s", c.Policy.DrillMaxAge))
		default:
			if bestID == "" || r.FinishedAt.After(best.FinishedAt) {
				best, bestID = r, e.ID
			}
		}
	}
	if bestID == "" {
		if len(reasons) == 0 {
			return best, "", "no drill evidence supplied"
		}
		return best, "", "no usable drill evidence: " + strings.Join(reasons, "; ")
	}
	return best, bestID, ""
}

func drillRestored(c Ctx) Outcome {
	r, id, why := validDrill(c)
	if id == "" {
		return unknown(why, drillRemedy)
	}
	if !r.ReachedConsistency || !r.AcceptedConnections {
		return fail("drill restore did not reach a consistent, connectable server", "Investigate the drill logs; the recovery point is not restorable as-is.", id)
	}
	return pass(fmt.Sprintf("signed drill by %s at %s restored to a running server (target %s)", r.Runner.Name, r.FinishedAt.Format("2006-01-02T15:04Z"), r.Target), id)
}

// requiredValidations must all pass for level 5.
var requiredValidations = []string{"amcheck", "full_read"}

func drillValidated(c Ctx) Outcome {
	r, id, why := validDrill(c)
	if id == "" {
		return unknown(why, drillRemedy)
	}
	seen := map[string]string{}
	for _, v := range r.Validations {
		seen[v.Check] = v.Result
		if v.Result != "pass" {
			return fail(fmt.Sprintf("post-restore check %q failed: %s", v.Check, v.Detail), "Investigate the failing check; until it is explained, treat this recovery point as unproven.", id)
		}
	}
	for _, need := range requiredValidations {
		if _, ok := seen[need]; !ok {
			return unknown(fmt.Sprintf("drill did not run required check %q", need), "Enable amcheck and a full read (pg_dumpall to /dev/null) in the drill.", id)
		}
	}
	return pass(fmt.Sprintf("all %d post-restore checks passed (%s)", len(r.Validations), checkNames(r.Validations)), id)
}

func checkNames(v []evidence.DrillValidation) string {
	n := make([]string, len(v))
	for i := range v {
		n[i] = v[i].Check
	}
	return strings.Join(n, ", ")
}

func short(h string) string {
	h = strings.TrimPrefix(h, "sha256:")
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

// targetInstall finds the PostgreSQL install a restore would use.
func targetInstall(c Ctx, need string) (evidence.PGInstall, string, string) {
	env, id, ok := decode[evidence.Env](c, evidence.KindEnv)
	if !ok {
		return evidence.PGInstall{}, "", "no restore-host evidence collected"
	}
	want := need
	if c.Policy.TargetVersion != "" {
		want = c.Policy.TargetVersion
	}
	for _, in := range env.Installs {
		if in.Major == want {
			return in, id, ""
		}
	}
	majors := make([]string, 0, len(env.Installs))
	for _, in := range env.Installs {
		majors = append(majors, in.Major)
	}
	return evidence.PGInstall{}, id, fmt.Sprintf("PostgreSQL %s binaries not found on restore host (found: %s)", want, strings.Join(majors, ", "))
}
