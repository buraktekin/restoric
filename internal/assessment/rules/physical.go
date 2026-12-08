package rules

import (
	"fmt"
	"sort"

	"github.com/buraktekin/restoric/internal/assessment/evidence"
	"github.com/buraktekin/restoric/internal/wal"
)

func physical() []Rule {
	return []Rule{
		{ID: "F01", Version: 1, Level: 1, FailureMode: "Base backup missing or flagged as failed", Eval: pF01},
		{ID: "P01", Version: 1, Level: 1, FailureMode: "Backup manifest missing or inconsistent", Eval: pP01},
		{ID: "P03", Version: 1, Level: 2, FailureMode: "WAL needed for backup consistency missing", Eval: pP03},
		{ID: "P04", Version: 1, Level: 2, FailureMode: "WAL gap between backup end and restore target", Eval: pP04},
		{ID: "P05", Version: 1, Level: 2, FailureMode: "Timeline history missing or unassessed", Eval: pP05},
		{ID: "P07", Version: 2, Level: 2, FailureMode: "WAL belongs to a different cluster", Eval: pP07},
		{ID: "F03", Version: 1, Level: 2, FailureMode: "Retention policy unknown or will remove the backup", Eval: pF03},
		{ID: "P02", Version: 1, Level: 3, FailureMode: "Backup files missing or corrupted in repository", Eval: pP02},
		{ID: "P08", Version: 2, Level: 3, FailureMode: "Archived WAL corrupted", Eval: pP08},
		{ID: "F02", Version: 1, Level: 3, FailureMode: "Encryption key unavailable to restore", Eval: pF02},
		{ID: "F04", Version: 1, Level: 3, FailureMode: "Matching PostgreSQL binaries unavailable", Eval: pF04},
	}
}

func backup(c Ctx) (evidence.PgbrBackup, string, bool) {
	return decode[evidence.PgbrBackup](c, evidence.KindPgbrBackup)
}

func walEv(c Ctx) (evidence.PgbrWAL, string, bool) {
	return decode[evidence.PgbrWAL](c, evidence.KindPgbrWAL)
}

func pF01(c Ctx) Outcome {
	b, id, ok := backup(c)
	if !ok || !b.InInfo {
		return fail("backup not listed in backup.info", "Check the label and stanza; run pgbackrest info.", id)
	}
	if b.ErrorFlag {
		return fail("pgBackRest flagged this backup with errors (page checksum failures during backup)", "Inspect `pgbackrest info --set` and take a new full backup.", id)
	}
	return pass(fmt.Sprintf("%s backup %s present in backup.info", b.Type, b.Label), id)
}

func pP01(c Ctx) Outcome {
	b, id, ok := backup(c)
	if !ok || !b.ManifestFound {
		return fail("backup.manifest not found or unreadable", "The backup directory is damaged; take a new backup.", id)
	}
	if !b.ManifestMatchesInfo {
		return fail(fmt.Sprintf("manifest disagrees with backup.info: %v", b.ManifestProblems), "Repository metadata is inconsistent; run pgbackrest verify.", id)
	}
	return pass("manifest present and consistent with backup.info (LSN range, WAL range, system id)", id)
}

// segRange lists the segment names from a to b inclusive on one timeline.
func segRange(a, b string, segSize uint64) ([]string, error) {
	sa, err := wal.ParseSegment(a)
	if err != nil {
		return nil, err
	}
	sb, err := wal.ParseSegment(b)
	if err != nil {
		return nil, err
	}
	var out []string
	for n := sa.Number(segSize); n <= sb.Number(segSize); n++ {
		out = append(out, wal.FromNumber(sa.TLI, n, segSize).String())
	}
	return out, nil
}

func missingIn(need []string, have map[string]bool) []string {
	var miss []string
	for _, s := range need {
		if !have[s] {
			miss = append(miss, s)
		}
	}
	return miss
}

func presentSet(w evidence.PgbrWAL) map[string]bool {
	m := make(map[string]bool, len(w.Present))
	for _, p := range w.Present {
		m[p] = true
	}
	return m
}

func pP03(c Ctx) Outcome {
	b, bid, ok1 := backup(c)
	w, wid, ok2 := walEv(c)
	if !ok1 || !ok2 {
		return unknown("WAL archive was not inspected", "Re-run with access to the repository archive directory.")
	}
	need, err := segRange(b.ArchiveStart, b.ArchiveStop, w.SegSize)
	if err != nil {
		return fail("backup WAL range is invalid: "+err.Error(), "", bid)
	}
	if miss := missingIn(need, presentSet(w)); len(miss) > 0 {
		return fail(fmt.Sprintf("%d of %d WAL segments needed for consistency are missing (first: %s)", len(miss), len(need), miss[0]),
			"Without these segments the backup cannot reach consistency. Take a new backup with archive-check enabled.", bid, wid)
	}
	return pass(fmt.Sprintf("all %d WAL segments %s..%s needed for consistency are archived", len(need), b.ArchiveStart, b.ArchiveStop), bid, wid)
}

func pP04(c Ctx) Outcome {
	b, bid, ok1 := backup(c)
	w, wid, ok2 := walEv(c)
	if !ok1 || !ok2 {
		return unknown("WAL archive was not inspected", "Re-run with access to the repository archive directory.")
	}
	if len(w.Present) == 0 {
		return fail("no WAL archived on the backup timeline", "Check archive_command.", bid, wid)
	}
	last := w.Present[len(w.Present)-1]
	need, err := segRange(b.ArchiveStop, last, w.SegSize)
	if err != nil {
		return fail("cannot compute WAL range: "+err.Error(), "", bid, wid)
	}
	if miss := missingIn(need, presentSet(w)); len(miss) > 0 {
		return fail(fmt.Sprintf("WAL gap: %d segment(s) missing between %s and %s (first missing: %s); PITR beyond the gap is impossible", len(miss), b.ArchiveStop, last, miss[0]),
			"Recovery stops at the gap. Find the missing segments or take a new full backup immediately.", bid, wid)
	}
	return pass(fmt.Sprintf("WAL contiguous from %s to latest archived %s (%d segments)", b.ArchiveStop, last, len(need)), bid, wid)
}

func pP05(c Ctx) Outcome {
	w, wid, ok := walEv(c)
	if !ok {
		return unknown("WAL archive was not inspected", "")
	}
	hist := map[uint32]bool{}
	for _, h := range w.HistoryFiles {
		hist[h] = true
	}
	if w.BackupTimeline > 1 && !hist[w.BackupTimeline] {
		return fail(fmt.Sprintf("history file %08X.history missing for backup timeline", w.BackupTimeline), "Restore cannot follow the timeline; recover the history file.", wid)
	}
	if len(w.HigherTimelines) > 0 {
		sort.Slice(w.HigherTimelines, func(i, j int) bool { return w.HigherTimelines[i] < w.HigherTimelines[j] })
		return unknown(fmt.Sprintf("WAL exists on later timeline(s) %v; PostgreSQL restores to the latest timeline by default, which v0.0.1 does not assess yet", w.HigherTimelines),
			"Assess manually, or restore with recovery_target_timeline set to the backup timeline.", wid)
	}
	return pass(fmt.Sprintf("single timeline %d, no switch to follow", w.BackupTimeline), wid)
}

func pP07(c Ctx) Outcome {
	b, bid, ok1 := backup(c)
	w, wid, ok2 := walEv(c)
	if !ok1 || !ok2 || len(w.Checks) == 0 {
		return unknown("no WAL headers were read", "Run without --skip-wal-verify.")
	}
	read := 0
	for _, ch := range w.Checks {
		// SystemID is set whenever the page header was read, even if the
		// segment later failed its checksum (P08 reports that).
		if ch.SystemID == 0 {
			continue
		}
		read++
		if ch.SystemID != b.SystemID {
			return fail(fmt.Sprintf("segment %s has system id %d, backup has %d", ch.Name, ch.SystemID, b.SystemID), "The archive mixes clusters; isolate stanzas.", bid, wid)
		}
	}
	if read == 0 {
		return unknown("no WAL header could be read (unsupported compression?)", "Use gz, bz2 or no compression for the archive, or verify with `pgbackrest verify`.", bid, wid)
	}
	if read < len(w.Checks) {
		return unknown(fmt.Sprintf("system id matches in %d readable WAL headers, but %d could not be read", read, len(w.Checks)-read), "Use gz, bz2 or no compression, or verify with `pgbackrest verify`.", bid, wid)
	}
	return pass(fmt.Sprintf("system id %d matches in all %d inspected WAL headers", b.SystemID, len(w.Checks)), bid, wid)
}

func pF03(c Ctx) Outcome {
	cfg, cid, ok := decode[evidence.PgbrConfig](c, evidence.KindPgbrConfig)
	if !ok || !cfg.Found {
		return unknown("pgbackrest.conf not readable, retention unknown", "Pass --config so Restoric can read repo1-retention-full.")
	}
	if cfg.RetentionFull < 1 {
		return fail("repo1-retention-full is not set; WAL and backups may be expired unpredictably", "Set repo1-retention-full.", cid)
	}
	b, bid, _ := backup(c)
	list, lid, _ := decode[evidence.PgbrBackups](c, evidence.KindPgbrBackups)
	chainFull := b.Label
	if len(b.References) > 0 {
		chainFull = b.References[0]
	}
	var chainStop int64
	for _, r := range list.Backups {
		if r.Label == chainFull {
			chainStop = r.StopTime
		}
	}
	newer := 0
	for _, r := range list.Backups {
		if r.Type == "full" && r.StopTime > chainStop {
			newer++
		}
	}
	left := cfg.RetentionFull - newer
	return pass(fmt.Sprintf("retained (retention-full=%d); expires after %d more full backup(s)", cfg.RetentionFull, left), cid, bid, lid)
}

func pP02(c Ctx) Outcome {
	f, fid, ok := decode[evidence.PgbrFiles](c, evidence.KindPgbrFiles)
	if !ok {
		return unknown("repository files were not verified", "Run without --skip-file-verify.")
	}
	if f.Unsupported != "" {
		return unknown("file verification not supported: "+f.Unsupported, "Use `pgbackrest verify` until Restoric supports this layout.", fid)
	}
	if f.MissingCount > 0 || f.MismatchCount > 0 {
		return fail(fmt.Sprintf("%d file(s) missing and %d corrupted of %d (e.g. %v %v)", f.MissingCount, f.MismatchCount, f.Checked, f.Missing, f.Mismatched),
			"The backup cannot be restored as-is. Take a new full backup and investigate storage.", fid)
	}
	return pass(fmt.Sprintf("all %d repository files match their manifest checksums", f.Checked), fid)
}

func pP08(c Ctx) Outcome {
	w, wid, ok := walEv(c)
	if !ok || len(w.Checks) == 0 {
		return unknown("archived WAL was not checksum-verified", "Run without --skip-wal-verify.")
	}
	unverifiable := 0
	for _, ch := range w.Checks {
		if ch.Unverifiable != "" {
			unverifiable++
			continue
		}
		if ch.Problem != "" || !ch.SHA1OK {
			return fail(fmt.Sprintf("WAL segment %s failed verification: %s", ch.Name, ch.Problem), "Recovery will stop at this segment.", wid)
		}
	}
	if unverifiable > 0 {
		return unknown(fmt.Sprintf("%d of %d WAL segments could not be checksummed (%s)", unverifiable, len(w.Checks), firstUnverifiable(w)),
			"Use gz, bz2 or no compression for the archive, or verify with `pgbackrest verify`.", wid)
	}
	return pass(fmt.Sprintf("%d archived WAL segments match their SHA1 checksums", len(w.Checks)), wid)
}

func firstUnverifiable(w evidence.PgbrWAL) string {
	for _, ch := range w.Checks {
		if ch.Unverifiable != "" {
			return ch.Unverifiable
		}
	}
	return ""
}

func pF02(c Ctx) Outcome {
	b, bid, _ := backup(c)
	if b.Cipher == "" || b.Cipher == "none" {
		return pass("repository is not encrypted", bid)
	}
	cfg, cid, ok := decode[evidence.PgbrConfig](c, evidence.KindPgbrConfig)
	if ok && cfg.CipherPassSet {
		return pass("repository encrypted; cipher passphrase configured on this host", bid, cid)
	}
	return fail("repository encrypted but no cipher passphrase available", "Store repo1-cipher-pass where the restore host can read it.", bid)
}

func pF04(c Ctx) Outcome {
	b, _, _ := backup(c)
	in, id, why := targetInstall(c, b.PGVersion)
	if why != "" {
		if id == "" {
			return unknown(why, "Run Restoric on (or describe) the restore host.")
		}
		return fail(why, "Install the matching PostgreSQL major on the restore host.", id)
	}
	if in.Major != b.PGVersion {
		return fail(fmt.Sprintf("physical backup is PostgreSQL %s but target is %s; physical restores require the same major", b.PGVersion, in.Major), "Restore with matching binaries, then upgrade.", id)
	}
	return pass(fmt.Sprintf("PostgreSQL %s available at %s", in.Version, in.BinDir), id)
}
