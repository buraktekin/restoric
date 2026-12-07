// Package env probes the restore host for PostgreSQL binaries and extensions.
package env

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/buraktekin/restoric/internal/assessment/evidence"
	"github.com/buraktekin/restoric/internal/version"
)

var verRe = regexp.MustCompile(`\(PostgreSQL\) (\d+)(\.\d+)?`)

// Collect probes the given bin dirs, or the usual locations when none given.
func Collect(binDirs []string, now time.Time) evidence.Evidence {
	if len(binDirs) == 0 {
		binDirs, _ = filepath.Glob("/usr/lib/postgresql/*/bin")
		binDirs = append(binDirs, globs("/usr/pgsql-*/bin", "/opt/homebrew/opt/postgresql@*/bin", "/usr/local/pgsql/bin")...)
		if p, err := exec.LookPath("postgres"); err == nil {
			binDirs = append(binDirs, filepath.Dir(p))
		}
	}
	seen := map[string]bool{}
	var e evidence.Env
	e.Host, _ = os.Hostname()
	for _, dir := range binDirs {
		out, err := exec.Command(filepath.Join(dir, "postgres"), "--version").Output()
		if err != nil {
			continue
		}
		m := verRe.FindStringSubmatch(string(out))
		if m == nil || seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		in := evidence.PGInstall{Major: m[1], BinDir: dir, Version: m[1] + m[2]}
		in.Extensions = extensions(dir, m[1])
		e.Installs = append(e.Installs, in)
	}
	sort.Slice(e.Installs, func(i, j int) bool {
		return len(e.Installs[i].Major) < len(e.Installs[j].Major) || (len(e.Installs[i].Major) == len(e.Installs[j].Major) && e.Installs[i].Major < e.Installs[j].Major)
	})
	return evidence.MustNew(evidence.KindEnv, e.Host, "local-probe", version.Version, now, e)
}

func globs(patterns ...string) []string {
	var out []string
	for _, p := range patterns {
		m, _ := filepath.Glob(p)
		out = append(out, m...)
	}
	return out
}

func extensions(bin, major string) []string {
	share := ""
	if out, err := exec.Command(filepath.Join(bin, "pg_config"), "--sharedir").Output(); err == nil {
		share = strings.TrimSpace(string(out))
	}
	if share == "" {
		share = "/usr/share/postgresql/" + major
	}
	files, _ := filepath.Glob(filepath.Join(share, "extension", "*.control"))
	var ext []string
	for _, f := range files {
		ext = append(ext, strings.TrimSuffix(filepath.Base(f), ".control"))
	}
	sort.Strings(ext)
	return ext
}
