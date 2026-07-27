# Restoric

Restoric is an explainable PostgreSQL Backup Restore Readiness Assessment
Platform.

It does not perform backups.

It does not perform restores.

It evaluates PostgreSQL backup artifacts and determines whether they are likely
to be successfully restored.

Every assessment must be deterministic, evidence-based, explainable, and
reproducible.

Its purpose is to answer one question:

"Can this PostgreSQL backup be restored with confidence?"

## Vision

Restoric helps teams understand restore readiness before an incident. It should
make backup recoverability visible, auditable, and explainable.

## Mission

Build a PostgreSQL-first platform that evaluates backup artifacts, records the
evidence behind each conclusion, and produces deterministic readiness
assessments that operators can trust.

## Core Principles

- PostgreSQL-first: design decisions should serve PostgreSQL restore readiness
  before broader database concerns.
- Explainability: every conclusion must be traceable to evidence and rules.
- Deterministic behavior: the same inputs and configuration must produce the
  same outputs.
- Evidence before conclusions: assessments must collect and preserve evidence
  before deriving readiness judgments.
- Simplicity: prefer clear, boring designs over clever abstractions.
- Long-term maintainability: optimize for code that future maintainers can
  understand, test, and evolve.
- Production-quality engineering: infrastructure, tests, errors, and docs must
  be treated as part of the product.

## What Restoric Is

Restoric is a PostgreSQL backup restore readiness assessment platform. It
examines backup artifacts, evaluates them against explicit rules, and reports
whether a restore is likely to succeed with confidence.

## What Restoric Is Not

Restoric is not a backup tool. It is not a restore orchestrator. It is not a
PostgreSQL parser, database proxy, storage system, or monitoring replacement.

## Engineering Principles

- Keep implementation choices PostgreSQL-first unless an ADR justifies a wider
  abstraction.
- Prefer deterministic algorithms, stable ordering, and reproducible outputs.
- Preserve evidence used by assessment decisions.
- Keep package boundaries clear and small.
- Avoid speculative abstractions before production code needs them.
- Make failures explicit, actionable, and testable.
- Document architectural decisions that change long-term project direction.

### Backward Compatibility

Public interfaces, APIs, report formats, and evidence schemas should evolve
carefully.

Breaking changes should be avoided unless explicitly approved through an ADR.

When a breaking change is necessary, prefer additive evolution over replacement.

## Repository Workflow

- Use focused branches for changes.
- Keep commits small and reviewable.
- Run the required Make targets before opening or updating a pull request.
- Keep generated artifacts out of version control unless they are intentional
  fixtures.

## Pull Request Guidelines

- Explain the problem, approach, tests, and documentation changes.
- Link related issues when available.
- Keep infrastructure changes separate from business logic changes.
- Call out breaking changes explicitly.
- Update ADRs when a change makes or revises an architectural decision.

## Conventional Commit Guidelines

Use conventional commit prefixes where practical:

- `chore`: repository, tooling, dependency, or maintenance changes.
- `docs`: documentation-only changes.
- `test`: test-only changes.
- `feat`: user-visible functionality.
- `fix`: bug fixes.
- `refactor`: behavior-preserving code changes.

## ADR Policy

Architecture Decision Records live in `docs/adr`. Use the ADR template for
decisions that affect package boundaries, persistence, external integrations,
assessment semantics, or long-term operational behavior.

ADRs should be concise, dated, and explicit about context, decision, and
consequences.

## Coding Standards

- Write idiomatic Go.
- Keep packages cohesive and names clear.
- Prefer standard library functionality before adding dependencies.
- Add tests with behavior changes.
- Keep lint, vet, format, test, and coverage commands passing.

## Domain Rule

Business entities may only be defined inside `internal/domain`.

No other package may define duplicate business entities.

Packages outside `internal/domain` may depend on domain types when needed, but
must not recreate parallel versions of the same concepts.

## Quality Goals

- Deterministic assessments.
- Evidence-backed conclusions.
- Clear error handling.
- Reproducible test results.
- Minimal dependencies.
- Maintainable package boundaries.
- Production-ready CI and developer tooling.

## AI Coding Agent Instructions

- Do not add business logic, PostgreSQL parsing, domain entities, collectors,
  providers, APIs, or assessment behavior unless the task explicitly asks for
  them.
- Follow existing repository structure and Make targets.
- Keep changes scoped to the requested issue or review.
- Use ADRs for architectural decisions.
- Preserve deterministic behavior and evidence-first design.
- Do not duplicate business entities outside `internal/domain`.
