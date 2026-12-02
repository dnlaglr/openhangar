package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

type repoConfig struct {
	Copy []string `json:"copy"`
}

func loadConfig(repo string) (repoConfig, error) {
	var cfg repoConfig
	for _, name := range []string{"hangar.json", "hangar.local.json"} {
		data, err := os.ReadFile(filepath.Join(repo, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return cfg, err
		}
		if err := json.Unmarshal(data, &cfg); err != nil {
			return cfg, fmt.Errorf("%s: %w", name, err)
		}
	}

	return cfg, nil
}

func copyFiles(src, dst string, names []string) error {
	from, err := os.OpenRoot(src)
	if err != nil {
		return err
	}
	defer from.Close()

	to, err := os.OpenRoot(dst)
	if err != nil {
		return err
	}
	defer to.Close()

	for _, name := range names {
		if err := copyEntry(from, to, path.Clean(name)); err != nil {
			return fmt.Errorf("copy %s: %w", name, err)
		}
	}

	return nil
}

func copyEntry(from, to *os.Root, name string) error {
	err := fs.WalkDir(from.FS(), name, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return to.MkdirAll(filepath.FromSlash(p), 0o750)
		}

		return copyFile(from, to, filepath.FromSlash(p))
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return err
}

func copyFile(from, to *os.Root, name string) error {
	src, err := from.Open(name)
	if err != nil {
		return err
	}
	defer src.Close()

	info, err := src.Stat()
	if err != nil {
		return err
	}
	if err := to.MkdirAll(filepath.Dir(name), 0o750); err != nil {
		return err
	}

	dst, err := to.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)

	return errors.Join(err, dst.Close())
}
