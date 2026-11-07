package snapshot

import (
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
