// Package wal implements PostgreSQL WAL segment naming and LSN arithmetic.
package wal

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
)

// DefaultSegSize is PostgreSQL's default WAL segment size.
const DefaultSegSize = 16 * 1024 * 1024

// ValidSegSize reports whether n is a WAL segment size PostgreSQL accepts:
// a power of two from 1 MiB to 1 GiB.
func ValidSegSize(n uint64) bool {
	return n >= 1<<20 && n <= 1<<30 && n&(n-1) == 0
}

// Segment identifies one WAL segment file.
type Segment struct {
	TLI   uint32
	LogID uint32
	Seg   uint32
}

// ParseSegment parses a 24-hex-digit segment name, ignoring any suffix.
func ParseSegment(name string) (Segment, error) {
	if len(name) < 24 {
		return Segment{}, fmt.Errorf("wal: %q is not a segment name", name)
	}
	var p [3]uint32
	for i := range p {
		v, err := strconv.ParseUint(name[i*8:i*8+8], 16, 32)
		if err != nil {
			return Segment{}, fmt.Errorf("wal: %q is not a segment name", name)
		}
		p[i] = uint32(v)
	}
	return Segment{TLI: p[0], LogID: p[1], Seg: p[2]}, nil
}

// String returns the canonical file name.
func (s Segment) String() string { return fmt.Sprintf("%08X%08X%08X", s.TLI, s.LogID, s.Seg) }

// segsPerLogID is the number of segments per 4 GiB log id.
func segsPerLogID(segSize uint64) uint64 { return 0x100000000 / segSize }

// Number returns the absolute segment number (timeline excluded).
func (s Segment) Number(segSize uint64) uint64 {
	return uint64(s.LogID)*segsPerLogID(segSize) + uint64(s.Seg)
}

// FromNumber builds a segment on a timeline from an absolute number.
func FromNumber(tli uint32, n, segSize uint64) Segment {
	per := segsPerLogID(segSize)
	return Segment{TLI: tli, LogID: uint32(n / per), Seg: uint32(n % per)}
}

// ParseLSN parses "X/Y" into a 64-bit LSN.
func ParseLSN(s string) (uint64, error) {
	hi, lo, ok := strings.Cut(s, "/")
	if !ok {
		return 0, fmt.Errorf("wal: invalid LSN %q", s)
	}
	h, err1 := strconv.ParseUint(hi, 16, 32)
	l, err2 := strconv.ParseUint(lo, 16, 32)
	if err1 != nil || err2 != nil {
		return 0, fmt.Errorf("wal: invalid LSN %q", s)
	}
	return h<<32 | l, nil
}

// SegmentForLSN returns the segment containing lsn on a timeline.
func SegmentForLSN(tli uint32, lsn, segSize uint64) Segment {
	return FromNumber(tli, lsn/segSize, segSize)
}

// LongHeader holds the fields Restoric reads from a segment's first page.
type LongHeader struct {
	Magic    uint16
	TLI      uint32
	SysID    uint64
	SegSize  uint32
	BlckSize uint32
}

// ReadLongHeader decodes XLogLongPageHeaderData from the first page.
func ReadLongHeader(page []byte) (LongHeader, error) {
	if len(page) < 40 {
		return LongHeader{}, fmt.Errorf("wal: page too short (%d bytes)", len(page))
	}
	le := binary.LittleEndian
	return LongHeader{
		Magic:    le.Uint16(page[0:2]),
		TLI:      le.Uint32(page[4:8]),
		SysID:    le.Uint64(page[24:32]),
		SegSize:  le.Uint32(page[32:36]),
		BlckSize: le.Uint32(page[36:40]),
	}, nil
}
