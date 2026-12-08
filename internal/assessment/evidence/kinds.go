package evidence

import "time"

// Evidence kinds. Each kind's payload type is part of the public evidence
// schema (restoric.evidence/v1); evolve additively.
const (
	KindPgbrBackup  = "pgbackrest.backup"
	KindPgbrFiles   = "pgbackrest.backup_files"
	KindPgbrWAL     = "pgbackrest.wal"
	KindPgbrConfig  = "pgbackrest.config"
	KindPgbrBackups = "pgbackrest.backup_list"
	KindDump        = "pgdump.file"
	KindGlobals     = "pgdump.globals"
	KindSnapshotSet = "snapshot.set"
	KindEnv         = "env.postgres"
	KindDrill       = "drill.result"
)

// PgbrBackup describes the base backup chosen for a physical recovery point.
type PgbrBackup struct {
	Repo                string   `json:"repo"`
	Stanza              string   `json:"stanza"`
	Label               string   `json:"label"`
	Type                string   `json:"type"`
	References          []string `json:"references"`
	InInfo              bool     `json:"in_backup_info"`
	ErrorFlag           bool     `json:"error_flag"`
	ArchiveStart        string   `json:"archive_start"`
	ArchiveStop         string   `json:"archive_stop"`
	LSNStart            string   `json:"lsn_start"`
	LSNStop             string   `json:"lsn_stop"`
	SystemID            uint64   `json:"system_id"`
	PGVersion           string   `json:"pg_version"`
	Cipher              string   `json:"cipher"`
	ManifestFound       bool     `json:"manifest_found"`
	ManifestSHA256      string   `json:"manifest_sha256"`
	ManifestMatchesInfo bool     `json:"manifest_matches_info"`
	ManifestProblems    []string `json:"manifest_problems"`
	StopTime            int64    `json:"stop_time"`
}

// PgbrFiles is the result of verifying every manifest file in the repository.
type PgbrFiles struct {
	Checked       int      `json:"checked"`
	MissingCount  int      `json:"missing_count"`
	MismatchCount int      `json:"mismatch_count"`
	Missing       []string `json:"missing_sample"`
	Mismatched    []string `json:"mismatched_sample"`
	Unsupported   string   `json:"unsupported,omitempty"`
}

// WALSegmentCheck is the verification result for one archived segment.
// Unverifiable is set when Restoric cannot read the segment's format (for
// example lz4 or zstd compression); that is not evidence of corruption.
type WALSegmentCheck struct {
	Name         string `json:"name"`
	SHA1OK       bool   `json:"sha1_ok"`
	SystemID     uint64 `json:"system_id"`
	Problem      string `json:"problem,omitempty"`
	Unverifiable string `json:"unverifiable,omitempty"`
}

// PgbrWAL lists archived WAL relevant to a recovery point.
type PgbrWAL struct {
	ArchiveID       string            `json:"archive_id"`
	SegSize         uint64            `json:"seg_size"`
	SegSizeSource   string            `json:"seg_size_source,omitempty"` // "wal_header" or "default"
	BackupTimeline  uint32            `json:"backup_timeline"`
	Present         []string          `json:"present"`
	Checks          []WALSegmentCheck `json:"checks"`
	HigherTimelines []uint32          `json:"higher_timelines"`
	HistoryFiles    []uint32          `json:"history_files"`
}

// PgbrConfig is what Restoric read from pgbackrest.conf.
type PgbrConfig struct {
	Path          string `json:"path"`
	Found         bool   `json:"found"`
	RetentionFull int    `json:"retention_full"`
	CipherPassSet bool   `json:"cipher_pass_set"`
}

// PgbrBackupRef is one entry of the repository's current backups.
type PgbrBackupRef struct {
	Label    string `json:"label"`
	Type     string `json:"type"`
	StopTime int64  `json:"stop_time"`
}

// PgbrBackups is the list of current backups in the repository.
type PgbrBackups struct {
	Backups []PgbrBackupRef `json:"backups"`
}

// Dump describes a logical dump file.
type Dump struct {
	Path              string   `json:"path"`
	Size              int64    `json:"size"`
	Format            string   `json:"format"`
	SHA256            string   `json:"sha256"`
	HeaderOK          bool     `json:"header_ok"`
	FooterOK          bool     `json:"footer_ok"`
	DumpedFromVersion string   `json:"dumped_from_version"`
	ContainsRoles     bool     `json:"contains_roles"`
	Extensions        []string `json:"extensions"`
	TOCReadable       *bool    `json:"toc_readable,omitempty"`
	TOCError          string   `json:"toc_error,omitempty"`
	FullRead          *bool    `json:"full_read,omitempty"`
	FullReadError     string   `json:"full_read_error,omitempty"`
	ChecksumFile      string   `json:"checksum_file,omitempty"`
	ChecksumMatch     *bool    `json:"checksum_match,omitempty"`
}

// Globals describes a pg_dumpall --globals-only file.
type Globals struct {
	Path  string `json:"path"`
	Found bool   `json:"found"`
	Roles int    `json:"roles"`
}

// SnapshotVolume is one volume snapshot in a set.
type SnapshotVolume struct {
	Role          string    `json:"role"`
	Name          string    `json:"name"`
	ID            string    `json:"id"`
	Ready         bool      `json:"ready"`
	CreatedAt     time.Time `json:"created_at"`
	Encrypted     *bool     `json:"encrypted,omitempty"`
	KeyAccessible *bool     `json:"key_accessible,omitempty"`
}

// SnapshotSet is a group of volume snapshots forming one recovery point.
type SnapshotSet struct {
	Source           string           `json:"source"`
	Cluster          string           `json:"cluster"`
	Name             string           `json:"name"`
	Method           string           `json:"method"`
	ConsistencyGroup *bool            `json:"consistency_group,omitempty"`
	PGVersion        string           `json:"pg_version"`
	ExpectedRoles    []string         `json:"expected_roles"`
	Volumes          []SnapshotVolume `json:"volumes"`
}

// PGInstall is one PostgreSQL major found on the restore host.
type PGInstall struct {
	Major      string   `json:"major"`
	BinDir     string   `json:"bin_dir"`
	Version    string   `json:"version"`
	Extensions []string `json:"extensions"`
}

// Env describes PostgreSQL binaries available on the restore host.
type Env struct {
	Host     string      `json:"host"`
	Installs []PGInstall `json:"installs"`
}

// DrillValidation is one post-restore check.
type DrillValidation struct {
	Check  string `json:"check"`
	Result string `json:"result"`
	Detail string `json:"detail,omitempty"`
}

// DrillRunner identifies the tool that performed the drill.
type DrillRunner struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// DrillRecord is the restoric.drill/v1 schema (ADR-0003). Field order is
// fixed: the HMAC signature is computed over this struct with Signature empty.
type DrillRecord struct {
	Schema              string            `json:"schema"`
	BaseHash            string            `json:"base_hash"`
	Family              string            `json:"family"`
	Target              string            `json:"target"`
	StartedAt           time.Time         `json:"started_at"`
	FinishedAt          time.Time         `json:"finished_at"`
	PGVersion           string            `json:"pg_version"`
	ReachedConsistency  bool              `json:"reached_consistency"`
	AcceptedConnections bool              `json:"accepted_connections"`
	Validations         []DrillValidation `json:"validations"`
	Runner              DrillRunner       `json:"runner"`
	Signature           string            `json:"signature"`
}

// Drill wraps a drill record with Restoric's verification of it.
type Drill struct {
	Record           DrillRecord `json:"record"`
	SignatureValid   bool        `json:"signature_valid"`
	SignatureProblem string      `json:"signature_problem,omitempty"`
}
