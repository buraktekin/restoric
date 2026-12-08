// Package pgbackrest collects evidence from a pgBackRest repository on a
// POSIX filesystem. It reads metadata and files directly and never writes.
package pgbackrest

import (
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/buraktekin/restoric/internal/assessment/evidence"
	"github.com/buraktekin/restoric/internal/domain"
	"github.com/buraktekin/restoric/internal/version"
	"github.com/buraktekin/restoric/internal/wal"
)

const source = "pgbackrest-posix"

// Options configures collection.
type Options struct {
	Repo           string
	Stanza         string
	Set            string // backup label; empty = latest
	ConfigPath     string // pgbackrest.conf; empty = skip
	SkipFileVerify bool
	SkipWALVerify  bool
	Now            time.Time
}

type infoBackup struct {
	ArchiveStart string   `json:"backup-archive-start"`
	ArchiveStop  string   `json:"backup-archive-stop"`
	Error        bool     `json:"backup-error"`
	LSNStart     string   `json:"backup-lsn-start"`
	LSNStop      string   `json:"backup-lsn-stop"`
	Reference    []string `json:"backup-reference"`
	StopTime     int64    `json:"backup-timestamp-stop"`
	Type         string   `json:"backup-type"`
}

type manifestFile struct {
	Checksum  string `json:"checksum"`
	RCK       string `json:"rck"`
	Reference string `json:"reference"`
	Size      int64  `json:"size"`
	Bundle    *int   `json:"bni"`
	Block     *int   `json:"bi"`
}

// Collect gathers evidence for the recovery point "backup + all archived WAL
// on its timeline".
func Collect(o Options) (domain.RecoveryPoint, evidence.Set, error) {
	var set evidence.Set
	add := func(kind, subject string, p any) {
		set.Add(evidence.MustNew(kind, subject, source, version.Version, o.Now, p))
	}
	bdir := filepath.Join(o.Repo, "backup", o.Stanza)
	infoRaw, err := os.ReadFile(filepath.Join(bdir, "backup.info"))
	if err != nil {
		return domain.RecoveryPoint{}, set, fmt.Errorf("read backup.info: %w", err)
	}
	if !bytes.Contains(infoRaw, []byte("[backup:current]")) && !bytes.Contains(infoRaw, []byte("[db]")) {
		return domain.RecoveryPoint{}, set, errors.New("backup.info is unreadable (encrypted repositories are not supported in v0.0.1)")
	}
	info := parseINI(infoRaw)
	cipher := "none"
	if get(info, "cipher", "cipher-pass") != "" {
		cipher = "aes-256-cbc"
	}

	var list evidence.PgbrBackups
	backups := map[string]infoBackup{}
	for _, e := range info["backup:current"] {
		var b infoBackup
		if err := json.Unmarshal([]byte(e.Value), &b); err != nil {
			return domain.RecoveryPoint{}, set, fmt.Errorf("backup.info entry %s: %w", e.Key, err)
		}
		backups[e.Key] = b
		list.Backups = append(list.Backups, evidence.PgbrBackupRef{Label: e.Key, Type: b.Type, StopTime: b.StopTime})
	}
	sort.Slice(list.Backups, func(i, j int) bool { return list.Backups[i].StopTime < list.Backups[j].StopTime })
	if len(list.Backups) == 0 {
		return domain.RecoveryPoint{}, set, errors.New("repository has no current backups")
	}
	label := o.Set
	if label == "" {
		label = list.Backups[len(list.Backups)-1].Label
	}
	ib, inInfo := backups[label]
	if !inInfo {
		return domain.RecoveryPoint{}, set, fmt.Errorf("backup %q is not in backup.info", label)
	}
	sysID, _ := strconv.ParseUint(get(info, "db", "db-system-id"), 10, 64)
	pgVersion := unquote(get(info, "db", "db-version"))

	b := evidence.PgbrBackup{
		Repo: o.Repo, Stanza: o.Stanza, Label: label, Type: ib.Type, References: ib.Reference,
		InInfo: inInfo, ErrorFlag: ib.Error, ArchiveStart: ib.ArchiveStart, ArchiveStop: ib.ArchiveStop,
		LSNStart: ib.LSNStart, LSNStop: ib.LSNStop, SystemID: sysID, PGVersion: pgVersion,
		Cipher: cipher, StopTime: ib.StopTime,
	}
	manRaw, err := os.ReadFile(filepath.Join(bdir, label, "backup.manifest"))
	var man map[string][]kv
	if err == nil {
		b.ManifestFound = true
		sum := sha256.Sum256(manRaw)
		b.ManifestSHA256 = "sha256:" + hex.EncodeToString(sum[:])
		man = parseINI(manRaw)
		check := func(name, got, want string) {
			if got != want {
				b.ManifestProblems = append(b.ManifestProblems, fmt.Sprintf("%s: manifest %q vs info %q", name, got, want))
			}
		}
		check("archive-start", unquote(get(man, "backup", "backup-archive-start")), ib.ArchiveStart)
		check("archive-stop", unquote(get(man, "backup", "backup-archive-stop")), ib.ArchiveStop)
		check("lsn-start", unquote(get(man, "backup", "backup-lsn-start")), ib.LSNStart)
		check("lsn-stop", unquote(get(man, "backup", "backup-lsn-stop")), ib.LSNStop)
		check("system-id", get(man, "backup:db", "db-system-id"), strconv.FormatUint(sysID, 10))
		b.ManifestMatchesInfo = len(b.ManifestProblems) == 0
	}
	add(evidence.KindPgbrBackup, label, b)
	add(evidence.KindPgbrBackups, o.Stanza, list)

	if man != nil && !o.SkipFileVerify {
		add(evidence.KindPgbrFiles, label, verifyFiles(bdir, label, man))
	}

	w, err := collectWAL(o, ib)
	if err != nil {
		return domain.RecoveryPoint{}, set, err
	}
	add(evidence.KindPgbrWAL, label, w)

	if o.ConfigPath != "" {
		add(evidence.KindPgbrConfig, o.ConfigPath, readConfig(o.ConfigPath))
	}

	target := "end of backup"
	comps := append([]string{label}, ib.Reference...)
	if n := len(w.Present); n > 0 {
		target = fmt.Sprintf("latest archived WAL %s (timeline %d)", w.Present[n-1], w.BackupTimeline)
		comps = append(comps, "wal:"+w.Present[0]+".."+w.Present[n-1])
	}
	rp := domain.RecoveryPoint{
		Family: domain.FamilyPhysical, ID: o.Stanza + "/" + label, Target: target,
		BaseHash: b.ManifestSHA256, Components: comps,
	}
	return rp, set, nil
}

var compressExt = map[string]string{"gz": ".gz", "bz2": ".bz2", "lz4": ".lz4", "zst": ".zst", "none": ""}

// verifyFiles checks every manifest file against its repository checksum.
func verifyFiles(bdir, label string, man map[string][]kv) evidence.PgbrFiles {
	var r evidence.PgbrFiles
	ext := ""
	if get(man, "backup:option", "option-compress") != "false" {
		var ok bool
		ext, ok = compressExt[unquote(get(man, "backup:option", "option-compress-type"))]
		if !ok {
			r.Unsupported = "unknown compression type"
			return r
		}
	}
	for _, e := range man["target:file"] {
		var f manifestFile
		if err := json.Unmarshal([]byte(e.Value), &f); err != nil {
			r.Unsupported = "unparseable manifest entry " + e.Key
			return r
		}
		if f.Bundle != nil || f.Block != nil {
			r.Unsupported = "repository bundling / block incremental"
			return r
		}
		dir := label
		if f.Reference != "" {
			dir = f.Reference
		}
		path := filepath.Join(bdir, dir, e.Key+ext)
		r.Checked++
		got, err := sha1File(path)
		switch {
		case err != nil:
			r.MissingCount++
			r.Missing = appendCap(r.Missing, e.Key)
		case f.RCK != "" && got != f.RCK:
			r.MismatchCount++
			r.Mismatched = appendCap(r.Mismatched, e.Key)
		case f.RCK == "" && f.Size > 0 && !contentMatches(path, ext, f.Checksum):
			// Older format without repo checksum: verify decompressed content.
			r.MismatchCount++
			r.Mismatched = appendCap(r.Mismatched, e.Key)
		}
	}
	return r
}

func appendCap(s []string, v string) []string {
	if len(s) < 5 {
		return append(s, v)
	}
	return s
}

func sha1File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }() // read-only
	h := sha1.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func decompressor(ext string, r io.Reader) (io.Reader, error) {
	switch ext {
	case ".gz":
		return gzip.NewReader(r)
	case ".bz2":
		return bzip2.NewReader(r), nil
	case "":
		return r, nil
	}
	return nil, fmt.Errorf("unsupported: %s decompression not built in", strings.TrimPrefix(ext, "."))
}

func contentMatches(path, ext, want string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }() // read-only
	r, err := decompressor(ext, f)
	if err != nil {
		return false
	}
	h := sha1.New()
	if _, err := io.Copy(h, r); err != nil {
		return false
	}
	return hex.EncodeToString(h.Sum(nil)) == want
}

type segFile struct{ name, path, sha, ext string }

// collectWAL lists and verifies archived WAL from the backup start onward.
func collectWAL(o Options, ib infoBackup) (evidence.PgbrWAL, error) {
	var w evidence.PgbrWAL
	adir := filepath.Join(o.Repo, "archive", o.Stanza)
	ainfo, err := os.ReadFile(filepath.Join(adir, "archive.info"))
	if err != nil {
		return w, fmt.Errorf("read archive.info: %w", err)
	}
	am := parseINI(ainfo)
	w.ArchiveID = unquote(get(am, "db", "db-version")) + "-" + get(am, "db", "db-id")
	start, err := wal.ParseSegment(ib.ArchiveStart)
	if err != nil {
		return w, fmt.Errorf("backup archive start: %w", err)
	}
	w.BackupTimeline = start.TLI
	var segs []segFile
	higher := map[uint32]bool{}
	err = filepath.WalkDir(filepath.Join(adir, w.ArchiveID), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		n := d.Name()
		if strings.HasSuffix(n, ".history") && len(n) == 16 {
			if t, err := strconv.ParseUint(n[:8], 16, 32); err == nil {
				w.HistoryFiles = append(w.HistoryFiles, uint32(t))
			}
			return nil
		}
		if len(n) < 24 || strings.Contains(n, ".backup") || strings.Contains(n, ".partial") {
			return nil
		}
		s, err := wal.ParseSegment(n)
		if err != nil {
			return nil
		}
		if s.TLI > start.TLI {
			higher[s.TLI] = true
			return nil
		}
		// On one timeline, segment names sort in segment order whatever the
		// segment size, so no size is needed to filter.
		if s.TLI != start.TLI || n[:24] < ib.ArchiveStart {
			return nil
		}
		sg := segFile{name: n[:24], path: p}
		if rest := n[24:]; strings.HasPrefix(rest, "-") && len(rest) >= 41 {
			sg.sha, sg.ext = rest[1:41], rest[41:]
		}
		segs = append(segs, sg)
		return nil
	})
	if err != nil {
		return w, fmt.Errorf("walk archive: %w", err)
	}
	sort.Slice(segs, func(i, j int) bool { return segs[i].name < segs[j].name })
	w.SegSize, w.SegSizeSource = wal.DefaultSegSize, "default"
	for _, s := range segs {
		if size, ok := headerSegSize(s); ok {
			w.SegSize, w.SegSizeSource = size, "wal_header"
			break
		}
	}
	for _, s := range segs {
		w.Present = append(w.Present, s.name)
	}
	for t := range higher {
		w.HigherTimelines = append(w.HigherTimelines, t)
	}
	sort.Slice(w.HigherTimelines, func(i, j int) bool { return w.HigherTimelines[i] < w.HigherTimelines[j] })
	sort.Slice(w.HistoryFiles, func(i, j int) bool { return w.HistoryFiles[i] < w.HistoryFiles[j] })
	if !o.SkipWALVerify {
		for _, s := range segs {
			w.Checks = append(w.Checks, verifySegment(s))
		}
	}
	return w, nil
}

func verifySegment(s segFile) evidence.WALSegmentCheck {
	c := evidence.WALSegmentCheck{Name: s.name}
	f, err := os.Open(s.path)
	if err != nil {
		c.Problem = "unreadable: " + err.Error()
		return c
	}
	defer func() { _ = f.Close() }() // read-only
	r, err := decompressor(s.ext, f)
	if err != nil {
		c.Unverifiable = err.Error()
		return c
	}
	h := sha1.New()
	head := make([]byte, 40)
	n, err := io.ReadFull(r, head)
	if err != nil {
		c.Problem = fmt.Sprintf("truncated segment (%d bytes readable)", n)
		return c
	}
	if hdr, err := wal.ReadLongHeader(head); err == nil {
		c.SystemID = hdr.SysID
	}
	h.Write(head)
	if _, err := io.Copy(h, r); err != nil {
		c.Problem = "decompression failed: " + err.Error()
		return c
	}
	if s.sha == "" {
		c.Problem = "no checksum in file name"
		return c
	}
	c.SHA1OK = hex.EncodeToString(h.Sum(nil)) == s.sha
	if !c.SHA1OK {
		c.Problem = "SHA1 mismatch"
	}
	return c
}

// headerSegSize reads xlp_seg_size from a segment's long page header.
func headerSegSize(s segFile) (uint64, bool) {
	f, err := os.Open(s.path)
	if err != nil {
		return 0, false
	}
	defer func() { _ = f.Close() }() // read-only
	r, err := decompressor(s.ext, f)
	if err != nil {
		return 0, false
	}
	head := make([]byte, 40)
	if _, err := io.ReadFull(r, head); err != nil {
		return 0, false
	}
	hdr, err := wal.ReadLongHeader(head)
	if err != nil || !wal.ValidSegSize(uint64(hdr.SegSize)) {
		return 0, false
	}
	return uint64(hdr.SegSize), true
}

func readConfig(path string) evidence.PgbrConfig {
	c := evidence.PgbrConfig{Path: path}
	raw, err := os.ReadFile(path)
	if err != nil {
		return c
	}
	c.Found = true
	ini := parseINI(raw)
	if v := get(ini, "global", "repo1-retention-full"); v != "" {
		c.RetentionFull, _ = strconv.Atoi(v)
	}
	c.CipherPassSet = get(ini, "global", "repo1-cipher-pass") != ""
	return c
}
