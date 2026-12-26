package store

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Device is a previously paired phone. Ports are never persisted.
type Device struct {
	GUID        string `json:"guid"`
	Serial      string `json:"serial"`
	DisplayName string `json:"display_name"`
}

type fileData struct {
	Devices []Device `json:"devices"`
}

// Store persists paired device identity on this Mac.
type Store struct {
	Path string
}

func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Sia", "paired.json"), nil
}

func (s *Store) Load() ([]Device, error) {
	data, err := os.ReadFile(s.Path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var f fileData
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	return f.Devices, nil
}

func (s *Store) Save(devices []Device) error {
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(fileData{Devices: devices}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.Path, data, 0o600)
}

func (s *Store) Paired() bool {
	devs, err := s.Load()
	return err == nil && len(devs) > 0
}
