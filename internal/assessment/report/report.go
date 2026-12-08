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

// Options controls the text view.
type Options struct {
	Color bool // ANSI colours; callers decide (TTY, NO_COLOR, --color)
}

// palette maps roles to ANSI sequences; all empty when colour is off.
type palette struct{ reset, bold, dim, green, red, yellow, cyan, magenta string }

func newPalette(on bool) palette {
	if !on {
		return palette{}
	}
	return palette{
		reset: "\x1b[0m", bold: "\x1b[1m", dim: "\x1b[2m", green: "\x1b[32m",
		red: "\x1b[31m", yellow: "\x1b[33m", cyan: "\x1b[36m", magenta: "\x1b[35m",
	}
}

const barWidth = 30

// bar draws a confidence bar, e.g. ███████░░░.
func bar(conf float64) string {
	n := int(conf*barWidth + 0.5)
	if n > barWidth {
		n = barWidth
	}
	return strings.Repeat("█", n) + strings.Repeat("░", barWidth-n)
}

// Text writes a human-readable report.
func Text(w io.Writer, a domain.Assessment, o Options) error {
	p := newPalette(o.Color)
	var b strings.Builder
	rp := a.RecoveryPoint

	fmt.Fprintf(&b, "%s%s▌RESTORIC%s %s%s · ruleset %s · as of %s%s\n\n",
		p.bold, p.cyan, p.reset, p.dim, a.RestoricVersion, a.RulesetVersion, a.AsOf.Format("2006-01-02 15:04:05Z"), p.reset)
	fmt.Fprintf(&b, "  %starget%s     %s %s → %s\n", p.dim, p.reset, rp.Family, rp.ID, rp.Target)
	fmt.Fprintf(&b, "  %sbase hash%s  %s\n\n", p.dim, p.reset, shortHash(rp.BaseHash))

	vc := p.red
	if a.Verdict == domain.Ready {
		vc = p.green
	}
	fmt.Fprintf(&b, "  %s%s%s%s  %s%s%s %s%.1f%%%s  %slevel %d/5 · %s · need %.0f%%%s\n\n",
		p.bold, vc, a.Verdict, p.reset, vc, bar(a.Confidence), p.reset,
		p.bold, a.Confidence*100, p.reset, p.dim, a.AssuranceLevel, a.LevelName, a.Threshold*100, p.reset)

	cur := 0
	for _, f := range a.Findings {
		if f.Level != cur {
			cur = f.Level
			reached := cur <= a.AssuranceLevel
			lc := p.dim
			tick := "·"
			if reached {
				lc, tick = p.cyan, "✓"
			}
			fmt.Fprintf(&b, "  %s%s L%d %s%s %s(up to %.1f%%)%s\n", lc, tick, cur, domain.LevelNames[cur], p.reset, p.dim, domain.Ceilings[cur]*100, p.reset)
		}
		mark, mc := "PASS", p.green
		switch f.Result {
		case domain.Fail:
			mark, mc = "FAIL", p.red
		case domain.Unknown:
			mark, mc = " ?? ", p.yellow
		}
		// Lead with what was found; the rule name says what it guards against.
		fmt.Fprintf(&b, "    %s%s%s %s%-4s%s %s\n", mc, mark, p.reset, p.bold, f.RuleID, p.reset, f.Explanation)
		fmt.Fprintf(&b, "              %sguards against: %s%s\n", p.dim, lower(f.FailureMode), p.reset)
	}
	// One line per distinct remedy, listing every rule it resolves.
	var order []string
	rulesFor := map[string][]string{}
	for _, g := range a.Gaps {
		if g.Remedy == "" {
			continue
		}
		if _, ok := rulesFor[g.Remedy]; !ok {
			order = append(order, g.Remedy)
		}
		rulesFor[g.Remedy] = append(rulesFor[g.Remedy], g.RuleID)
	}
	if len(order) > 0 {
		fmt.Fprintf(&b, "\n  %s%s▶ next steps%s\n", p.bold, p.magenta, p.reset)
		for _, r := range order {
			fmt.Fprintf(&b, "    %s%s%s %s\n", p.yellow, strings.Join(rulesFor[r], "+"), p.reset, r)
		}
	}
	fmt.Fprintf(&b, "\n  %sConfidence ceilings are policy (ADR-0002), not measured probabilities.%s\n", p.dim, p.reset)
	_, err := io.WriteString(w, b.String())
	return err
}

// lower lower-cases the first letter unless the word is an acronym (WAL).
func lower(s string) string {
	if len(s) < 2 || (s[1] >= 'A' && s[1] <= 'Z') {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func shortHash(h string) string {
	if len(h) > 7+16 {
		return h[:7+16] + "…"
	}
	return h
}
