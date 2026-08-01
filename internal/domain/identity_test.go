package domain

import (
	"errors"
	"testing"
)

func TestNewFingerprint(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		value   string
		want    Fingerprint
		wantErr error
	}{
		{name: "valid", value: "backup-123", want: "backup-123"},
		{name: "trims whitespace", value: " backup-123 ", want: "backup-123"},
		{name: "empty", value: "", wantErr: ErrInvalidFingerprint},
		{name: "blank", value: " \t\n", wantErr: ErrInvalidFingerprint},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := NewFingerprint(tt.value)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("NewFingerprint() error = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("NewFingerprint() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFingerprintZeroValue(t *testing.T) {
	t.Parallel()

	var fingerprint Fingerprint
	if fingerprint != "" {
		t.Fatalf("zero value = %q, want empty", fingerprint)
	}
}

func TestExternalIdentityZeroValue(t *testing.T) {
	t.Parallel()

	var identity ExternalIdentity
	if identity.Provider != "" ||
		identity.Repository != "" ||
		identity.BackupName != "" ||
		identity.OriginalID != "" ||
		identity.ObjectKey != "" {
		t.Fatalf("zero value = %#v, want empty fields", identity)
	}
}
