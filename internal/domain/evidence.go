package domain

import "time"

// EvidenceID uniquely identifies an observed fact.
type EvidenceID string

// Evidence is an observed fact, not a conclusion.
type Evidence struct {
	ID          EvidenceID
	Type        EvidenceType
	Artifact    ArtifactReference
	Description string
	Timestamp   time.Time
	Metadata    Metadata
}

// NewEvidence creates Evidence with a required ID and known evidence type.
func NewEvidence(id EvidenceID, evidenceType EvidenceType) (Evidence, error) {
	if id == "" || !evidenceType.valid() {
		return Evidence{}, ErrInvalidEvidence
	}

	return Evidence{
		ID:       id,
		Type:     evidenceType,
		Metadata: Metadata{},
	}, nil
}
