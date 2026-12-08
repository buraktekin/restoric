package snapshot

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/buraktekin/restoric/internal/assessment/evidence"
)

func TestManifestAndHashStability(t *testing.T) {
	rp, set, err := FromManifest("testdata/crash-cg.json", time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	rp2, _, _ := FromManifest("testdata/crash-cg.json", time.Unix(99, 0))
	if rp.BaseHash != rp2.BaseHash || rp.ID != "pg-main/nightly-2026-11-07" {
		t.Fatalf("unstable recovery point %+v vs %+v", rp, rp2)
	}
	if _, ok := set.First(evidence.KindSnapshotSet); !ok {
		t.Fatal("no evidence")
	}
}

func TestKubernetesSelection(t *testing.T) {
	_, set, err := FromKubernetes(K8sOptions{Path: "testdata/k8s-cnpg.json", Backup: "pg-main-20261107", Method: "backup_api", PGVersion: "16"})
	if err != nil {
		t.Fatal(err)
	}
	e, _ := set.First(evidence.KindSnapshotSet)
	var s evidence.SnapshotSet
	_ = e.Decode(&s)
	if len(s.Volumes) != 2 || s.Volumes[0].Role != "data" || s.Volumes[1].Role != "wal" || s.Volumes[1].Ready {
		t.Fatalf("selected %+v", s.Volumes)
	}
	if _, _, err := FromKubernetes(K8sOptions{Path: "testdata/k8s-cnpg.json", Backup: "nope"}); err == nil {
		t.Fatal("expected error for unknown backup")
	}
}

func TestManifestRejectsUnknownFieldsAndSchema(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"unknown field": `{"schema":"restoric.snapshotset/v1","bogus":1}`,
		"wrong schema":  `{"schema":"other"}`,
		"not json":      `{`,
	}
	for name, body := range cases {
		p := dir + "/" + strings.ReplaceAll(name, " ", "_") + ".json"
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := FromManifest(p, time.Unix(0, 0)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, _, err := FromManifest(dir+"/missing.json", time.Unix(0, 0)); err == nil {
		t.Error("missing file accepted")
	}
}

func TestTablespaceRoleAndSourceDefault(t *testing.T) {
	p := t.TempDir() + "/ts.json"
	body := `{"schema":"restoric.snapshotset/v1","name":"n","method":"cold","volumes":[{"role":"tablespace:ts1","name":"t","id":"1","ready":true}]}`
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	_, set, err := FromManifest(p, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	var s evidence.SnapshotSet
	e, _ := set.First(evidence.KindSnapshotSet)
	if err := e.Decode(&s); err != nil || s.Source != "manifest" || s.Volumes[0].Role != "tablespace:ts1" {
		t.Fatalf("set %+v", s)
	}
}

func TestCNPGRoleMapping(t *testing.T) {
	for labels, want := range map[string]string{"PG_DATA": "data", "PG_WAL": "wal", "PG_TABLESPACE": "tablespace:ts9", "OTHER": ""} {
		l := map[string]string{"cnpg.io/pvcRole": labels, "cnpg.io/tablespaceName": "ts9"}
		if got := cnpgRole(l); got != want {
			t.Errorf("%s -> %q want %q", labels, got, want)
		}
	}
}

func TestKubernetesBadInput(t *testing.T) {
	p := t.TempDir() + "/bad.json"
	if err := os.WriteFile(p, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := FromKubernetes(K8sOptions{Path: p, Backup: "x"}); err == nil {
		t.Fatal("bad JSON accepted")
	}
	if _, _, err := FromKubernetes(K8sOptions{Path: p + ".missing", Backup: "x"}); err == nil {
		t.Fatal("missing file accepted")
	}
}

func FuzzManifest(f *testing.F) {
	raw, _ := os.ReadFile("testdata/crash-cg.json")
	f.Add(raw)
	f.Add([]byte(`{"schema":"restoric.snapshotset/v1"}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		p := t.TempDir() + "/m.json"
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		rp, _, err := FromManifest(p, time.Unix(0, 0))
		if err == nil && !strings.HasPrefix(rp.BaseHash, "sha256:") {
			t.Fatalf("accepted manifest without base hash: %+v", rp)
		}
	})
}
