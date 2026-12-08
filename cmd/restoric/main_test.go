package main

import (
	"bytes"
	"os"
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

func TestUseColor(t *testing.T) {
	var buf bytes.Buffer
	if on, _ := useColor(&buf, "always"); !on {
		t.Fatal("always must colour")
	}
	if on, _ := useColor(&buf, "auto"); on {
		t.Fatal("auto must not colour a non-terminal")
	}
	if _, err := useColor(&buf, "rainbow"); err == nil {
		t.Fatal("expected error for unknown mode")
	}
	t.Setenv("NO_COLOR", "1")
	if on, _ := useColor(os.Stdout, "auto"); on {
		t.Fatal("NO_COLOR must disable auto colour")
	}
}
