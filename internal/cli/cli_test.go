package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitAddListRemoveAndHelp(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "addons.yaml")
	wowPath := filepath.Join(dir, "WoW")

	var out, errOut bytes.Buffer
	if code := Run(context.Background(), []string{"--help"}, &out, &errOut); code != 0 {
		t.Fatalf("help exited %d: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "wowupdater") {
		t.Fatalf("unexpected help output: %s", out.String())
	}

	out.Reset()
	errOut.Reset()
	if code := Run(context.Background(), []string{"init", "-c", cfgPath}, &out, &errOut); code != 0 {
		t.Fatalf("init exited %d: %s", code, errOut.String())
	}

	out.Reset()
	errOut.Reset()
	if code := Run(context.Background(), []string{"add", "-c", cfgPath, "github", "Details", "Tercioo/Details-Damage-Meter"}, &out, &errOut); code != 0 {
		t.Fatalf("add exited %d: %s", code, errOut.String())
	}

	out.Reset()
	errOut.Reset()
	if code := Run(context.Background(), []string{"list", "-c", cfgPath, "-p", wowPath}, &out, &errOut); code != 0 {
		t.Fatalf("list exited %d: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "Details") || !strings.Contains(out.String(), "BigWigs") {
		t.Fatalf("expected BigWigs and Details in list output:\n%s", out.String())
	}

	out.Reset()
	errOut.Reset()
	if code := Run(context.Background(), []string{"remove", "-c", cfgPath, "-p", wowPath, "Details"}, &out, &errOut); code != 0 {
		t.Fatalf("remove exited %d: %s", code, errOut.String())
	}

	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if strings.Contains(string(raw), "Details:") {
		t.Fatalf("Details should have been removed from config:\n%s", string(raw))
	}
}

func TestLegacyConfigIsNotRewritten(t *testing.T) {
	fixtures := map[string]string{
		"legacy only": "# Old addon list\nWoWinterface:\n  Old: 5086\nAce: null\nUiWoWnet: {}\n",
		"old casing":  "WoWinterface: {Old: 5086}\n",
		"mixed":       "github:\n  Details: example/details\nAce:\n  Old: old-slug\n",
		"merged":      "defaults: &legacy {UiWoWnet: {Old: old-record}}\n<<: *legacy\ngithub: {Details: example/details}\n",
	}
	for name, raw := range fixtures {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "addons.yaml")
			if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
				t.Fatal(err)
			}
			for _, args := range [][]string{
				{"status", "-c", path, "-p", dir},
				{"list", "-c", path, "-p", dir},
				{"add", "-c", path, "github", "New", "example/new"},
				{"remove", "-c", path, "-p", dir, "--purge", "Details"},
				{"init", "-c", path, "--force"},
			} {
				var out, errOut bytes.Buffer
				if code := Run(context.Background(), args, &out, &errOut); code != 1 {
					t.Fatalf("%s exit = %d; stdout %q, stderr %q", args[0], code, out.String(), errOut.String())
				}
				if !strings.Contains(errOut.String(), "legacy addons configuration") ||
					!strings.Contains(errOut.String(), "migrate manually") {
					t.Fatalf("%s missing migration diagnostic: %q", args[0], errOut.String())
				}
				got, err := os.ReadFile(path)
				if err != nil || string(got) != raw {
					t.Fatalf("%s changed config: got %q, err %v", args[0], got, err)
				}
			}
		})
	}
}
