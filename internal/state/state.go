// Package state persists locally installed addon versions and extracted folders.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const StateFileName = ".wowupdater-state.json"

// AddonRecord tracks the installed version and folders for a single addon.
type AddonRecord struct {
	Provider  string    `json:"provider"`
	Version   string    `json:"version"`
	Folders   []string  `json:"folders,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Store holds installed addon state for one AddOns directory.
type Store struct {
	Addons map[string]AddonRecord `json:"addons"`
}

// Load reads .wowupdater-state.json from addonsDir, returning an empty Store if absent.
func Load(addonsDir string) (*Store, error) {
	path := filepath.Join(addonsDir, StateFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &Store{Addons: make(map[string]AddonRecord)}, nil
		}
		return nil, fmt.Errorf("read state %s: %w", path, err)
	}

	var store Store
	if err := json.Unmarshal(data, &store); err != nil {
		return nil, fmt.Errorf("parse state %s: %w", path, err)
	}
	if store.Addons == nil {
		store.Addons = make(map[string]AddonRecord)
	}
	return &store, nil
}

// Save atomically writes .wowupdater-state.json to addonsDir.
func Save(addonsDir string, store *Store) error {
	if store == nil {
		return errors.New("state store is nil")
	}
	if store.Addons == nil {
		store.Addons = make(map[string]AddonRecord)
	}
	if err := os.MkdirAll(addonsDir, 0o755); err != nil {
		return fmt.Errorf("create addons dir: %w", err)
	}

	data, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal state: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(addonsDir, ".wowupdater-state-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp state file: %w", err)
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("write temp state file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp state file: %w", err)
	}

	finalPath := filepath.Join(addonsDir, StateFileName)
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("rename state file: %w", err)
	}
	return nil
}
