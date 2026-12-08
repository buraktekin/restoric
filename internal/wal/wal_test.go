package wal

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

func TestSegmentRoundTrip(t *testing.T) {
	s, err := ParseSegment("0000000200000001000000FF-abc.gz")
	if err != nil {
		t.Fatal(err)
	}
	if s.TLI != 2 || s.LogID != 1 || s.Seg != 0xFF {
		t.Fatalf("parsed %+v", s)
	}
	next := FromNumber(s.TLI, s.Number(DefaultSegSize)+1, DefaultSegSize)
	if got := next.String(); got != "000000020000000200000000" {
		t.Fatalf("next segment = %s", got)
	}
}

func TestSegmentForLSN(t *testing.T) {
	lsn, err := ParseLSN("0/6000100")
	if err != nil {
		t.Fatal(err)
	}
	if got := SegmentForLSN(1, lsn, DefaultSegSize).String(); got != "000000010000000000000006" {
		t.Fatalf("got %s", got)
	}
	if _, err := ParseLSN("bogus"); err == nil {
		t.Fatal("expected error")
	}
	if _, err := ParseSegment("XYZ"); err == nil {
		t.Fatal("expected error")
	}
}

func TestReadLongHeader(t *testing.T) {
	page := make([]byte, 40)
	page[0], page[1] = 0x13, 0xD1
	page[4] = 1
	page[24] = 0x2A
	page[34] = 0x00
	page[35] = 0x01 // seg size 16 MiB = 0x01000000
	h, err := ReadLongHeader(page)
	if err != nil {
		t.Fatal(err)
	}
	if h.TLI != 1 || h.SysID != 0x2A || h.SegSize != 0x01000000 {
		t.Fatalf("header %+v", h)
	}
	if _, err := ReadLongHeader(page[:10]); err == nil {
		t.Fatal("expected error")
	}
}

func TestValidSegSize(t *testing.T) {
	for n, want := range map[uint64]bool{1 << 20: true, 16 << 20: true, 1 << 30: true, 0: false, 1 << 19: false, 2 << 30: false, 3 << 20: false} {
		if ValidSegSize(n) != want {
			t.Errorf("ValidSegSize(%d) != %v", n, want)
		}
	}
}

func TestSegmentArithmeticAcrossSizes(t *testing.T) {
	for _, size := range []uint64{1 << 20, 16 << 20, 64 << 20, 1 << 30} {
		per := uint64(0x100000000) / size
		last := FromNumber(1, per-1, size)
		next := FromNumber(1, per, size)
		if last.LogID != 0 || next.LogID != 1 || next.Seg != 0 {
			t.Fatalf("size %d: last %+v next %+v", size, last, next)
		}
		if n := next.Number(size); n != per {
			t.Fatalf("size %d: number %d want %d", size, n, per)
		}
	}
}

func FuzzParseSegment(f *testing.F) {
	for _, s := range []string{"000000010000000000000003", "0000000200000001000000FF-abc.gz", "", "XYZ", "00000001000000000000000G"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		seg, err := ParseSegment(s)
		if err != nil {
			return
		}
		// Round trip: a parsed name re-renders to its first 24 characters, upper-cased.
		if got, want := seg.String(), strings.ToUpper(s[:24]); got != want {
			t.Fatalf("round trip %q -> %q", want, got)
		}
	})
}

func FuzzParseLSN(f *testing.F) {
	for _, s := range []string{"0/0", "16/B374D848", "FFFFFFFF/FFFFFFFF", "/", "1/", "x/y"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		lsn, err := ParseLSN(s)
		if err != nil {
			return
		}
		hi, lo, _ := strings.Cut(s, "/")
		if fmt.Sprintf("%X/%X", lsn>>32, lsn&0xFFFFFFFF) != fmt.Sprintf("%X/%X", mustHex(t, hi), mustHex(t, lo)) {
			t.Fatalf("LSN %q parsed as %X", s, lsn)
		}
	})
}

func mustHex(t *testing.T, s string) uint64 {
	t.Helper()
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		t.Fatalf("accepted invalid half %q", s)
	}
	return v
}
