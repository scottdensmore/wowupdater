package state

import (
	"testing"
	"time"
)

func TestLoadSaveState(t *testing.T) {
	dir := t.TempDir()

	store, err := Load(dir)
	if err != nil {
		t.Fatalf("Load missing state failed: %v", err)
	}
	if len(store.Addons) != 0 {
		t.Fatalf("expected empty store, got %d entries", len(store.Addons))
	}

	now := time.Now().UTC().Truncate(time.Second)
	store.Addons["BigWigs"] = AddonRecord{
		Provider:  "wowinterface",
		Version:   "v429.1",
		Folders:   []string{"BigWigs", "BigWigs_Core"},
		UpdatedAt: now,
	}
	if err := Save(dir, store); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	reloaded, err := Load(dir)
	if err != nil {
		t.Fatalf("Load reloaded state failed: %v", err)
	}
	rec, ok := reloaded.Addons["BigWigs"]
	if !ok {
		t.Fatal("BigWigs record missing after reload")
	}
	if rec.Version != "v429.1" || len(rec.Folders) != 2 {
		t.Fatalf("unexpected reloaded record: %#v", rec)
	}
}
