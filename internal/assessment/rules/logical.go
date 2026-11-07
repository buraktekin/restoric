package rules

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/buraktekin/restoric/internal/assessment/evidence"
)

func logical() []Rule {
	return []Rule{
		{ID: "F01", Version: 1, Level: 1, FailureMode: "Dump missing, empty or unrecognised", Eval: lF01},
		{ID: "L01", Version: 1, Level: 2, FailureMode: "Dump structure unreadable or truncated", Eval: lL01},
		{ID: "L02", Version: 1, Level: 2, FailureMode: "Roles and globals not captured", Eval: lL02},
		{ID: "L03", Version: 1, Level: 2, FailureMode: "Dump newer than restore target", Eval: lL03},
		{ID: "L05", Version: 1, Level: 3, FailureMode: "Dump data unreadable", Eval: lL05},
		{ID: "L06", Version: 1, Level: 3, FailureMode: "Dump changed since it was written", Eval: lL06},
		{ID: "L04", Version: 1, Level: 3, FailureMode: "Required extensions unavailable", Eval: lL04},
	}
}

func dump(c Ctx) (evidence.Dump, string, bool) { return decode[evidence.Dump](c, evidence.KindDump) }

func lF01(c Ctx) Outcome {
	d, id, ok := dump(c)
	if !ok || d.Size == 0 {
		return fail("dump file missing or empty", "Check the backup job and disk space.", id)
	}
	if d.Format == "unknown" {
		return fail("file is not a recognised pg_dump archive or plain SQL dump", "Verify the file is a pg_dump output.", id)
	}
	return pass(fmt.Sprintf("%s-format dump, %d bytes", d.Format, d.Size), id)
}

func lL01(c Ctx) Outcome {
	d, id, ok := dump(c)
	if !ok {
		return unknown("dump not inspected", "")
	}
	if d.Format == "plain" {
		if !d.HeaderOK {
			return fail("plain dump lacks the pg_dump header", "", id)
		}
		if !d.FooterOK {
			return fail("plain dump has no completion footer: the file is truncated", "The dump was cut off (often a full disk). Re-run pg_dump and check free space.", id)
		}
		return pass("plain dump has pg_dump header and completion footer", id)
	}
	if d.TOCReadable == nil {
		return unknown("pg_restore not available to read the archive TOC", "Install pg_restore on the assessing host.", id)
	}
	if !*d.TOCReadable {
		return fail("pg_restore cannot read the archive TOC: "+d.TOCError, "The archive is damaged.", id)
	}
	return pass("pg_restore --list reads the archive table of contents", id)
}

func lL02(c Ctx) Outcome {
	d, did, _ := dump(c)
	if d.ContainsRoles {
		return pass("dump contains role definitions", did)
	}
	g, gid, ok := decode[evidence.Globals](c, evidence.KindGlobals)
	if !ok || !g.Found {
		return unknown("no globals file supplied; roles referenced by OWNER/GRANT may not exist on restore", "Add `pg_dumpall --globals-only` to the backup job and pass it with --globals.", did)
	}
	if g.Roles == 0 {
		return fail("globals file contains no CREATE ROLE statements", "", gid)
	}
	return pass(fmt.Sprintf("globals file defines %d role(s)", g.Roles), gid)
}

func major(v string) string {
	v = strings.TrimSpace(v)
	if i := strings.IndexAny(v, ". "); i > 0 {
		v = v[:i]
	}
	return v
}

func lL03(c Ctx) Outcome {
	d, did, _ := dump(c)
	src := major(d.DumpedFromVersion)
	if src == "" {
		return unknown("dump does not record its source server version", "", did)
	}
	in, eid, why := targetInstall(c, src)
	if why != "" && c.Policy.TargetVersion == "" {
		// Any newer major can restore an older dump: pick the highest.
		env, id, ok := decode[evidence.Env](c, evidence.KindEnv)
		if !ok || len(env.Installs) == 0 {
			return unknown("restore-host PostgreSQL version unknown", "Run on the restore host or pass --target-version.", did)
		}
		best := env.Installs[0]
		for _, x := range env.Installs {
			if atoi(x.Major) > atoi(best.Major) {
				best = x
			}
		}
		in, eid = best, id
	} else if why != "" {
		return fail(why, "Install the target PostgreSQL major.", eid)
	}
	if atoi(in.Major) < atoi(src) {
		return fail(fmt.Sprintf("dump from PostgreSQL %s cannot be restored into older %s", src, in.Major), "Restore into PostgreSQL "+src+" or newer.", did, eid)
	}
	return pass(fmt.Sprintf("dump from PostgreSQL %s restorable into %s", src, in.Major), did, eid)
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

func lL05(c Ctx) Outcome {
	d, id, ok := dump(c)
	if !ok {
		return unknown("dump not inspected", "")
	}
	if d.Format == "plain" {
		if d.FooterOK {
			return pass("entire plain dump read to its completion footer", id)
		}
		return fail("plain dump is truncated", "", id)
	}
	if d.FullRead == nil {
		return unknown("full read not performed", "Run without --skip-full-read (needs pg_restore).", id)
	}
	if !*d.FullRead {
		return fail("pg_restore failed reading archive data: "+d.FullReadError, "The archive data is corrupt or truncated.", id)
	}
	return pass("pg_restore read every data block to /dev/null without error", id)
}

func lL06(c Ctx) Outcome {
	d, id, _ := dump(c)
	if d.ChecksumMatch == nil {
		return unknown("no checksum sidecar (e.g. dump.sha256) to prove the file is unchanged since it was written", "Write `sha256sum dump > dump.sha256` in the backup job.", id)
	}
	if !*d.ChecksumMatch {
		return fail("SHA-256 does not match "+d.ChecksumFile, "The file changed after it was written.", id)
	}
	return pass("SHA-256 matches "+d.ChecksumFile, id)
}

func lL04(c Ctx) Outcome {
	d, did, _ := dump(c)
	if len(d.Extensions) == 0 {
		return pass("dump requires no extensions", did)
	}
	env, eid, ok := decode[evidence.Env](c, evidence.KindEnv)
	if !ok || len(env.Installs) == 0 {
		return unknown("restore-host extensions unknown", "Run on the restore host.", did)
	}
	in := env.Installs[len(env.Installs)-1]
	for _, x := range env.Installs {
		if c.Policy.TargetVersion != "" && x.Major == c.Policy.TargetVersion {
			in = x
		}
	}
	have := map[string]bool{}
	for _, e := range in.Extensions {
		have[e] = true
	}
	var miss []string
	for _, e := range d.Extensions {
		if !have[e] {
			miss = append(miss, e)
		}
	}
	if len(miss) > 0 {
		return fail(fmt.Sprintf("extensions not installed for PostgreSQL %s: %s", in.Major, strings.Join(miss, ", ")), "Install the extension packages on the restore host.", did, eid)
	}
	return pass(fmt.Sprintf("all %d required extensions available (%s)", len(d.Extensions), strings.Join(d.Extensions, ", ")), did, eid)
}
