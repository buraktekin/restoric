# ADR 0002: Confidence is earned through assurance levels, never assumed

- Status: Proposed
- Date: 2026-11-07

## Context

The product goal is a restore confidence of at least 99%. A number that is
always 99% carries no information, and a backup tool reporting false
confidence is worse than no tool. The confidence must therefore be a
deterministic function of evidence, and 99% must be reachable only when the
evidence genuinely supports it.

## Decision

Each assessment reports an **assurance level**, derived from which failure
modes (see architecture overview) have `pass` findings. Each level has a
confidence ceiling. The reported confidence is the ceiling of the highest
level fully satisfied.

| Level | Name                 | Requires `pass` on                                             | Ceiling |
|-------|----------------------|----------------------------------------------------------------|---------|
| 0     | Unknown              | —                                                              | 0.00    |
| 1     | Present              | F01 (existence), family identity rules                         | 0.50    |
| 2     | Structurally sound   | L1 + all family structure/continuity rules (P01–P07 / L01–L04 / S01–S05), F03 | 0.80 |
| 3     | Integrity verified   | L2 + checksum verification (P02 / full-read of dump / snapshot state), F02, F04 | 0.90 |
| 4     | Restore proven       | L3 + restore drill of this exact recovery point that reached a running server (F05) | 0.97 |
| 5     | Data verified        | L4 + post-restore validation in the same drill: `amcheck` and full read (`pg_dumpall > /dev/null`) required; any custom checks supplied must also pass | 0.995 |

Rules:

- `unknown` counts as not passed. Missing evidence lowers confidence; it is
  never silently ignored.
- Every assessment lists **gaps**: the exact failing or unknown rules that
  block the next level, so the operator knows what to do to raise it.
- Drill evidence expires (default 7 days, configurable) and binds to a
  specific recovery point by content hash. It does not transfer to newer
  backups.
- Ceilings are policy, not statistics. They are versioned with the ruleset
  and printed in every report so nobody mistakes them for measured
  probabilities.
- Verdict: `READY` iff confidence ≥ policy threshold (default 0.99),
  otherwise `NOT_READY` with gaps. With the defaults, `READY` requires
  level 5.

## Consequences

- The 99% target is enforced as a gate, not printed as a promise.
- Reaching `READY` for every backup requires a drill per recovery point.
  Teams that drill only a sample will see `NOT_READY` on the rest, which is
  the honest answer.
- Ceilings can be tuned later from real drill outcome data without changing
  the evidence model.
