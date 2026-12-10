package installer

import (
	"fmt"
	"strings"
)

func windowsPowerShellBaselineDiagnostic(output []byte, err error, want string) (string, error) {
	if err == nil {
		if strings.TrimSpace(string(output)) == want {
			return "unmodified PS7 -> Go -> PS5.1 already returns the correct hash", nil
		}
	} else if strings.Contains(string(output), "CommandNotFoundException") && strings.Contains(string(output), "Get-FileHash") {
		return "unmodified PS7 -> Go -> PS5.1 cannot autoload Get-FileHash", nil
	}
	return "", fmt.Errorf("unexpected raw native hash result: %v %s", err, output)
}
