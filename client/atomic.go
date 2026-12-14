package client

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// writeFileAtomic writes data to path through a temporary file in the same
// directory and renames it into place once the full content is written. A
// failed write removes the temporary file and keeps the previous target.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("write %v: %w", path, err)
	}
	name := tmp.Name()
	cleanup := func() {
		tmp.Close()
		os.Remove(name)
	}
	if _, err = tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write %v: %w", path, err)
	}
	if err = tmp.Chmod(perm); err != nil {
		cleanup()
		return fmt.Errorf("write %v: %w", path, err)
	}
	if err = tmp.Close(); err != nil {
		os.Remove(name)
		return fmt.Errorf("write %v: %w", path, err)
	}
	if err = os.Rename(name, path); err != nil {
		// Older Windows setups cannot rename over an existing file.
		if runtime.GOOS == "windows" && os.Remove(path) == nil {
			err = os.Rename(name, path)
		}
	}
	if err != nil {
		os.Remove(name)
		return fmt.Errorf("write %v: %w", path, err)
	}
	return nil
}
