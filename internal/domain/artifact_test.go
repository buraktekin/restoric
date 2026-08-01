package domain

import (
	"errors"
	"testing"
)

func TestNewArtifact(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		id           ArtifactID
		artifactType ArtifactType
		wantErr      error
	}{
		{name: "valid", id: "artifact-1", artifactType: ArtifactTypeManifest},
		{name: "empty id", artifactType: ArtifactTypeManifest, wantErr: ErrInvalidArtifact},
		{name: "unknown type", id: "artifact-1", wantErr: ErrInvalidArtifact},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := NewArtifact(tt.id, tt.artifactType)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("NewArtifact() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			if got.ID != tt.id {
				t.Fatalf("ID = %q, want %q", got.ID, tt.id)
			}
			if got.Type != tt.artifactType {
				t.Fatalf("Type = %v, want %v", got.Type, tt.artifactType)
			}
			if got.Metadata == nil {
				t.Fatal("Metadata = nil, want initialized map")
			}
		})
	}
}

func TestArtifactZeroValue(t *testing.T) {
	t.Parallel()

	var artifact Artifact
	if artifact.ID != "" {
		t.Fatalf("ID = %q, want empty", artifact.ID)
	}
	if artifact.Type != ArtifactTypeUnknown {
		t.Fatalf("Type = %v, want %v", artifact.Type, ArtifactTypeUnknown)
	}
	if artifact.Metadata != nil {
		t.Fatalf("Metadata = %#v, want nil", artifact.Metadata)
	}
}
