package client

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// resolveWriteTarget follows symlinks so an atomic overwrite keeps writing
// through a link the way os.WriteFile does. A dangling link resolves to the
// missing target, which is created.
func resolveWriteTarget(path string) (string, error) {
	for i := 0; i < 40; i++ {
		info, err := os.Lstat(path)
		if err != nil {
			if os.IsNotExist(err) {
				return path, nil
			}
			return "", err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			return path, nil
		}
		dest, err := os.Readlink(path)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(dest) {
			dest = filepath.Join(filepath.Dir(path), dest)
		}
		path = dest
	}
	return "", errors.New("too many levels of symbolic links")
}

// createTempFile opens a new temporary file with perm subject to the umask,
// unlike os.CreateTemp which always uses 0600.
func createTempFile(dir, base string, perm os.FileMode) (*os.File, error) {
	var buf [8]byte
	for i := 0; i < 100; i++ {
		if _, err := rand.Read(buf[:]); err != nil {
			return nil, err
		}
		name := filepath.Join(dir, "."+base+".tmp-"+hex.EncodeToString(buf[:]))
		file, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
		if err == nil {
			return file, nil
		}
		if !os.IsExist(err) {
			return nil, err
		}
	}
	return nil, errors.New("cannot create a temporary file")
}

// writeFileAtomic writes data to path through a temporary file in the same
// directory and renames it into place once the full content is written. A
// failed write removes the temporary file and keeps the previous target.
//
// Symlinks are followed, an existing target keeps its permissions, and a
// target that cannot be opened for writing (read-only file, directory) fails
// before anything is replaced.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	target, err := resolveWriteTarget(path)
	if err != nil {
		return fmt.Errorf("write %v: %w", path, err)
	}

	mode := perm
	exists := false
	info, err := os.Stat(target)
	switch {
	case err == nil:
		file, openErr := os.OpenFile(target, os.O_WRONLY, 0)
		if openErr != nil {
			return fmt.Errorf("write %v: %w", path, openErr)
		}
		file.Close()
		exists = true
		mode = info.Mode().Perm()
	case os.IsNotExist(err):
	default:
		return fmt.Errorf("write %v: %w", path, err)
	}

	tmp, err := createTempFile(filepath.Dir(target), filepath.Base(target), mode)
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
	if exists {
		// The umask applied at creation; restore the permissions of the file
		// being replaced.
		if err = tmp.Chmod(mode); err != nil {
			cleanup()
			return fmt.Errorf("write %v: %w", path, err)
		}
	}
	if err = tmp.Close(); err != nil {
		os.Remove(name)
		return fmt.Errorf("write %v: %w", path, err)
	}
	if err = os.Rename(name, target); err != nil {
		// Older Windows setups cannot rename over an existing file. Only a
		// regular file may be removed: an empty directory at the target must
		// keep failing instead of being destroyed.
		if runtime.GOOS == "windows" {
			if existing, statErr := os.Lstat(target); statErr == nil && existing.Mode().IsRegular() {
				if os.Remove(target) == nil {
					err = os.Rename(name, target)
				}
			}
		}
	}
	if err != nil {
		os.Remove(name)
		return fmt.Errorf("write %v: %w", path, err)
	}
	return nil
}
