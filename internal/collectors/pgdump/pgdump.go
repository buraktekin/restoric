// Package pgdump collects evidence about logical pg_dump / pg_dumpall output.
package pgdump

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/buraktekin/restoric/internal/assessment/evidence"
	"github.com/buraktekin/restoric/internal/domain"
	"github.com/buraktekin/restoric/internal/version"
)

// Options configures collection.
type Options struct {
	Path         string
	Globals      string // optional pg_dumpall --globals-only file
	Checksum     string // optional sidecar; default <path>.sha256 when present
	PgRestore    string // pg_restore binary; empty = skip TOC and full read
	SkipFullRead bool
	Now          time.Time
}

var (
	versionRe = regexp.MustCompile(`Dumped from database version:? ([0-9.]+)`)
	extSQLRe  = regexp.MustCompile(`(?m)^CREATE EXTENSION (?:IF NOT EXISTS )?("?[\w-]+"?)`)
	extTOCRe  = regexp.MustCompile(`(?m)^\d+; \d+ \d+ EXTENSION - ([\w-]+)`)
	roleRe    = regexp.MustCompile(`(?m)^CREATE ROLE `)
)

const (
	plainHeader    = "-- PostgreSQL database dump"
	plainFooter    = "-- PostgreSQL database dump complete"
	clusterFooter  = "-- PostgreSQL database cluster dump complete"
	maxPlainHeader = 64 * 1024
)

// Collect inspects one dump.
func Collect(o Options) (domain.RecoveryPoint, evidence.Set, error) {
	var set evidence.Set
	d := evidence.Dump{Path: o.Path, Format: "unknown"}
	st, err := os.Stat(o.Path)
	if err != nil {
		return domain.RecoveryPoint{}, set, fmt.Errorf("dump: %w", err)
	}
	if st.IsDir() {
		if _, err := os.Stat(filepath.Join(o.Path, "toc.dat")); err == nil {
			d.Format = "directory"
		}
		d.Size, d.SHA256, err = hashDir(o.Path)
	} else {
		d.Size = st.Size()
		d.SHA256, err = hashFile(o.Path)
		if err == nil {
			err = sniff(o.Path, &d)
		}
	}
	if err != nil {
		return domain.RecoveryPoint{}, set, err
	}

	if d.Format != "plain" && d.Format != "unknown" && o.PgRestore != "" {
		out, err := exec.Command(o.PgRestore, "--list", o.Path).CombinedOutput()
		ok := err == nil
		d.TOCReadable = &ok
		if !ok {
			d.TOCError = firstLine(out)
		} else {
			if m := versionRe.FindSubmatch(out); m != nil {
				d.DumpedFromVersion = string(m[1])
			}
			for _, m := range extTOCRe.FindAllSubmatch(out, -1) {
				d.Extensions = append(d.Extensions, string(m[1]))
			}
		}
		if ok && !o.SkipFullRead {
			out, err := exec.Command(o.PgRestore, "-f", os.DevNull, o.Path).CombinedOutput()
			read := err == nil
			d.FullRead = &read
			if !read {
				d.FullReadError = firstLine(out)
			}
		}
	}
	d.Extensions = uniqSorted(d.Extensions)

	sidecar := o.Checksum
	if sidecar == "" {
		if _, err := os.Stat(o.Path + ".sha256"); err == nil {
			sidecar = o.Path + ".sha256"
		}
	}
	if sidecar != "" {
		d.ChecksumFile = sidecar
		match := false
		if raw, err := os.ReadFile(sidecar); err == nil {
			if f := strings.Fields(string(raw)); len(f) > 0 {
				match = "sha256:"+strings.ToLower(f[0]) == d.SHA256
			}
		}
		d.ChecksumMatch = &match
	}

	set.Add(evidence.MustNew(evidence.KindDump, o.Path, "pgdump-file", version.Version, o.Now, d))
	if o.Globals != "" {
		g := evidence.Globals{Path: o.Globals}
		if raw, err := os.ReadFile(o.Globals); err == nil {
			g.Found = true
			g.Roles = len(roleRe.FindAll(raw, -1))
		}
		set.Add(evidence.MustNew(evidence.KindGlobals, o.Globals, "pgdump-file", version.Version, o.Now, g))
	}
	rp := domain.RecoveryPoint{
		Family: domain.FamilyLogical, ID: filepath.Base(o.Path), Target: "dump snapshot time",
		BaseHash: d.SHA256, Components: []string{o.Path},
	}
	if o.Globals != "" {
		rp.Components = append(rp.Components, o.Globals)
	}
	return rp, set, nil
}

// sniff detects the format; for plain SQL it scans the whole file.
func sniff(path string, d *evidence.Dump) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }() // read-only
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	switch {
	case bytes.HasPrefix(head, []byte("PGDMP")):
		d.Format = "custom"
		return nil
	case n >= 262 && string(head[257:262]) == "ustar":
		d.Format = "tar"
		return nil
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 64*1024*1024)
	var read int64
	last, restrictKey, unrestrictKey := "", "", ""
	for sc.Scan() {
		line := sc.Text()
		read += int64(len(line)) + 1
		if read < maxPlainHeader {
			if strings.HasPrefix(line, plainHeader) || strings.HasPrefix(line, "-- PostgreSQL database cluster dump") {
				d.HeaderOK = true
				d.Format = "plain"
			}
			if m := versionRe.FindStringSubmatch(line); m != nil && d.DumpedFromVersion == "" {
				d.DumpedFromVersion = m[1]
			}
		}
		if strings.HasPrefix(line, "CREATE ROLE ") {
			d.ContainsRoles = true
		}
		if m := extSQLRe.FindStringSubmatch(line); m != nil {
			d.Extensions = append(d.Extensions, strings.Trim(m[1], `"`))
		}
		// pg_dump since the 2025 security releases wraps output in
		// \restrict KEY ... \unrestrict KEY; the marker precedes \unrestrict.
		t := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(t, `\restrict `) && restrictKey == "":
			restrictKey = strings.TrimPrefix(t, `\restrict `)
		case strings.HasPrefix(t, `\unrestrict `):
			unrestrictKey = strings.TrimPrefix(t, `\unrestrict `)
		case t != "" && t != "--":
			last, unrestrictKey = t, ""
		}
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("read dump: %w", err)
	}
	complete := last == plainFooter || last == clusterFooter
	d.FooterOK = complete && unrestrictKey == restrictKey
	return nil
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }() // read-only
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// hashDir hashes a directory-format dump deterministically.
func hashDir(dir string) (int64, string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			files = append(files, p)
		}
		return err
	})
	if err != nil {
		return 0, "", err
	}
	sort.Strings(files)
	h := sha256.New()
	var size int64
	for _, p := range files {
		fh, err := hashFile(p)
		if err != nil {
			return 0, "", err
		}
		st, _ := os.Stat(p)
		size += st.Size()
		rel, _ := filepath.Rel(dir, p)
		_, _ = fmt.Fprintf(h, "%s %s\n", fh, rel) // hash.Hash.Write never fails
	}
	return size, "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

func firstLine(b []byte) string {
	s := strings.TrimSpace(string(b))
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return s
}

func uniqSorted(s []string) []string {
	sort.Strings(s)
	out := s[:0]
	for i, v := range s {
		if i == 0 || v != s[i-1] {
			out = append(out, v)
		}
	}
	return out
}
