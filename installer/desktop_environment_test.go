package installer

import (
	"runtime"
	"strings"
)

func desktopFixtureEnvironment(environment []string) []string {
	result := make([]string, 0, len(environment))
	for _, item := range environment {
		name, _, _ := strings.Cut(item, "=")
		if runtime.GOOS == "windows" {
			name = strings.ToUpper(name)
		}
		switch name {
		case "BASH_ENV", "ENV", "NODE_OPTIONS", "ELECTRON_RUN_AS_NODE", "VSCODE_PORTABLE", "GHOSTTY_RESOURCES_DIR", "LD_LIBRARY_PATH":
			continue
		}
		result = append(result, item)
	}
	return result
}
