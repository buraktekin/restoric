package domain

import "time"

// ArtifactID uniquely identifies an artifact within a backup.
type ArtifactID string

// ArtifactReference identifies an artifact without loading or embedding it.
type ArtifactReference struct {
	ID   ArtifactID
	Type ArtifactType
}

// Artifact represents one physical backup artifact.
type Artifact struct {
	ID        ArtifactID
	Type      ArtifactType
	Location  string
	SizeBytes int64
	CreatedAt time.Time
	Metadata  Metadata
}

// NewArtifact creates an Artifact with a required ID and known type.
func NewArtifact(id ArtifactID, artifactType ArtifactType) (Artifact, error) {
	if id == "" || !artifactType.valid() {
		return Artifact{}, ErrInvalidArtifact
	}

	return Artifact{
		ID:       id,
		Type:     artifactType,
		Metadata: Metadata{},
	}, nil
}
