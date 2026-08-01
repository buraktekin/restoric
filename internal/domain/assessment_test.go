package domain

import (
	"errors"
	"testing"
)

func TestNewAssessment(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name              string
		id                AssessmentID
		backupFingerprint Fingerprint
		wantErr           error
	}{
		{name: "valid", id: "assessment-1", backupFingerprint: "backup-123"},
		{name: "empty id", backupFingerprint: "backup-123", wantErr: ErrInvalidAssessment},
		{name: "empty fingerprint", id: "assessment-1", wantErr: ErrInvalidAssessment},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := NewAssessment(tt.id, tt.backupFingerprint)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("NewAssessment() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			if got.ID != tt.id {
				t.Fatalf("ID = %q, want %q", got.ID, tt.id)
			}
			if got.BackupFingerprint != tt.backupFingerprint {
				t.Fatalf("BackupFingerprint = %q, want %q", got.BackupFingerprint, tt.backupFingerprint)
			}
			if got.Status != AssessmentStatusPending {
				t.Fatalf("Status = %v, want %v", got.Status, AssessmentStatusPending)
			}
			if got.Evidence == nil {
				t.Fatal("Evidence = nil, want initialized slice")
			}
			if got.Findings == nil {
				t.Fatal("Findings = nil, want initialized slice")
			}
		})
	}
}

func TestAssessmentZeroValue(t *testing.T) {
	t.Parallel()

	var assessment Assessment
	if assessment.ID != "" {
		t.Fatalf("ID = %q, want empty", assessment.ID)
	}
	if assessment.Status != AssessmentStatusUnknown {
		t.Fatalf("Status = %v, want %v", assessment.Status, AssessmentStatusUnknown)
	}
}
