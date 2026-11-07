// Package snapshot collects evidence about storage snapshot sets, either from
// a Restoric snapshot manifest or from Kubernetes VolumeSnapshot objects.
package snapshot

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/buraktekin/restoric/internal/assessment/evidence"
	"github.com/buraktekin/restoric/internal/domain"
	"github.com/buraktekin/restoric/internal/version"
)

// ManifestSchema identifies Restoric's snapshot-set manifest format.
const ManifestSchema = "restoric.snapshotset/v1"

// Manifest is the provider-neutral input format.
type Manifest struct {
	Schema string `json:"schema"`
	evidence.SnapshotSet
}

// FromManifest reads a restoric.snapshotset/v1 file.
func FromManifest(path string, now time.Time) (domain.RecoveryPoint, evidence.Set, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return domain.RecoveryPoint{}, evidence.Set{}, err
	}
	var m Manifest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return domain.RecoveryPoint{}, evidence.Set{}, fmt.Errorf("snapshot manifest: %w", err)
	}
	if m.Schema != ManifestSchema {
		return domain.RecoveryPoint{}, evidence.Set{}, fmt.Errorf("snapshot manifest: schema %q, want %q", m.Schema, ManifestSchema)
	}
	s := m.SnapshotSet
	if s.Source == "" {
		s.Source = "manifest"
	}
	return build(s, now)
}

// K8sOptions selects snapshots from a VolumeSnapshotList.
type K8sOptions struct {
	Path          string // output of kubectl get volumesnapshot -o json
	Backup        string // value of label cnpg.io/backupName
	Method        string // backup_api | crash_consistent | cold
	PGVersion     string
	ExpectedRoles []string
	Now           time.Time
}

type k8sList struct {
	Items []struct {
		Metadata struct {
			Name        string            `json:"name"`
			Labels      map[string]string `json:"labels"`
			Annotations map[string]string `json:"annotations"`
		} `json:"metadata"`
		Spec struct {
			Source struct {
				PVC string `json:"persistentVolumeClaimName"`
			} `json:"source"`
		} `json:"spec"`
		Status struct {
			BoundContent string    `json:"boundVolumeSnapshotContentName"`
			CreationTime time.Time `json:"creationTime"`
			ReadyToUse   bool      `json:"readyToUse"`
		} `json:"status"`
	} `json:"items"`
}

// cnpgRole maps CloudNativePG's cnpg.io/pvcRole label to Restoric roles.
func cnpgRole(labels map[string]string) string {
	switch labels["cnpg.io/pvcRole"] {
	case "PG_DATA":
		return "data"
	case "PG_WAL":
		return "wal"
	case "PG_TABLESPACE":
		return "tablespace:" + labels["cnpg.io/tablespaceName"]
	}
	return ""
}

// FromKubernetes reads kubectl JSON and selects one CNPG backup's snapshots.
// The CNPG label mapping is unvalidated against a live cluster in v0.0.1.
func FromKubernetes(o K8sOptions) (domain.RecoveryPoint, evidence.Set, error) {
	raw, err := os.ReadFile(o.Path)
	if err != nil {
		return domain.RecoveryPoint{}, evidence.Set{}, err
	}
	var l k8sList
	if err := json.Unmarshal(raw, &l); err != nil {
		return domain.RecoveryPoint{}, evidence.Set{}, fmt.Errorf("volumesnapshot list: %w", err)
	}
	s := evidence.SnapshotSet{Source: "kubernetes", Name: o.Backup, Method: o.Method, PGVersion: o.PGVersion, ExpectedRoles: o.ExpectedRoles}
	for _, it := range l.Items {
		if it.Metadata.Labels["cnpg.io/backupName"] != o.Backup {
			continue
		}
		s.Cluster = it.Metadata.Labels["cnpg.io/cluster"]
		id := it.Status.BoundContent
		if id == "" {
			id = it.Metadata.Name
		}
		s.Volumes = append(s.Volumes, evidence.SnapshotVolume{
			Role: cnpgRole(it.Metadata.Labels), Name: it.Metadata.Name, ID: id,
			Ready: it.Status.ReadyToUse, CreatedAt: it.Status.CreationTime,
		})
	}
	if len(s.Volumes) == 0 {
		return domain.RecoveryPoint{}, evidence.Set{}, errors.New("no VolumeSnapshot carries label cnpg.io/backupName=" + o.Backup)
	}
	return build(s, o.Now)
}

func build(s evidence.SnapshotSet, now time.Time) (domain.RecoveryPoint, evidence.Set, error) {
	sort.Slice(s.Volumes, func(i, j int) bool { return s.Volumes[i].Role+s.Volumes[i].ID < s.Volumes[j].Role+s.Volumes[j].ID })
	sort.Strings(s.ExpectedRoles)
	lines := make([]string, 0, len(s.Volumes))
	comps := make([]string, 0, len(s.Volumes))
	for _, v := range s.Volumes {
		lines = append(lines, v.Role+"="+v.ID)
		comps = append(comps, v.Role+":"+v.ID)
	}
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	var set evidence.Set
	set.Add(evidence.MustNew(evidence.KindSnapshotSet, s.Name, "snapshot-"+s.Source, version.Version, now, s))
	rp := domain.RecoveryPoint{
		Family: domain.FamilySnapshot, ID: s.Cluster + "/" + s.Name, Target: "snapshot point",
		BaseHash: "sha256:" + hex.EncodeToString(sum[:]), Components: comps,
	}
	return rp, set, nil
}
