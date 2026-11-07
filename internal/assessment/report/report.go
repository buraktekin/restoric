// Package report renders assessments. JSON is the contract; text is a view.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/buraktekin/restoric/internal/domain"
)

// JSON writes the assessment as stable, indented JSON.
func JSON(w io.Writer, a domain.Assessment) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(a)
}

var mark = map[domain.Result]string{domain.Pass: "PASS", domain.Fail: "FAIL", domain.Unknown: " ?? "}

// Text writes a human-readable report.
func Text(w io.Writer, a domain.Assessment) error {
	var b strings.Builder
	rp := a.RecoveryPoint
	fmt.Fprintf(&b, "Restoric %s  ruleset %s  as of %s\n", a.RestoricVersion, a.RulesetVersion, a.AsOf.Format("2006-01-02 15:04:05Z"))
	fmt.Fprintf(&b, "Recovery point: %s %s -> %s\n", rp.Family, rp.ID, rp.Target)
	fmt.Fprintf(&b, "Base hash:      %s\n\n", rp.BaseHash)
	fmt.Fprintf(&b, "VERDICT: %s   confidence %.1f%% (threshold %.1f%%)   level %d/5 %s\n\n",
		a.Verdict, a.Confidence*100, a.Threshold*100, a.AssuranceLevel, a.LevelName)
	cur := 0
	for _, f := range a.Findings {
		if f.Level != cur {
			cur = f.Level
			fmt.Fprintf(&b, "Level %d  %s (ceiling %.1f%%)\n", cur, domain.LevelNames[cur], domain.Ceilings[cur]*100)
		}
		fmt.Fprintf(&b, "  [%s] %-4s %s\n         %s\n", mark[f.Result], f.RuleID, f.FailureMode, f.Explanation)
	}
	if len(a.Gaps) > 0 {
		b.WriteString("\nTo raise confidence:\n")
		for _, g := range a.Gaps {
			if g.Remedy != "" {
				fmt.Fprintf(&b, "  - %s (L%d): %s\n", g.RuleID, g.Level, g.Remedy)
			}
		}
	}
	b.WriteString("\nCeilings are policy (ADR-0002), not measured probabilities.\n")
	_, err := io.WriteString(w, b.String())
	return err
}
