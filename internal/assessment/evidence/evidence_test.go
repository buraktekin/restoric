package evidence

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestContentAddressedIDs(t *testing.T) {
	at := time.Unix(100, 0)
	a := MustNew("k", "s", "src", "1", at, map[string]int{"x": 1})
	b := MustNew("k", "s", "src", "1", at, map[string]int{"x": 1})
	c := MustNew("k", "s", "src", "1", at, map[string]int{"x": 2})
	if a.ID != b.ID || a.ID == c.ID || !strings.HasPrefix(a.ID, "sha256:") {
		t.Fatalf("ids %s %s %s", a.ID, b.ID, c.ID)
	}
	if _, err := New("k", "s", "src", "1", at, make(chan int)); err == nil {
		t.Fatal("unmarshalable payload accepted")
	}
}

func TestSetLookupsAndSortedIDs(t *testing.T) {
	at := time.Unix(0, 0)
	var s Set
	s.Add(MustNew("b", "", "", "", at, 2), MustNew("a", "", "", "", at, 1), MustNew("b", "", "", "", at, 3))
	if _, ok := s.First("missing"); ok || len(s.All("b")) != 2 {
		t.Fatal("lookups wrong")
	}
	ids := s.IDs()
	for i := 1; i < len(ids); i++ {
		if ids[i-1] > ids[i] {
			t.Fatalf("ids not sorted: %v", ids)
		}
	}
	var v int
	if e, _ := s.First("a"); e.Decode(&v) != nil || v != 1 {
		t.Fatal("decode")
	}
}

func TestWriteFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "b.json")
	if err := WriteFile(p, Bundle{Items: []Evidence{MustNew("k", "", "", "", time.Unix(0, 0), 1)}}); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(p)
	var b Bundle
	if err := json.Unmarshal(raw, &b); err != nil || b.Schema != Schema || len(b.Items) != 1 {
		t.Fatalf("bundle %+v %v", b, err)
	}
	st, _ := os.Stat(p)
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v: evidence may be sensitive", st.Mode())
	}
	if err := WriteFile(filepath.Join(p, "nope", "x.json"), Bundle{}); err == nil {
		t.Fatal("bad path accepted")
	}
}
