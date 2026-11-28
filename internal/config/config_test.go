package config

import (
	"path/filepath"
	"testing"
)

func TestNormalizeFlavor(t *testing.T) {
	cases := map[string]string{
		"":            "_retail_",
		"retail":      "_retail_",
		"CLASSIC":     "_classic_",
		"classic_era": "_classic_era_",
		"ptr":         "_ptr_",
		"_beta_":      "_beta_",
	}
	for input, want := range cases {
		got, err := NormalizeFlavor(input)
		if err != nil {
			t.Fatalf("NormalizeFlavor(%q) unexpected error: %v", input, err)
		}
		if got != want {
			t.Fatalf("NormalizeFlavor(%q) = %q, want %q", input, got, want)
		}
	}

	if _, err := NormalizeFlavor("unknown"); err == nil {
		t.Fatal("expected error for unknown flavor")
	}
}

func TestResolveAddOnsDir(t *testing.T) {
	got, err := ResolveAddOnsDir("/Applications/World of Warcraft", "retail")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := filepath.Join("/Applications/World of Warcraft", "_retail_", "Interface", "AddOns")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	got, err = ResolveAddOnsDir("/Games/WoW/_classic_era_", "retail")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want = filepath.Join("/Games/WoW/_classic_era_", "Interface", "AddOns")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	direct := filepath.Join("/Games/WoW", "_retail_", "Interface", "AddOns")
	got, err = ResolveAddOnsDir(direct, "classic")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != direct {
		t.Fatalf("got %q, want %q", got, direct)
	}
}

func TestLoadSaveAddRemove(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "addons.yaml")

	cfg := &Config{Flavor: "retail"}
	if err := cfg.AddAddon("wowinterface", "BigWigs", "5086"); err != nil {
		t.Fatalf("AddAddon failed: %v", err)
	}
	if err := cfg.AddAddon("github", "Details", "Tercioo/Details-Damage-Meter"); err != nil {
		t.Fatalf("AddAddon failed: %v", err)
	}
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	specs := loaded.AllAddons()
	if len(specs) != 2 {
		t.Fatalf("expected 2 addons, got %d", len(specs))
	}

	removed, err := loaded.RemoveAddon("bigwigs")
	if err != nil || !removed {
		t.Fatalf("RemoveAddon failed: removed=%v err=%v", removed, err)
	}
	if len(loaded.AllAddons()) != 1 {
		t.Fatalf("expected 1 addon after remove, got %d", len(loaded.AllAddons()))
	}
}
