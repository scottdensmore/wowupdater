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
