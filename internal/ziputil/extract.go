// Package ziputil safely extracts ZIP archives using Go's standard library.
package ziputil

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Extract extracts zipPath into targetDir, preventing Zip Slip path traversal,
// and returns the sorted list of top-level entries created in targetDir.
func Extract(zipPath, targetDir string) ([]string, error) {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("open zip %s: %w", zipPath, err)
	}
	defer reader.Close()

	absTarget, err := filepath.Abs(targetDir)
	if err != nil {
		return nil, fmt.Errorf("resolve target dir: %w", err)
	}
	if err := os.MkdirAll(absTarget, 0o755); err != nil {
		return nil, fmt.Errorf("create target dir: %w", err)
	}
	prefix := absTarget + string(filepath.Separator)

	// Validate all entries before writing anything to disk.
	for _, f := range reader.File {
		if err := validateEntryPath(f.Name, absTarget, prefix); err != nil {
			return nil, err
		}
	}

	topLevel := make(map[string]struct{})
	for _, f := range reader.File {
		normalized := strings.ReplaceAll(f.Name, "\\", "/")
		cleaned := filepath.Clean(filepath.FromSlash(normalized))
		if cleaned == "." {
			continue
		}

		parts := strings.Split(cleaned, string(filepath.Separator))
		if len(parts) > 0 && parts[0] != "" {
			topLevel[parts[0]] = struct{}{}
		}

		destPath := filepath.Join(absTarget, cleaned)
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(destPath, 0o755); err != nil {
				return nil, fmt.Errorf("create directory %s: %w", destPath, err)
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
			return nil, fmt.Errorf("create parent dir for %s: %w", destPath, err)
		}

		if err := writeZipFile(f, destPath); err != nil {
			return nil, err
		}
	}

	folders := make([]string, 0, len(topLevel))
	for k := range topLevel {
		folders = append(folders, k)
	}
	sort.Strings(folders)
	return folders, nil
}

func validateEntryPath(rawName, absTarget, prefix string) error {
	normalized := strings.ReplaceAll(rawName, "\\", "/")
	if strings.HasPrefix(normalized, "/") {
		return fmt.Errorf("refusing unsafe absolute archive entry: %q", rawName)
	}
	if len(normalized) >= 2 && normalized[1] == ':' && ((normalized[0] >= 'a' && normalized[0] <= 'z') || (normalized[0] >= 'A' && normalized[0] <= 'Z')) {
		return fmt.Errorf("refusing drive-qualified archive entry: %q", rawName)
	}
	for _, seg := range strings.Split(normalized, "/") {
		if seg == ".." {
			return fmt.Errorf("refusing path traversal archive entry: %q", rawName)
		}
	}

	destPath := filepath.Join(absTarget, filepath.FromSlash(normalized))
	if destPath != absTarget && !strings.HasPrefix(destPath, prefix) {
		return fmt.Errorf("archive entry %q escapes target directory", rawName)
	}
	return nil
}

func writeZipFile(f *zip.File, destPath string) error {
	src, err := f.Open()
	if err != nil {
		return fmt.Errorf("open zip entry %s: %w", f.Name, err)
	}
	defer src.Close()

	mode := f.Mode() & 0o777
	if mode == 0 {
		mode = 0o644
	}

	dst, err := os.OpenFile(destPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return fmt.Errorf("create extracted file %s: %w", destPath, err)
	}

	_, copyErr := io.Copy(dst, src)
	closeErr := dst.Close()
	if copyErr != nil {
		return fmt.Errorf("extract %s: %w", f.Name, copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close %s: %w", destPath, closeErr)
	}
	return nil
}
