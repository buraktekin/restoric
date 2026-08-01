package domain

import "time"

// Backup represents one immutable PostgreSQL backup.
type Backup struct {
	Fingerprint      Fingerprint
	ExternalIdentity ExternalIdentity
	Metadata         Metadata
	Statistics       BackupStatistics
	Artifacts        []Artifact
}

// BackupStatistics contains simple observed measurements for a backup.
type BackupStatistics struct {
	ArtifactCount int
	TotalBytes    int64
	StartedAt     time.Time
	FinishedAt    time.Time
}

// NewBackup creates a Backup with a required canonical fingerprint.
func NewBackup(fingerprint Fingerprint) (Backup, error) {
	if fingerprint == "" {
		return Backup{}, ErrInvalidFingerprint
	}

	return Backup{
		Fingerprint: fingerprint,
		Metadata:    Metadata{},
		Artifacts:   []Artifact{},
	}, nil
}
