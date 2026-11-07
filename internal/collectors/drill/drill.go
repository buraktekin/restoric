// Package drill loads, signs and verifies restoric.drill/v1 records.
// Restoric never performs restores; external runners produce these records.
package drill

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/buraktekin/restoric/internal/assessment/evidence"
	"github.com/buraktekin/restoric/internal/version"
)

// SchemaV1 is the drill record schema identifier.
const SchemaV1 = "restoric.drill/v1"

// Parse decodes a record strictly: unknown fields are rejected because they
// would not be covered by the signature.
func Parse(raw []byte) (evidence.DrillRecord, error) {
	var r evidence.DrillRecord
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return r, fmt.Errorf("drill record: %w", err)
	}
	if r.Schema != SchemaV1 {
		return r, fmt.Errorf("drill record: schema %q, want %q", r.Schema, SchemaV1)
	}
	return r, nil
}

func mac(r evidence.DrillRecord, key []byte) (string, error) {
	r.Signature = ""
	canon, err := json.Marshal(r)
	if err != nil {
		return "", err
	}
	m := hmac.New(sha256.New, key)
	m.Write(canon)
	return "hmac-sha256:" + hex.EncodeToString(m.Sum(nil)), nil
}

// Sign sets the record's HMAC-SHA256 signature.
func Sign(r evidence.DrillRecord, key []byte) (evidence.DrillRecord, error) {
	if len(key) < 16 {
		return r, errors.New("drill key must be at least 16 bytes")
	}
	s, err := mac(r, key)
	r.Signature = s
	return r, err
}

// Verify reports whether the signature matches.
func Verify(r evidence.DrillRecord, key []byte) (bool, string) {
	if len(key) == 0 {
		return false, "no verification key (set RESTORIC_DRILL_KEY)"
	}
	if r.Signature == "" {
		return false, "record is unsigned"
	}
	want, err := mac(r, key)
	if err != nil {
		return false, err.Error()
	}
	if !hmac.Equal([]byte(want), []byte(r.Signature)) {
		return false, "signature mismatch (record altered or wrong key)"
	}
	return true, ""
}

// Load reads a record file and turns it into evidence.
func Load(path string, key []byte, now time.Time) (evidence.Evidence, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return evidence.Evidence{}, err
	}
	r, err := Parse(raw)
	if err != nil {
		return evidence.Evidence{}, err
	}
	ok, why := Verify(r, key)
	return evidence.New(evidence.KindDrill, r.BaseHash, "drill:"+r.Runner.Name, version.Version, now,
		evidence.Drill{Record: r, SignatureValid: ok, SignatureProblem: why})
}
