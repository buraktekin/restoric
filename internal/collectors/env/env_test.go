package env

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/buraktekin/restoric/internal/assessment/evidence"
)

func fakeBin(t *testing.T, versionLine string, exts ...string) string {
	t.Helper()
	root := t.TempDir()
	bin, share := filepath.Join(root, "bin"), filepath.Join(root, "share")
	if err := os.MkdirAll(filepath.Join(share, "extension"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, e := range exts {
		if err := os.WriteFile(filepath.Join(share, "extension", e+".control"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("postgres", fmt.Sprintf("echo '%s'\n", versionLine))
	write("pg_config", fmt.Sprintf("echo '%s'\n", share))
	return bin
}

func probe(t *testing.T, dirs ...string) evidence.Env {
	t.Helper()
	var e evidence.Env
	if err := Collect(dirs, time.Unix(0, 0)).Decode(&e); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestVersionFormats(t *testing.T) {
	for line, want := range map[string]string{
		"postgres (PostgreSQL) 16.4":                             "16.4",
		"postgres (PostgreSQL) 18.1 (Ubuntu 18.1-1.pgdg24.04+2)": "18.1",
		"postgres (PostgreSQL) 19beta1":                          "19",
		"postgres (PostgreSQL) 14.19 (Debian 14.19-1.pgdg120+1)": "14.19",
	} {
		e := probe(t, fakeBin(t, line))
		if len(e.Installs) != 1 || e.Installs[0].Version != want {
			t.Errorf("%q -> %+v, want %s", line, e.Installs, want)
		}
	}
}

func TestSortedDedupedAndExtensions(t *testing.T) {
	b9 := fakeBin(t, "postgres (PostgreSQL) 9.6.24")
	b14 := fakeBin(t, "postgres (PostgreSQL) 14.10", "pgcrypto", "amcheck")
	b14b := fakeBin(t, "postgres (PostgreSQL) 14.11")
	b18 := fakeBin(t, "postgres (PostgreSQL) 18.1")
	e := probe(t, b18, b14, b9, b14b, filepath.Join(t.TempDir(), "missing"))
	var majors []string
	for _, in := range e.Installs {
		majors = append(majors, in.Major)
	}
	if fmt.Sprint(majors) != "[9 14 18]" {
		t.Fatalf("majors %v: want numeric order, one per major", majors)
	}
	if fmt.Sprint(e.Installs[1].Extensions) != "[amcheck pgcrypto]" || e.Installs[1].BinDir != b14 {
		t.Fatalf("14 install %+v", e.Installs[1])
	}
}

func TestNotPostgres(t *testing.T) {
	if e := probe(t, fakeBin(t, "something else 1.0")); len(e.Installs) != 0 {
		t.Fatalf("installs %+v", e.Installs)
	}
}
