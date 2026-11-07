package rules

import (
	"fmt"
	"strings"
	"time"

	"github.com/buraktekin/restoric/internal/assessment/evidence"
)

func snapshot() []Rule {
	return []Rule{
		{ID: "F01", Version: 1, Level: 1, FailureMode: "Snapshot set empty or incomplete metadata", Eval: sF01},
		{ID: "S01", Version: 1, Level: 2, FailureMode: "Not all volumes captured", Eval: sS01},
		{ID: "S02", Version: 1, Level: 2, FailureMode: "Volumes not captured at one consistent point", Eval: sS02},
		{ID: "S05", Version: 1, Level: 2, FailureMode: "WAL needed after snapshot not covered", Eval: sS05},
		{ID: "S03", Version: 1, Level: 3, FailureMode: "Snapshot not complete or not ready", Eval: sS03},
		{ID: "F02", Version: 1, Level: 3, FailureMode: "Encryption key unavailable to restore", Eval: sF02},
		{ID: "F04", Version: 1, Level: 3, FailureMode: "Matching PostgreSQL binaries unavailable", Eval: sF04},
	}
}

func set(c Ctx) (evidence.SnapshotSet, string, bool) {
	return decode[evidence.SnapshotSet](c, evidence.KindSnapshotSet)
}

func sF01(c Ctx) Outcome {
	s, id, ok := set(c)
	if !ok || len(s.Volumes) == 0 {
		return fail("snapshot set contains no volumes", "Check the snapshot selector (cluster / backup name).", id)
	}
	for _, v := range s.Volumes {
		if v.ID == "" || v.Role == "" {
			return fail(fmt.Sprintf("volume snapshot %q lacks an id or role", v.Name), "Label snapshots with their volume role.", id)
		}
	}
	return pass(fmt.Sprintf("%d volume snapshot(s) in set %s", len(s.Volumes), s.Name), id)
}

func sS01(c Ctx) Outcome {
	s, id, ok := set(c)
	if !ok {
		return unknown("no snapshot set", "")
	}
	if len(s.ExpectedRoles) == 0 {
		return unknown("expected volume layout unknown; cannot prove pg_wal and tablespaces were captured", "Pass --expect-roles (e.g. data,wal,tablespace:ts1) or list expected_roles in the manifest.", id)
	}
	have := map[string]bool{}
	for _, v := range s.Volumes {
		have[v.Role] = true
	}
	var miss []string
	for _, r := range s.ExpectedRoles {
		if !have[r] {
			miss = append(miss, r)
		}
	}
	if len(miss) > 0 {
		return fail("volumes missing from snapshot set: "+strings.Join(miss, ", "), "A restore from this set will start without these volumes and fail or lose data. Snapshot every PostgreSQL volume.", id)
	}
	return pass("all expected volumes captured: "+strings.Join(s.ExpectedRoles, ", "), id)
}

func sS02(c Ctx) Outcome {
	s, id, ok := set(c)
	if !ok {
		return unknown("no snapshot set", "")
	}
	switch s.Method {
	case "backup_api":
		return pass("taken inside pg_backup_start/pg_backup_stop; WAL replay makes it consistent", id)
	case "cold":
		return pass("taken with PostgreSQL stopped (cold snapshot)", id)
	case "crash_consistent":
		if len(s.Volumes) == 1 {
			return pass("single-volume crash-consistent snapshot is atomic", id)
		}
		if s.ConsistencyGroup != nil && *s.ConsistencyGroup {
			return pass(fmt.Sprintf("%d volumes captured atomically in one consistency group", len(s.Volumes)), id)
		}
		lo, hi := s.Volumes[0].CreatedAt, s.Volumes[0].CreatedAt
		for _, v := range s.Volumes {
			if v.CreatedAt.Before(lo) {
				lo = v.CreatedAt
			}
			if v.CreatedAt.After(hi) {
				hi = v.CreatedAt
			}
		}
		return fail(fmt.Sprintf("%d volumes snapshotted separately (spread %s) without a consistency group or backup API", len(s.Volumes), hi.Sub(lo).Round(time.Millisecond)),
			"Crash recovery across independently timed volumes can corrupt data. Use a consistency group, pg_backup_start/stop, or a cold snapshot.", id)
	}
	return unknown(fmt.Sprintf("snapshot method %q unknown", s.Method), "Declare method: backup_api, crash_consistent or cold.", id)
}

func sS05(c Ctx) Outcome {
	s, id, ok := set(c)
	if !ok {
		return unknown("no snapshot set", "")
	}
	if s.Method == "backup_api" {
		return unknown("online snapshot needs WAL from backup start to stop; v0.0.1 cannot inspect that archive yet", "Assess the WAL archive separately (e.g. restoric assess pgbackrest) until this is supported.", id)
	}
	return pass("crash-consistent or cold snapshot restores without archived WAL", id)
}

func sS03(c Ctx) Outcome {
	s, id, ok := set(c)
	if !ok {
		return unknown("no snapshot set", "")
	}
	for _, v := range s.Volumes {
		if !v.Ready {
			return fail(fmt.Sprintf("snapshot %s (%s) is not ready to use", v.Name, v.Role), "Wait for completion or retake the snapshot.", id)
		}
	}
	return pass("every snapshot reports ready-to-use", id)
}

func sF02(c Ctx) Outcome {
	s, id, ok := set(c)
	if !ok {
		return unknown("no snapshot set", "")
	}
	for _, v := range s.Volumes {
		if v.Encrypted == nil {
			return unknown(fmt.Sprintf("encryption status of %s unknown", v.Name), "Record encrypted / key_accessible in the snapshot manifest.", id)
		}
		if *v.Encrypted && (v.KeyAccessible == nil || !*v.KeyAccessible) {
			return fail(fmt.Sprintf("%s is encrypted and the restore principal's key access is not confirmed", v.Name), "Grant and test KMS decrypt for the restore role.", id)
		}
	}
	return pass("encryption keys available (or volumes unencrypted)", id)
}

func sF04(c Ctx) Outcome {
	s, _, _ := set(c)
	in, id, why := targetInstall(c, s.PGVersion)
	if why != "" {
		if id == "" {
			return unknown(why, "Run on the restore host.")
		}
		return fail(why, "Install the matching PostgreSQL major.", id)
	}
	return pass(fmt.Sprintf("PostgreSQL %s available at %s", in.Version, in.BinDir), id)
}
