package domain

import "strings"

// Fingerprint is Restoric's canonical immutable identity for a backup.
type Fingerprint string

// NewFingerprint creates a Fingerprint from a non-empty value.
func NewFingerprint(value string) (Fingerprint, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", ErrInvalidFingerprint
	}

	return Fingerprint(value), nil
}

// ExternalIdentity preserves customer-visible backup identity and context.
type ExternalIdentity struct {
	Provider   string
	Repository string
	BackupName string
	OriginalID string
	ObjectKey  string
}
