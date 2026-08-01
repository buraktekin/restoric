package domain

import (
	"errors"
	"testing"
)

func TestNewFinding(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		id       FindingID
		severity FindingSeverity
		status   FindingStatus
		wantErr  error
	}{
		{name: "valid", id: "finding-1", severity: FindingSeverityWarning, status: FindingStatusOpen},
		{name: "empty id", severity: FindingSeverityWarning, status: FindingStatusOpen, wantErr: ErrInvalidFinding},
		{name: "unknown severity", id: "finding-1", status: FindingStatusOpen, wantErr: ErrInvalidFinding},
		{name: "unknown status", id: "finding-1", severity: FindingSeverityWarning, wantErr: ErrInvalidFinding},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := NewFinding(tt.id, tt.severity, tt.status)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("NewFinding() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			if got.ID != tt.id {
				t.Fatalf("ID = %q, want %q", got.ID, tt.id)
			}
			if got.Severity != tt.severity {
				t.Fatalf("Severity = %v, want %v", got.Severity, tt.severity)
			}
			if got.Status != tt.status {
				t.Fatalf("Status = %v, want %v", got.Status, tt.status)
			}
			if got.RelatedEvidenceIDs == nil {
				t.Fatal("RelatedEvidenceIDs = nil, want initialized slice")
			}
		})
	}
}

func TestFindingZeroValue(t *testing.T) {
	t.Parallel()

	var finding Finding
	if finding.ID != "" {
		t.Fatalf("ID = %q, want empty", finding.ID)
	}
	if finding.Severity != FindingSeverityUnknown {
		t.Fatalf("Severity = %v, want %v", finding.Severity, FindingSeverityUnknown)
	}
	if finding.Status != FindingStatusUnknown {
		t.Fatalf("Status = %v, want %v", finding.Status, FindingStatusUnknown)
	}
}
