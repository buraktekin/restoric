package domain

import (
	"errors"
	"testing"
)

func TestNewEvidence(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		id           EvidenceID
		evidenceType EvidenceType
		wantErr      error
	}{
		{name: "valid", id: "evidence-1", evidenceType: EvidenceTypeArtifactExists},
		{name: "empty id", evidenceType: EvidenceTypeArtifactExists, wantErr: ErrInvalidEvidence},
		{name: "unknown type", id: "evidence-1", wantErr: ErrInvalidEvidence},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := NewEvidence(tt.id, tt.evidenceType)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("NewEvidence() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			if got.ID != tt.id {
				t.Fatalf("ID = %q, want %q", got.ID, tt.id)
			}
			if got.Type != tt.evidenceType {
				t.Fatalf("Type = %v, want %v", got.Type, tt.evidenceType)
			}
			if got.Metadata == nil {
				t.Fatal("Metadata = nil, want initialized map")
			}
		})
	}
}

func TestEvidenceZeroValue(t *testing.T) {
	t.Parallel()

	var evidence Evidence
	if evidence.ID != "" {
		t.Fatalf("ID = %q, want empty", evidence.ID)
	}
	if evidence.Type != EvidenceTypeUnknown {
		t.Fatalf("Type = %v, want %v", evidence.Type, EvidenceTypeUnknown)
	}
	if evidence.Metadata != nil {
		t.Fatalf("Metadata = %#v, want nil", evidence.Metadata)
	}
}
