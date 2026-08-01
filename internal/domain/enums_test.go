package domain

import "testing"

func TestAssessmentStatusString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		status AssessmentStatus
		want   string
	}{
		{AssessmentStatusUnknown, "unknown"},
		{AssessmentStatusPending, "pending"},
		{AssessmentStatusRunning, "running"},
		{AssessmentStatusCompleted, "completed"},
		{AssessmentStatusFailed, "failed"},
		{AssessmentStatus(99), "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()

			if got := tt.status.String(); got != tt.want {
				t.Fatalf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestArtifactTypeString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		artifactType ArtifactType
		want         string
	}{
		{ArtifactTypeUnknown, "unknown"},
		{ArtifactTypeManifest, "manifest"},
		{ArtifactTypeWALSegment, "wal_segment"},
		{ArtifactTypeControlFile, "control_file"},
		{ArtifactTypeTablespace, "tablespace"},
		{ArtifactTypeConfiguration, "configuration"},
		{ArtifactTypeBackupLabel, "backup_label"},
		{ArtifactTypeHistoryFile, "history_file"},
		{ArtifactTypeStorageObject, "storage_object"},
		{ArtifactType(99), "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()

			if got := tt.artifactType.String(); got != tt.want {
				t.Fatalf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEvidenceTypeString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		evidenceType EvidenceType
		want         string
	}{
		{EvidenceTypeUnknown, "unknown"},
		{EvidenceTypeArtifactExists, "artifact_exists"},
		{EvidenceTypeArtifactReadable, "artifact_readable"},
		{EvidenceTypeTimelineDetected, "timeline_detected"},
		{EvidenceTypeRequiredWALPresent, "required_wal_present"},
		{EvidenceType(99), "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()

			if got := tt.evidenceType.String(); got != tt.want {
				t.Fatalf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFindingSeverityString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		severity FindingSeverity
		want     string
	}{
		{FindingSeverityUnknown, "unknown"},
		{FindingSeverityInfo, "info"},
		{FindingSeverityWarning, "warning"},
		{FindingSeverityCritical, "critical"},
		{FindingSeverity(99), "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()

			if got := tt.severity.String(); got != tt.want {
				t.Fatalf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFindingStatusString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		status FindingStatus
		want   string
	}{
		{FindingStatusUnknown, "unknown"},
		{FindingStatusOpen, "open"},
		{FindingStatusResolved, "resolved"},
		{FindingStatusAccepted, "accepted"},
		{FindingStatus(99), "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()

			if got := tt.status.String(); got != tt.want {
				t.Fatalf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}
