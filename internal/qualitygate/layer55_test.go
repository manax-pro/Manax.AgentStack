package qualitygate

import (
	"path/filepath"
	"testing"
	"time"
)

func TestLayer55TrustRootRegistryPersistsAndDeletes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "trust-roots.json")
	root := TrustRoot{KeyID: "ci", Algorithm: SignatureAlgorithmEd25519, PublicKeyBase64: "abc", NotBefore: time.Now().UTC().Add(-time.Hour), NotAfter: time.Now().UTC().Add(24 * time.Hour)}
	saved, err := SaveTrustRootRegistry(path, TrustRootRegistryInput{CurrentKeyID: "ci", RotationDays: 45, Roots: []TrustRoot{root}})
	if err != nil {
		t.Fatalf("SaveTrustRootRegistry failed: %v", err)
	}
	if saved.Registry.CurrentKeyID != "ci" || len(saved.Registry.Roots) != 1 || !saved.Report.CurrentRootTrusted {
		t.Fatalf("unexpected saved registry: %+v", saved)
	}
	loaded, err := LoadTrustRootRegistry(path)
	if err != nil || loaded.CurrentKeyID != "ci" || loaded.RotationDays != 45 {
		t.Fatalf("unexpected loaded registry: %+v err=%v", loaded, err)
	}
	if err := DeleteTrustRootRegistry(path); err != nil {
		t.Fatalf("DeleteTrustRootRegistry failed: %v", err)
	}
	empty, err := LoadTrustRootRegistry(path)
	if err != nil || len(empty.Roots) != 0 {
		t.Fatalf("expected empty registry after delete, got %+v err=%v", empty, err)
	}
}
