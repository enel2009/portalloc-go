package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// stateFile is the on-disk shape of the reservation file.
type stateFile struct {
	Version int       `json:"version"`
	SavedAt time.Time `json:"saved_at"`
	Leases  []Lease   `json:"leases"`
}

const stateVersion = 1

// LoadState reads reservations from path. A missing or empty file is treated
// as an empty state so the first run needs no setup step.
func LoadState(path string) ([]Lease, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read state: %w", err)
	}
	if len(raw) == 0 {
		return nil, nil
	}
	var state stateFile
	if err := json.Unmarshal(raw, &state); err != nil {
		return nil, fmt.Errorf("decode state: %w", err)
	}
	if state.Version != stateVersion {
		return nil, fmt.Errorf("unsupported state version %d", state.Version)
	}
	return state.Leases, nil
}

// SaveState writes reservations atomically through a sibling temp file, so a
// crash mid-write cannot leave a truncated reservation file behind.
func SaveState(path string, leases []Lease) error {
	state := stateFile{Version: stateVersion, SavedAt: time.Now().UTC(), Leases: leases}
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	raw = append(raw, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(path), ".portalloc-*.json")
	if err != nil {
		return fmt.Errorf("temp state: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("write state: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close state: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace state: %w", err)
	}
	return nil
}
