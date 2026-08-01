package domain

// FindingID uniquely identifies a finding.
type FindingID string

// Finding represents a conclusion derived from evidence.
type Finding struct {
	ID                 FindingID
	Severity           FindingSeverity
	Status             FindingStatus
	Summary            string
	Description        string
	RelatedEvidenceIDs []EvidenceID
}

// NewFinding creates a Finding with required identity, severity, and status.
func NewFinding(id FindingID, severity FindingSeverity, status FindingStatus) (Finding, error) {
	if id == "" || !severity.valid() || !status.valid() {
		return Finding{}, ErrInvalidFinding
	}

	return Finding{
		ID:                 id,
		Severity:           severity,
		Status:             status,
		RelatedEvidenceIDs: []EvidenceID{},
	}, nil
}
