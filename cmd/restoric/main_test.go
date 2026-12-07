package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestExitCodes(t *testing.T) {
	var out, errw bytes.Buffer
	if c := run(nil, &out, &errw); c != 2 {
		t.Fatalf("no args: %d", c)
	}
	if c := run([]string{"version"}, &out, &errw); c != 0 || !strings.Contains(out.String(), "restoric") {
		t.Fatalf("version: %d %q", c, out.String())
	}
	if c := run([]string{"assess", "nope"}, &out, &errw); c != 2 {
		t.Fatalf("bad source: %d", c)
	}
	out.Reset()
	if c := run([]string{"assess", "snapshot", "--manifest", "../../internal/collectors/snapshot/testdata/missing-wal.json"}, &out, &errw); c != 1 ||
		!strings.Contains(out.String(), "NOT_READY") {
		t.Fatalf("snapshot: %d %s", c, out.String())
	}
}
