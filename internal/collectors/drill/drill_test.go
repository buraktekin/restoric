package drill

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/buraktekin/restoric/internal/assessment/evidence"
)

var key = []byte("0123456789abcdef0123")

func record() evidence.DrillRecord {
	return evidence.DrillRecord{Schema: SchemaV1, BaseHash: "sha256:aa", FinishedAt: time.Unix(1, 0).UTC(), ReachedConsistency: true}
}

func TestSignVerifyTamper(t *testing.T) {
	r, err := Sign(record(), key)
	if err != nil {
		t.Fatal(err)
	}
	if ok, why := Verify(r, key); !ok {
		t.Fatal(why)
	}
	r.ReachedConsistency = false
	if ok, _ := Verify(r, key); ok {
		t.Fatal("tampered record verified")
	}
	if ok, _ := Verify(record(), key); ok {
		t.Fatal("unsigned record verified")
	}
	if _, err := Sign(record(), []byte("short")); err == nil {
		t.Fatal("short key accepted")
	}
}

func TestParseRejectsUnknownFieldsAndSchema(t *testing.T) {
	if _, err := Parse([]byte(`{"schema":"restoric.drill/v1","extra":1}`)); err == nil {
		t.Fatal("unknown field accepted")
	}
	if _, err := Parse([]byte(`{"schema":"other"}`)); err == nil {
		t.Fatal("wrong schema accepted")
	}
}

func TestLoad(t *testing.T) {
	r, _ := Sign(record(), key)
	raw, _ := json.Marshal(r)
	p := filepath.Join(t.TempDir(), "d.json")
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	e, err := Load(p, key, time.Unix(2, 0))
	if err != nil {
		t.Fatal(err)
	}
	var d evidence.Drill
	if err := e.Decode(&d); err != nil || !d.SignatureValid {
		t.Fatalf("load: %v %+v", err, d)
	}
}

func TestSignatureCoversEveryField(t *testing.T) {
	base, _ := Sign(record(), key)
	mutations := map[string]func(*evidence.DrillRecord){
		"base_hash":   func(r *evidence.DrillRecord) { r.BaseHash = "sha256:bb" },
		"finished_at": func(r *evidence.DrillRecord) { r.FinishedAt = r.FinishedAt.Add(time.Second) },
		"consistency": func(r *evidence.DrillRecord) { r.ReachedConsistency = false },
		"connections": func(r *evidence.DrillRecord) { r.AcceptedConnections = true },
		"validations": func(r *evidence.DrillRecord) {
			r.Validations = append(r.Validations, evidence.DrillValidation{Check: "amcheck", Result: "pass"})
		},
		"runner":     func(r *evidence.DrillRecord) { r.Runner.Name = "x" },
		"pg_version": func(r *evidence.DrillRecord) { r.PGVersion = "17" },
		"target":     func(r *evidence.DrillRecord) { r.Target = "t" },
		"family":     func(r *evidence.DrillRecord) { r.Family = "logical" },
	}
	for name, mut := range mutations {
		r := base
		mut(&r)
		if ok, _ := Verify(r, key); ok {
			t.Errorf("changing %s kept the signature valid", name)
		}
	}
	if ok, why := Verify(base, nil); ok || why == "" {
		t.Fatal("verification without a key must fail with a reason")
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte(`{"schema":"restoric.drill/v1","base_hash":"sha256:aa"}`))
	f.Add([]byte(`{"schema":"restoric.drill/v1","extra":true}`))
	f.Add([]byte(`[]`))
	f.Fuzz(func(t *testing.T, b []byte) {
		r, err := Parse(b)
		if err == nil && r.Schema != SchemaV1 {
			t.Fatalf("accepted schema %q", r.Schema)
		}
	})
}
