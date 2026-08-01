package domain

import (
	"errors"
	"testing"
)

func TestNewBackup(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		fingerprint Fingerprint
		wantErr     error
	}{
		{name: "valid", fingerprint: "backup-123"},
		{name: "empty fingerprint", wantErr: ErrInvalidFingerprint},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := NewBackup(tt.fingerprint)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("NewBackup() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			if got.Fingerprint != tt.fingerprint {
				t.Fatalf("Fingerprint = %q, want %q", got.Fingerprint, tt.fingerprint)
			}
			if got.Metadata == nil {
				t.Fatal("Metadata = nil, want initialized map")
			}
			if got.Artifacts == nil {
				t.Fatal("Artifacts = nil, want initialized slice")
			}
		})
	}
}

func TestBackupZeroValue(t *testing.T) {
	t.Parallel()

	var backup Backup
	if backup.Fingerprint != "" {
		t.Fatalf("Fingerprint = %q, want empty", backup.Fingerprint)
	}
	if backup.Metadata != nil {
		t.Fatalf("Metadata = %#v, want nil", backup.Metadata)
	}
	if backup.Artifacts != nil {
		t.Fatalf("Artifacts = %#v, want nil", backup.Artifacts)
	}
}
