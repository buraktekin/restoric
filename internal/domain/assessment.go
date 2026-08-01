package domain

import "time"

// AssessmentID uniquely identifies an assessment.
type AssessmentID string

// Assessment represents one assessment of one backup.
type Assessment struct {
	ID                AssessmentID
	BackupFingerprint Fingerprint
	StartedAt         time.Time
	FinishedAt        time.Time
	Status            AssessmentStatus
	Evidence          []Evidence
	Findings          []Finding
}

// NewAssessment creates an Assessment for a backup fingerprint.
func NewAssessment(id AssessmentID, backupFingerprint Fingerprint) (Assessment, error) {
	if id == "" || backupFingerprint == "" {
		return Assessment{}, ErrInvalidAssessment
	}

	return Assessment{
		ID:                id,
		BackupFingerprint: backupFingerprint,
		Status:            AssessmentStatusPending,
		Evidence:          []Evidence{},
		Findings:          []Finding{},
	}, nil
}
