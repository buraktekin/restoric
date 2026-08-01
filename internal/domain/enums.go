package domain

// AssessmentStatus describes the lifecycle state of an assessment record.
type AssessmentStatus int

const (
	// AssessmentStatusUnknown is the zero value for an unknown status.
	AssessmentStatusUnknown AssessmentStatus = iota
	// AssessmentStatusPending means the assessment has not started.
	AssessmentStatusPending
	// AssessmentStatusRunning means the assessment is in progress.
	AssessmentStatusRunning
	// AssessmentStatusCompleted means the assessment finished successfully.
	AssessmentStatusCompleted
	// AssessmentStatusFailed means the assessment failed before completion.
	AssessmentStatusFailed
)

// String returns the stable string representation of the assessment status.
func (s AssessmentStatus) String() string {
	switch s {
	case AssessmentStatusPending:
		return "pending"
	case AssessmentStatusRunning:
		return "running"
	case AssessmentStatusCompleted:
		return "completed"
	case AssessmentStatusFailed:
		return "failed"
	default:
		return "unknown"
	}
}

// ArtifactType describes the kind of backup artifact observed.
type ArtifactType int

const (
	// ArtifactTypeUnknown is the zero value for an unknown artifact type.
	ArtifactTypeUnknown ArtifactType = iota
	// ArtifactTypeManifest identifies a backup manifest.
	ArtifactTypeManifest
	// ArtifactTypeWALSegment identifies a WAL segment.
	ArtifactTypeWALSegment
	// ArtifactTypeControlFile identifies a PostgreSQL control file.
	ArtifactTypeControlFile
	// ArtifactTypeTablespace identifies a tablespace artifact.
	ArtifactTypeTablespace
	// ArtifactTypeConfiguration identifies a configuration artifact.
	ArtifactTypeConfiguration
	// ArtifactTypeBackupLabel identifies a backup label.
	ArtifactTypeBackupLabel
	// ArtifactTypeHistoryFile identifies a history file.
	ArtifactTypeHistoryFile
	// ArtifactTypeStorageObject identifies a storage object.
	ArtifactTypeStorageObject
)

// String returns the stable string representation of the artifact type.
func (t ArtifactType) String() string {
	switch t {
	case ArtifactTypeManifest:
		return "manifest"
	case ArtifactTypeWALSegment:
		return "wal_segment"
	case ArtifactTypeControlFile:
		return "control_file"
	case ArtifactTypeTablespace:
		return "tablespace"
	case ArtifactTypeConfiguration:
		return "configuration"
	case ArtifactTypeBackupLabel:
		return "backup_label"
	case ArtifactTypeHistoryFile:
		return "history_file"
	case ArtifactTypeStorageObject:
		return "storage_object"
	default:
		return "unknown"
	}
}

func (t ArtifactType) valid() bool {
	return t > ArtifactTypeUnknown && t <= ArtifactTypeStorageObject
}

// EvidenceType describes the kind of observed fact.
type EvidenceType int

const (
	// EvidenceTypeUnknown is the zero value for an unknown evidence type.
	EvidenceTypeUnknown EvidenceType = iota
	// EvidenceTypeArtifactExists indicates that an expected artifact exists.
	EvidenceTypeArtifactExists
	// EvidenceTypeArtifactReadable indicates that an artifact can be read.
	EvidenceTypeArtifactReadable
	// EvidenceTypeTimelineDetected indicates that a timeline was observed.
	EvidenceTypeTimelineDetected
	// EvidenceTypeRequiredWALPresent indicates that required WAL was observed.
	EvidenceTypeRequiredWALPresent
)

// String returns the stable string representation of the evidence type.
func (t EvidenceType) String() string {
	switch t {
	case EvidenceTypeArtifactExists:
		return "artifact_exists"
	case EvidenceTypeArtifactReadable:
		return "artifact_readable"
	case EvidenceTypeTimelineDetected:
		return "timeline_detected"
	case EvidenceTypeRequiredWALPresent:
		return "required_wal_present"
	default:
		return "unknown"
	}
}

func (t EvidenceType) valid() bool {
	return t > EvidenceTypeUnknown && t <= EvidenceTypeRequiredWALPresent
}

// FindingSeverity describes the impact level of a finding.
type FindingSeverity int

const (
	// FindingSeverityUnknown is the zero value for an unknown severity.
	FindingSeverityUnknown FindingSeverity = iota
	// FindingSeverityInfo describes an informational finding.
	FindingSeverityInfo
	// FindingSeverityWarning describes a warning finding.
	FindingSeverityWarning
	// FindingSeverityCritical describes a critical finding.
	FindingSeverityCritical
)

// String returns the stable string representation of the finding severity.
func (s FindingSeverity) String() string {
	switch s {
	case FindingSeverityInfo:
		return "info"
	case FindingSeverityWarning:
		return "warning"
	case FindingSeverityCritical:
		return "critical"
	default:
		return "unknown"
	}
}

func (s FindingSeverity) valid() bool {
	return s > FindingSeverityUnknown && s <= FindingSeverityCritical
}

// FindingStatus describes whether a finding is active or resolved.
type FindingStatus int

const (
	// FindingStatusUnknown is the zero value for an unknown status.
	FindingStatusUnknown FindingStatus = iota
	// FindingStatusOpen means the finding is unresolved.
	FindingStatusOpen
	// FindingStatusResolved means the finding has been resolved.
	FindingStatusResolved
	// FindingStatusAccepted means the finding is accepted as a known condition.
	FindingStatusAccepted
)

// String returns the stable string representation of the finding status.
func (s FindingStatus) String() string {
	switch s {
	case FindingStatusOpen:
		return "open"
	case FindingStatusResolved:
		return "resolved"
	case FindingStatusAccepted:
		return "accepted"
	default:
		return "unknown"
	}
}

func (s FindingStatus) valid() bool {
	return s > FindingStatusUnknown && s <= FindingStatusAccepted
}
