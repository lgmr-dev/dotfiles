//go:build !darwin

package installer

import "os"

func homebrewDirectoryIdentity(file *os.File) (string, error) {
	return configDirectoryIdentity(file)
}
