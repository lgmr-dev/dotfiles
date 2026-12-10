package installer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const maxCreatedDirectories = 16

func missingDirectories(path string) ([]string, error) {
	missing := []string{}
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		_, err := os.Lstat(dir)
		if err == nil {
			return missing, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if filepath.Dir(dir) == dir || len(missing) == maxCreatedDirectories {
			return nil, fmt.Errorf("target %s has no existing ancestor within %d folders", path, maxCreatedDirectories)
		}
		missing = append(missing, dir)
	}
}

func validCreatedDirectories(path string, created []string) bool {
	if len(created) > maxCreatedDirectories {
		return false
	}
	dir := path
	for _, recorded := range created {
		if parent := filepath.Dir(dir); parent == dir || recorded != parent {
			return false
		}
		dir = recorded
	}
	return true
}

func removeCreatedDirectories(created []string) (kept string) {
	for _, dir := range created {
		if bound, err := bindConfigDestination(dir); err != nil {
			return dir
		} else if bound != dir {
			return ""
		}
		info, err := os.Lstat(dir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return dir
		}
		if !info.IsDir() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return ""
		}
		removed, err := removeEmptyDirectory(dir)
		if err != nil {
			return dir
		}
		if !removed {
			return ""
		}
	}
	return ""
}
