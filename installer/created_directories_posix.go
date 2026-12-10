//go:build !windows

package installer

import (
	"errors"
	"os"
	"syscall"
)

func removeEmptyDirectory(dir string) (bool, error) {
	err := syscall.Rmdir(dir)
	switch {
	case err == nil, errors.Is(err, syscall.ENOENT):
		return true, nil
	case errors.Is(err, syscall.ENOTEMPTY), errors.Is(err, syscall.EEXIST), errors.Is(err, syscall.ENOTDIR):
		return false, nil
	}
	return false, err
}

func removeOwned(path string) error {
	return os.Remove(path)
}
