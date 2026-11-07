package pgdump

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/buraktekin/restoric/internal/assessment/evidence"
)

const body = "--\n-- PostgreSQL database dump\n--\n\n\\restrict KEY1\n\n-- Dumped from database version 16.15 (Ubuntu)\n" +
	"CREATE EXTENSION IF NOT EXISTS pgcrypto WITH SCHEMA public;\nCREATE ROLE app;\nCREATE TABLE t (id int);\n"

func collect(t *testing.T, content string) evidence.Dump {
	t.Helper()
	p := filepath.Join(t.TempDir(), "d.sql")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	_, set, err := Collect(Options{Path: p, Now: time.Unix(0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	var d evidence.Dump
	e, _ := set.First(evidence.KindDump)
	if err := e.Decode(&d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestPlainFooterDetection(t *testing.T) {
	complete := body + "\n--\n-- PostgreSQL database dump complete\n--\n\n\\unrestrict KEY1\n\n"
	cases := map[string]struct {
		content string
		want    bool
	}{
		"complete with restrict":  {complete, true},
		"complete legacy":         {"--\n-- PostgreSQL database dump\n--\nSELECT 1;\n--\n-- PostgreSQL database dump complete\n--\n", true},
		"truncated mid statement": {body[:len(body)-10], false},
		"missing unrestrict":      {body + "--\n-- PostgreSQL database dump complete\n--\n", false},
		"wrong unrestrict key":    {body + "-- PostgreSQL database dump complete\n\\unrestrict OTHER\n", false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			d := collect(t, c.content)
			if d.FooterOK != c.want || d.Format != "plain" {
				t.Fatalf("footer=%v format=%s, want footer=%v", d.FooterOK, d.Format, c.want)
			}
		})
	}
	d := collect(t, complete)
	if d.DumpedFromVersion != "16.15" || !d.ContainsRoles || len(d.Extensions) != 1 || d.Extensions[0] != "pgcrypto" {
		t.Fatalf("metadata %+v", d)
	}
}

func TestCustomFormatAndChecksum(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.dump")
	if err := os.WriteFile(p, []byte("PGDMP\x01\x0e\x00rest"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p+".sha256", []byte("deadbeef  a.dump\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, set, err := Collect(Options{Path: p, Now: time.Unix(0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	var d evidence.Dump
	e, _ := set.First(evidence.KindDump)
	_ = e.Decode(&d)
	if d.Format != "custom" || d.ChecksumMatch == nil || *d.ChecksumMatch {
		t.Fatalf("got %+v", d)
	}
}
