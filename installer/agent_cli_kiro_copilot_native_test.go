package installer

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func exerciseInstalledKiroCLI(t *testing.T, d *NativeDriver, home string, witnesses map[string]string, apply func(Request) Result, base []string) string {
	t.Helper()
	kiro := filepath.Join(home, ".kiro")
	settings := filepath.Join(kiro, "settings", "cli.json")
	for path, contents := range map[string]string{
		settings: "{\n  \"chat.greeting.enabled\": false\n}\n",
		filepath.Join(kiro, "settings", "mcp.json"): "{\"mcpServers\":{}}\n",
		filepath.Join(kiro, "steering", "mine.md"):  "Keep my Kiro steering.\n",
	} {
		writeConfigFixture(t, path, contents)
		witnesses[path] = contents
	}
	selected := append(slices.Clone(base), "kiro-cli")
	apply(Request{Schema: 1, Mode: "apply", Selected: selected})
	pin, ok := d.Archives.Pins["tool.kiro"]
	if !ok {
		t.Fatal("native runner has no Kiro CLI artifact")
	}
	commands := map[string]string{}
	for _, name := range []string{"kiro-cli", "kiro-cli-chat"} {
		command, err := d.Archives.CommandPath("tool.kiro", name)
		if err != nil {
			t.Fatal(err)
		}
		commands[name] = command
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		cmd := exec.CommandContext(ctx, command, "--version")
		cmd.Dir, cmd.Env, cmd.WaitDelay = home, agentCLIEnvironment(home), 2*time.Second
		output, err := agentCLIOutput(ctx, cmd)
		cancel()
		if err != nil || !strings.Contains(string(output), pin.Version) {
			t.Fatalf("pinned %s did not run from its private payload: %v\n%s", name, err, output)
		}
	}
	data, err := os.ReadFile(settings)
	values := map[string]any{}
	if err == nil {
		err = json.Unmarshal(data, &values)
	}
	if err != nil || values["app.disableAutoupdates"] != false || values["chat.greeting.enabled"] != false {
		t.Fatalf("Kiro CLI cannot update itself or lost a personal setting: %q %v", data, err)
	}
	t.Log("installed Kiro CLI: pinned commands run without credentials, self-update on beside personal settings")
	return commands["kiro-cli"]
}

func exerciseInstalledVersionedCLI(t *testing.T, d *NativeDriver, home, resource, name, product string) string {
	t.Helper()
	command := agentCommandPath(t, d, resource, name)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, command, "--version")
	cmd.Dir, cmd.Env, cmd.WaitDelay = home, agentCLIEnvironment(home), 2*time.Second
	output, err := agentCLIOutput(ctx, cmd)
	if pin, pinned := d.Archives.Pins[resource]; err != nil || pinned && !strings.Contains(string(output), pin.Version) {
		t.Fatalf("%s did not run from its installed channel: %v\n%s", product, err, output)
	}
	return command
}

func agentCommandPath(t *testing.T, d *NativeDriver, resource, name string) string {
	t.Helper()
	r, _ := d.Catalog.Resource(resource)
	switch provider := r.Bindings[d.Context.OS].Provider; {
	case provider == npmProvider:
		if d.Context.OS == "windows" {
			name += ".cmd"
		}
		return filepath.Join(d.NPM.binDirectory(), name)
	case isHomebrewPackage(provider):
		return filepath.Join(filepath.Dir(d.Brew.Cellar), "bin", name)
	}
	command, err := d.Archives.CommandPath(resource, name)
	if err != nil {
		t.Fatal(err)
	}
	return command
}
