// Command restoric assesses whether PostgreSQL backups can be restored.
//
// Exit codes: 0 READY, 1 NOT_READY, 2 usage or collection error.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/buraktekin/restoric/internal/assessment/engine"
	"github.com/buraktekin/restoric/internal/assessment/evidence"
	"github.com/buraktekin/restoric/internal/assessment/report"
	"github.com/buraktekin/restoric/internal/assessment/rules"
	"github.com/buraktekin/restoric/internal/collectors/drill"
	"github.com/buraktekin/restoric/internal/collectors/env"
	"github.com/buraktekin/restoric/internal/collectors/pgbackrest"
	"github.com/buraktekin/restoric/internal/collectors/pgdump"
	"github.com/buraktekin/restoric/internal/collectors/snapshot"
	"github.com/buraktekin/restoric/internal/domain"
	"github.com/buraktekin/restoric/internal/version"
)

const usage = `restoric — PostgreSQL restore readiness assessment

Usage:
  restoric assess pgbackrest --repo DIR --stanza NAME [--set LABEL] [--config FILE]
  restoric assess dump --file PATH [--globals FILE] [--checksum FILE]
  restoric assess snapshot (--manifest FILE | --k8s FILE --backup NAME --method M --pg-version V)
  restoric replay --evidence FILE
  restoric drill sign --in FILE [--out FILE]      (key: $RESTORIC_DRILL_KEY)
  restoric drill verify --in FILE
  restoric version

Common assess flags:
  --drill FILE          signed restoric.drill/v1 record (repeatable)
  --pg-bin DIR          PostgreSQL bin dir on the restore host (repeatable)
  --target-version N    PostgreSQL major the restore will use
  --threshold F         READY threshold (default 0.99)
  --drill-max-age D     max drill age (default 168h)
  --format text|json    output format (default text)
  --color auto|always|never  colour the text report (default auto; honours NO_COLOR)
  --save-evidence FILE  write the evidence bundle for replay/audit
  --as-of RFC3339       assessment time (default now)

Exit codes: 0 READY, 1 NOT_READY, 2 error.
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func run(args []string, out, errw io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(errw, usage)
		return 2
	}
	var err error
	code := 0
	switch args[0] {
	case "assess":
		if len(args) < 2 {
			err = errors.New("assess needs a source: pgbackrest, dump or snapshot")
			break
		}
		code, err = assess(args[1], args[2:], out)
	case "replay":
		code, err = replay(args[1:], out)
	case "drill":
		err = drillCmd(args[1:], out)
	case "version":
		_, err = fmt.Fprintln(out, "restoric", version.Version, "ruleset", rules.Version)
	case "help", "-h", "--help":
		_, err = fmt.Fprint(out, usage)
	default:
		err = fmt.Errorf("unknown command %q", args[0])
	}
	if err != nil {
		_, _ = fmt.Fprintln(errw, "restoric:", err)
		return 2
	}
	return code
}

type common struct {
	drills        multi
	pgBins        multi
	targetVersion string
	threshold     float64
	drillMaxAge   time.Duration
	format        string
	color         string
	saveEvidence  string
	asOf          string
}

func (c *common) register(fs *flag.FlagSet) {
	fs.Var(&c.drills, "drill", "signed drill record (repeatable)")
	fs.Var(&c.pgBins, "pg-bin", "PostgreSQL bin dir (repeatable)")
	fs.StringVar(&c.targetVersion, "target-version", "", "target PostgreSQL major")
	fs.Float64Var(&c.threshold, "threshold", 0.99, "READY threshold")
	fs.DurationVar(&c.drillMaxAge, "drill-max-age", 7*24*time.Hour, "max drill age")
	fs.StringVar(&c.format, "format", "text", "text or json")
	fs.StringVar(&c.color, "color", "auto", "auto, always or never")
	fs.StringVar(&c.saveEvidence, "save-evidence", "", "write evidence bundle")
	fs.StringVar(&c.asOf, "as-of", "", "assessment time (RFC3339)")
}

func (c *common) time() (time.Time, error) {
	if c.asOf == "" {
		return time.Now().UTC().Truncate(time.Second), nil
	}
	return time.Parse(time.RFC3339, c.asOf)
}

func (c *common) policy() rules.Policy {
	p := rules.DefaultPolicy()
	p.Threshold, p.DrillMaxAge, p.TargetVersion = c.threshold, c.drillMaxAge, c.targetVersion
	return p
}

func assess(src string, args []string, out io.Writer) (int, error) {
	fs := flag.NewFlagSet("assess "+src, flag.ContinueOnError)
	var c common
	c.register(fs)
	var (
		repo, stanza, set, config            string
		skipFiles, skipWAL, skipFullRead     bool
		file, globals, checksum              string
		manifest, k8s, backup, method, pgVer string
		roles                                string
	)
	switch src {
	case "pgbackrest":
		fs.StringVar(&repo, "repo", "", "repository path")
		fs.StringVar(&stanza, "stanza", "", "stanza name")
		fs.StringVar(&set, "set", "", "backup label (default latest)")
		fs.StringVar(&config, "config", "", "pgbackrest.conf path")
		fs.BoolVar(&skipFiles, "skip-file-verify", false, "skip repository file checksums")
		fs.BoolVar(&skipWAL, "skip-wal-verify", false, "skip WAL checksums")
	case "dump":
		fs.StringVar(&file, "file", "", "dump file or directory")
		fs.StringVar(&globals, "globals", "", "pg_dumpall --globals-only file")
		fs.StringVar(&checksum, "checksum", "", "sha256 sidecar (default FILE.sha256)")
		fs.BoolVar(&skipFullRead, "skip-full-read", false, "skip reading all archive data")
	case "snapshot":
		fs.StringVar(&manifest, "manifest", "", "restoric.snapshotset/v1 file")
		fs.StringVar(&k8s, "k8s", "", "kubectl get volumesnapshot -o json output")
		fs.StringVar(&backup, "backup", "", "CNPG backup name (label cnpg.io/backupName)")
		fs.StringVar(&method, "method", "", "backup_api, crash_consistent or cold")
		fs.StringVar(&pgVer, "pg-version", "", "PostgreSQL major of the cluster")
		fs.StringVar(&roles, "expect-roles", "", "expected volume roles, e.g. data,wal")
	default:
		return 2, fmt.Errorf("unknown source %q", src)
	}
	if err := fs.Parse(args); err != nil {
		return 2, err
	}
	asOf, err := c.time()
	if err != nil {
		return 2, err
	}
	now := time.Now().UTC().Truncate(time.Second)
	envEv := env.Collect(c.pgBins, now)

	var rp domain.RecoveryPoint
	var ev evidence.Set
	switch src {
	case "pgbackrest":
		if repo == "" || stanza == "" {
			return 2, errors.New("--repo and --stanza are required")
		}
		rp, ev, err = pgbackrest.Collect(pgbackrest.Options{Repo: repo, Stanza: stanza, Set: set, ConfigPath: config,
			SkipFileVerify: skipFiles, SkipWALVerify: skipWAL, Now: now})
	case "dump":
		if file == "" {
			return 2, errors.New("--file is required")
		}
		rp, ev, err = pgdump.Collect(pgdump.Options{Path: file, Globals: globals, Checksum: checksum,
			PgRestore: pgRestore(envEv), SkipFullRead: skipFullRead, Now: now})
	case "snapshot":
		switch {
		case manifest != "":
			rp, ev, err = snapshot.FromManifest(manifest, now)
		case k8s != "":
			var r []string
			if roles != "" {
				r = strings.Split(roles, ",")
			}
			rp, ev, err = snapshot.FromKubernetes(snapshot.K8sOptions{Path: k8s, Backup: backup, Method: method,
				PGVersion: pgVer, ExpectedRoles: r, Now: now})
		default:
			return 2, errors.New("--manifest or --k8s is required")
		}
	}
	if err != nil {
		return 2, err
	}
	ev.Add(envEv)
	key := []byte(os.Getenv("RESTORIC_DRILL_KEY"))
	for _, d := range c.drills {
		e, err := drill.Load(d, key, now)
		if err != nil {
			return 2, err
		}
		ev.Add(e)
	}
	if c.saveEvidence != "" {
		if err := evidence.WriteFile(c.saveEvidence, evidence.Bundle{RecoveryPoint: rp, Items: ev.Items}); err != nil {
			return 2, err
		}
	}
	return emit(out, engine.Assess(rp, ev, c.policy(), asOf, version.Version), c.format, c.color)
}

// pgRestore picks pg_restore from the newest PostgreSQL on the host.
func pgRestore(e evidence.Evidence) string {
	var en evidence.Env
	if e.Decode(&en) != nil || len(en.Installs) == 0 {
		return ""
	}
	p := filepath.Join(en.Installs[len(en.Installs)-1].BinDir, "pg_restore")
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}

func emit(out io.Writer, a domain.Assessment, format, color string) (int, error) {
	var err error
	switch format {
	case "json":
		err = report.JSON(out, a)
	case "text":
		on, cerr := useColor(out, color)
		if cerr != nil {
			return 2, cerr
		}
		err = report.Text(out, a, report.Options{Color: on})
	default:
		return 2, fmt.Errorf("unknown --format %q (want text or json)", format)
	}
	if err != nil {
		return 2, err
	}
	if a.Verdict == domain.Ready {
		return 0, nil
	}
	return 1, nil
}

func replay(args []string, out io.Writer) (int, error) {
	fs := flag.NewFlagSet("replay", flag.ContinueOnError)
	var c common
	c.register(fs)
	path := fs.String("evidence", "", "evidence bundle")
	if err := fs.Parse(args); err != nil {
		return 2, err
	}
	raw, err := os.ReadFile(*path)
	if err != nil {
		return 2, err
	}
	var b struct {
		Schema        string               `json:"schema"`
		RecoveryPoint domain.RecoveryPoint `json:"recovery_point"`
		Items         []evidence.Evidence  `json:"items"`
	}
	if err := json.Unmarshal(raw, &b); err != nil {
		return 2, fmt.Errorf("evidence bundle: %w", err)
	}
	if b.Schema != evidence.Schema {
		return 2, fmt.Errorf("evidence bundle schema %q, want %q", b.Schema, evidence.Schema)
	}
	// Default as-of is the newest collection time, so replays are deterministic.
	var asOf time.Time
	for _, e := range b.Items {
		if e.CollectedAt.After(asOf) {
			asOf = e.CollectedAt
		}
	}
	if c.asOf != "" {
		if asOf, err = c.time(); err != nil {
			return 2, err
		}
	}
	return emit(out, engine.Assess(b.RecoveryPoint, evidence.Set{Items: b.Items}, c.policy(), asOf, version.Version), c.format, c.color)
}

func drillCmd(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("drill needs sign or verify")
	}
	fs := flag.NewFlagSet("drill", flag.ContinueOnError)
	in := fs.String("in", "", "drill record")
	outPath := fs.String("out", "", "signed output (default stdout)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	raw, err := os.ReadFile(*in)
	if err != nil {
		return err
	}
	r, err := drill.Parse(raw)
	if err != nil {
		return err
	}
	key := []byte(os.Getenv("RESTORIC_DRILL_KEY"))
	switch args[0] {
	case "sign":
		r, err = drill.Sign(r, key)
		if err != nil {
			return err
		}
		enc, _ := json.MarshalIndent(r, "", "  ")
		enc = append(enc, '\n')
		if *outPath == "" {
			_, err = out.Write(enc)
			return err
		}
		return os.WriteFile(*outPath, enc, 0o600)
	case "verify":
		ok, why := drill.Verify(r, key)
		if !ok {
			return errors.New("drill record invalid: " + why)
		}
		_, err = fmt.Fprintln(out, "drill record signature valid")
		return err
	}
	return fmt.Errorf("unknown drill command %q", args[0])
}

// useColor decides whether to emit ANSI colours: "always" and "never" win;
// "auto" colours only a terminal and respects NO_COLOR (https://no-color.org).
func useColor(out io.Writer, mode string) (bool, error) {
	switch mode {
	case "always":
		return true, nil
	case "never":
		return false, nil
	case "auto", "":
		if os.Getenv("NO_COLOR") != "" {
			return false, nil
		}
		f, ok := out.(*os.File)
		if !ok {
			return false, nil
		}
		st, err := f.Stat()
		return err == nil && st.Mode()&os.ModeCharDevice != 0, nil
	}
	return false, fmt.Errorf("unknown --color %q (want auto, always or never)", mode)
}
