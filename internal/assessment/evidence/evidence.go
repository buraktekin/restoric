// Package evidence defines immutable, content-addressed evidence records.
package evidence

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"time"
)

// Schema identifies the bundle format (public contract).
const Schema = "restoric.evidence/v1"

// Evidence is one observation made by a collector. ID is the SHA-256 of the
// canonical record without the ID, so identical observations share an ID.
type Evidence struct {
	ID               string          `json:"id"`
	Kind             string          `json:"kind"`
	Subject          string          `json:"subject"`
	Source           string          `json:"source"`
	CollectorVersion string          `json:"collector_version"`
	CollectedAt      time.Time       `json:"collected_at"`
	Payload          json.RawMessage `json:"payload"`
}

// New builds an evidence record and computes its ID.
func New(kind, subject, source, version string, at time.Time, payload any) (Evidence, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return Evidence{}, fmt.Errorf("evidence %s: marshal payload: %w", kind, err)
	}
	e := Evidence{Kind: kind, Subject: subject, Source: source, CollectorVersion: version, CollectedAt: at.UTC(), Payload: raw}
	canon, err := json.Marshal(e)
	if err != nil {
		return Evidence{}, err
	}
	sum := sha256.Sum256(canon)
	e.ID = "sha256:" + hex.EncodeToString(sum[:])
	return e, nil
}

// MustNew is New for payloads that are known to marshal.
func MustNew(kind, subject, source, version string, at time.Time, payload any) Evidence {
	e, err := New(kind, subject, source, version, at, payload)
	if err != nil {
		panic(err)
	}
	return e
}

// Decode unmarshals the payload into v.
func (e Evidence) Decode(v any) error { return json.Unmarshal(e.Payload, v) }

// Set is an ordered collection of evidence with lookup by kind.
type Set struct{ Items []Evidence }

// Add appends evidence.
func (s *Set) Add(e ...Evidence) { s.Items = append(s.Items, e...) }

// First returns the first evidence of a kind.
func (s Set) First(kind string) (Evidence, bool) {
	for _, e := range s.Items {
		if e.Kind == kind {
			return e, true
		}
	}
	return Evidence{}, false
}

// All returns all evidence of a kind.
func (s Set) All(kind string) []Evidence {
	var out []Evidence
	for _, e := range s.Items {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

// IDs returns all evidence IDs sorted.
func (s Set) IDs() []string {
	ids := make([]string, 0, len(s.Items))
	for _, e := range s.Items {
		ids = append(ids, e.ID)
	}
	sort.Strings(ids)
	return ids
}

// Bundle is the on-disk form used to replay an assessment.
type Bundle struct {
	Schema        string     `json:"schema"`
	RecoveryPoint any        `json:"recovery_point"`
	Items         []Evidence `json:"items"`
}

// WriteFile stores a bundle as indented JSON.
func WriteFile(path string, b Bundle) error {
	b.Schema = Schema
	raw, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o600)
}
