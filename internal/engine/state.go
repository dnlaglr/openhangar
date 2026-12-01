package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const (
	lockName = "engine.lock"
	infoName = "engine.json"
)

type Info struct {
	PID        int    `json:"pid"`
	Version    string `json:"version"`
	APIVersion int    `json:"api_version"`
	URL        string `json:"url"`
	Token      string `json:"token"`
}

func ReadInfo(dataDir string) (Info, error) {
	var info Info
	b, err := os.ReadFile(filepath.Join(dataDir, infoName))
	if err != nil {
		return info, err
	}

	return info, json.Unmarshal(b, &info)
}

func writeInfo(dataDir string, info Info) error {
	b, err := json.Marshal(info)
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dataDir, infoName+".*")
	if err != nil {
		return err
	}

	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		return err
	}

	if err := tmp.Close(); err != nil {
		return err
	}

	return os.Rename(tmp.Name(), filepath.Join(dataDir, infoName))
}

func acquireLock(dataDir string) (*os.File, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}

	f, err := os.OpenFile(filepath.Join(dataDir, lockName), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}

	if err := lockFile(f); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("another engine is running in %s: %w", dataDir, err)
	}

	return f, nil
}
