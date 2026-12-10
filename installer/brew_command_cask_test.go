package installer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func claudeCaskMetadata(binary string) string {
	return `{"token":"claude-code","full_token":"claude-code","tap":"homebrew/cask","sha256":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","depends_on":{},"artifacts":[` + binary + `,{"zap":[{"trash":["~/.claude.json*"],"rmdir":"~/.claude"}]}]}`
}

func TestAgentCaskLifecycleAcceptsVendorUpgrades(t *testing.T) {
	for _, binary := range []string{
		`{"binary":["claude"],"target":"$HOMEBREW_PREFIX/bin/claude"}`,
		`{"binary":["bin/claude"]}`,
		`{"binary":["claude.app/claude",{"target":"$HOMEBREW_PREFIX/bin/claude"}]}`,
		`{"binary":["claude-aarch64-apple-darwin",{"target":"claude"}]}`,
		`{"binary":["claude"],"target":"<prefix>/bin/claude"}`,
		`compact:{"binary":["claude"],"target":"<prefix>/bin/claude"}`,
	} {
		t.Run(binary, func(t *testing.T) { exerciseAgentCask(t, binary) })
	}
}

func TestAgentCaskRefusesARedirectedCommand(t *testing.T) {
	for _, binary := range []string{
		`{"binary":["claude"],"target":"/usr/local/libexec/claude"}`,
		`{"binary":["other"]}`,
		`{"binary":["claude",{"target":"$HOMEBREW_PREFIX/sbin/claude"}]}`,
		`{"binary":["claude",{"target":"$HOMEBREW_PREFIX/bin/claude","extra":"1"}]}`,
		`{"binary":["/usr/bin/claude"]}`,
		`{"binary":["../../claude"]}`,
		`{"binary":["claude"],"target":"bin/claude"}`,
		`{"binary":["claude"]},{"generate_completions_from_executable":["claude","completion"],"target":"/usr/local/bin/claude"}`,
	} {
		t.Run(binary, func(t *testing.T) {
			c, commands, _ := agentCaskFixture(t, binary)
			request := Request{Schema: 1, Mode: "apply", Selected: []string{"claude"}}
			preview, err := c.Dispatch(context.Background(), request)
			if err == nil {
				request.ExpectedPlan = preview.Plan.ID
				_, err = c.Dispatch(context.Background(), request)
			}
			if err == nil || len(*commands) != 0 {
				t.Fatal("a redirected cask command reached Homebrew", *commands, err)
			}
		})
	}
}

func exerciseAgentCask(t *testing.T, binaryArtifact string) {
	if runtime.GOOS == "windows" && strings.Contains(binaryArtifact, "<prefix>") {
		t.Skip("a Homebrew prefix is a POSIX path")
	}
	c, commands, publish := agentCaskFixture(t, binaryArtifact)
	binary := filepath.Join(filepath.Dir(c.Driver.(*BrewDriver).Cellar), "bin", "claude")
	dispatchApproved(t, c, Request{Schema: 1, Mode: "apply", Selected: []string{"claude"}})
	publish("2")
	if result, err := c.Dispatch(context.Background(), Request{Schema: 1, Mode: "check"}); err != nil || result.Status != "ready" {
		t.Fatal("a vendor upgrade of the agent cask lost its ownership", result, err)
	}
	dispatchApproved(t, c, Request{Schema: 1, Mode: "update"})
	dispatchApproved(t, c, Request{Schema: 1, Mode: "apply", Selected: []string{}, RemoveShared: []string{"cli.claude-code"}})
	want := [][]string{{"install", "--cask", "--require-sha", "claude-code"}, {"upgrade", "--cask", "--require-sha", "claude-code"}, {"uninstall", "--cask", "claude-code"}}
	if !slices.EqualFunc(*commands, want, slices.Equal) {
		t.Fatal("the agent cask does not use the standard Homebrew commands", *commands)
	}
	if _, err := os.Lstat(binary); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("removal left the agent cask command", err)
	}
}

func agentCaskFixture(t *testing.T, binaryArtifact string) (Controller, *[][]string, func(string)) {
	installed := map[string]nativePackage{"outside": {Name: "outside", Source: "outside", Version: "1", Healthy: true}}
	d, _, _ := brewMutationInventoryFixture(t, installed, nil)
	r := Resource{ID: "cli.claude-code", Name: "Claude Code", Action: "package", Scope: "user"}
	prefix := filepath.Dir(d.Cellar)
	caskroom := filepath.Join(prefix, "Caskroom", "claude-code")
	binary := filepath.Join(prefix, "bin", "claude")
	binaryArtifact, compact := strings.CutPrefix(strings.ReplaceAll(binaryArtifact, "<prefix>", prefix), "compact:")
	metadata := claudeCaskMetadata(binaryArtifact)
	installedRecipe := metadata
	if compact {
		installedRecipe = "{}"
	}
	d.Packages = map[string]string{r.ID: "claude-code"}
	d.CommandCasks = map[string]brewCommandCask{r.ID: brewCommandCasks[r.ID]}
	publish := func(version string) {
		t.Helper()
		payload := filepath.Join(caskroom, version, "claude")
		recipe := filepath.Join(caskroom, ".metadata", version, "timestamp", "Casks", "claude-code.json")
		for _, err := range []error{
			os.RemoveAll(caskroom),
			os.MkdirAll(filepath.Dir(payload), 0755),
			os.WriteFile(payload, []byte(version), 0755),
			os.MkdirAll(filepath.Dir(binary), 0755),
			os.RemoveAll(binary),
			os.Symlink(payload, binary),
			os.MkdirAll(filepath.Dir(recipe), 0755),
			os.WriteFile(recipe, []byte(installedRecipe), 0644),
			os.WriteFile(filepath.Join(caskroom, ".metadata", "INSTALL_RECEIPT.json"), []byte(`{"uninstall_flight_blocks":false,"source":{"tap":"homebrew/cask"},"uninstall_artifacts":[`+binaryArtifact+`]}`), 0644),
		} {
			if err != nil {
				t.Fatal(err)
			}
		}
		installed["cask/claude-code"] = nativePackage{Name: "cask/claude-code", Source: "claude-code", Version: version, Healthy: true}
	}
	query := d.Query
	d.Query = func(ctx context.Context, privileged bool, program string, input []byte, args ...string) ([]byte, error) {
		if program == "brew" && slices.Equal(args, []string{"info", "--json=v2", "--cask", "claude-code"}) {
			return []byte(`{"casks":[` + metadata + `]}`), nil
		}
		return query(ctx, privileged, program, input, args...)
	}
	commands := &[][]string{}
	d.Run = func(_ context.Context, command nativeCommand) ([]byte, error) {
		*commands = append(*commands, command.Arguments)
		if !slices.Contains(command.Environment, "HOMEBREW_CASK_OPTS=") {
			t.Fatal("the agent cask runs without cask isolation", command)
		}
		var output []byte
		switch command.Arguments[0] {
		case "uninstall":
			if err := errors.Join(os.RemoveAll(caskroom), os.Remove(binary)); err != nil {
				t.Fatal(err)
			}
			delete(installed, "cask/claude-code")
		case "upgrade":
			publish("3")
			output = []byte(fmt.Sprintf("dotfiles-operation-%s  claude-code was successfully upgraded!\n", command.Operation))
		default:
			publish("1")
			output = []byte(fmt.Sprintf("dotfiles-operation-%s  claude-code was successfully installed!\n", command.Operation))
		}
		hash, err := digest(command)
		if err != nil {
			return nil, err
		}
		code := 0
		return output, saveDocument(filepath.Join(d.Directory, "worker", "commands", command.Operation+".json"), nativeCommandRecord{Schema: 1, Command: hash, Reply: &nativeReply{Output: output, ExitCode: &code}})
	}
	home := filepath.Dir(d.Directory)
	c := Controller{Catalog: &Catalog{Schema: 1, Resources: []Resource{{ID: "claude", Name: "Claude", Capability: true, Requires: []string{r.ID}}, r}}, Context: Context{OS: "darwin", Arch: "arm64"}, Source: "agent-cask", Home: home, StatePath: filepath.Join(home, "state.json"), Driver: d}
	return c, commands, publish
}

func TestAgentCaskCheckDoesNotRunAForeignCommand(t *testing.T) {
	c, _, _ := agentCaskFixture(t, `{"binary":["claude"]}`)
	d := c.Driver.(*BrewDriver)
	binary := filepath.Join(filepath.Dir(d.Cellar), "bin", "claude")
	d.Checks = map[string][]string{"cli.claude-code": {binary, "--version"}}
	var ran []string
	query := d.Query
	d.Query = func(ctx context.Context, privileged bool, program string, input []byte, args ...string) ([]byte, error) {
		if program == binary {
			ran = append(ran, program)
			return []byte("1.0.0"), nil
		}
		return query(ctx, privileged, program, input, args...)
	}
	dispatchApproved(t, c, Request{Schema: 1, Mode: "apply", Selected: []string{"claude"}})
	if err := os.Remove(binary); err != nil {
		t.Fatal(err)
	}
	writeConfigFixture(t, binary, "#!/bin/sh\n")
	ran = nil
	if result, err := c.Dispatch(context.Background(), Request{Schema: 1, Mode: "check"}); err != nil || result.Status == "ready" {
		t.Fatal("check accepted a command that does not come from the cask", result, err)
	}
	if len(ran) != 0 {
		t.Fatal("check ran a command that does not come from the cask", ran)
	}
}
