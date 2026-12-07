package wal

import "testing"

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
