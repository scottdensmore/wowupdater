package ziputil

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func createTestZip(t *testing.T, path string, entries map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create zip: %v", err)
	}
	defer f.Close()

	w := zip.NewWriter(f)
	for name, content := range entries {
		entry, err := w.Create(name)
		if err != nil {
			t.Fatalf("create entry %s: %v", name, err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatalf("write entry %s: %v", name, err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
}

func TestExtractValidAndZipSlip(t *testing.T) {
	root := t.TempDir()
	validZip := filepath.Join(root, "valid.zip")
	target := filepath.Join(root, "AddOns")

	createTestZip(t, validZip, map[string]string{
		"BigWigs/BigWigs.toc":      "## Title: BigWigs\n",
		"BigWigs_Core/Core.toc":    "## Title: Core\n",
	})

	folders, err := Extract(validZip, target)
	if err != nil {
		t.Fatalf("Extract failed: %v", err)
	}
	if len(folders) != 2 || folders[0] != "BigWigs" || folders[1] != "BigWigs_Core" {
		t.Fatalf("unexpected folders: %#v", folders)
	}

	data, err := os.ReadFile(filepath.Join(target, "BigWigs", "BigWigs.toc"))
	if err != nil || string(data) != "## Title: BigWigs\n" {
		t.Fatalf("extracted file mismatch: %v %q", err, string(data))
	}

	evilZip := filepath.Join(root, "evil.zip")
	createTestZip(t, evilZip, map[string]string{
		"../escape.txt": "pwned",
	})
	if _, err := Extract(evilZip, target); err == nil {
		t.Fatal("expected Zip Slip error")
	}
	if _, err := os.Stat(filepath.Join(root, "escape.txt")); !os.IsNotExist(err) {
		t.Fatal("Zip Slip wrote outside target directory")
	}
}
