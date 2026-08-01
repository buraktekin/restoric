// Package domain defines Restoric's core business entities.
//
// The domain package is the single source of truth for Restoric's ubiquitous
// language. It contains facts about backups, artifacts, assessments, evidence,
// findings, identities, and metadata.
//
// The package intentionally contains no infrastructure concerns. It does not
// know about JSON, YAML, SQL, PostgreSQL internals, object storage, HTTP, CLI,
// configuration, logging, persistence, or report rendering. Keeping these
// concerns out of the domain makes the business model deterministic,
// reusable, and easy to reason about.
//
// Business entities must exist only in this package. Other packages may depend
// on these types, but they must not define duplicate business entities.
package domain
