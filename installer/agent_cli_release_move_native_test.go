package installer

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

const lastAgentArchiveRelease = "v2.3.0"

func TestNativeAgentCLIMovesFromTheArchiveOfAnEarlierRelease(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") != "true" || os.Getenv("DOTFILES_TEST_AGENT_CLIS") != "1" {
		t.Skip("the move from an earlier release requires an explicitly opted-in disposable native runner")
	}
	repository, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	home, err := resolveConfigPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git := func(directory string, arguments ...string) {
		t.Helper()
		cmd := exec.Command("git", arguments...)
		cmd.Dir = directory
		cmd.Env = slices.DeleteFunc(os.Environ(), func(variable string) bool { return strings.HasPrefix(variable, "GIT_") })
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", arguments, err, output)
		}
	}
	checkout := filepath.Join(home, "checkout")
	git(home, "clone", "--quiet", "--no-local", "--no-checkout", repository, checkout)
	git(checkout, "checkout", "--quiet", lastAgentArchiveRelease)
	earlier := filepath.Join(home, "dotfiles-"+lastAgentArchiveRelease)
	if runtime.GOOS == "windows" {
		earlier += ".exe"
	}
	build := exec.Command("go", "build", "-trimpath", "-tags", "sentinelfixedrelease", "-o", earlier, "./cmd/dotfiles")
	build.Dir = filepath.Join(checkout, "installer")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", lastAgentArchiveRelease, err, output)
	}
	approve := func(invoke func(Request) Result, request Request) Result {
		t.Helper()
		preview := invoke(request)
		if preview.Status != "preview" {
			t.Fatal("preview", request.Mode, preview)
		}
		request.ExpectedPlan = preview.Plan.ID
		result := invoke(request)
		if result.Status != "ready" {
			t.Fatal("mutation", request.Mode, result)
		}
		return result
	}
	approve(func(request Request) Result {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		result, err := installedMachineRequest(ctx, earlier, checkout, home, request)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}, Request{Schema: 1, Mode: "apply", Selected: []string{"claude-code"}})

	git(checkout, "fetch", "--quiet", repository, "HEAD")
	git(checkout, "checkout", "--quiet", "FETCH_HEAD")
	current := installedMachineFixture(t, checkout, home, 15*time.Minute)
	c, platform, folders, stateDirectory := nativeAgentInspection(t, checkout, home)
	d := c.Driver.(*NativeDriver)
	statePath := filepath.Join(stateDirectory, "state.json")
	state, err := LoadState(statePath, folders.Home)
	if err != nil {
		t.Fatal(err)
	}
	if receipt, recorded := state.Receipts["tool.claude"]; !recorded || receipt.Ownership != "created" {
		t.Fatal(lastAgentArchiveRelease, "did not install the Claude Code archive", receipt)
	}
	archive := d.Archives.currentLink("tool.claude")
	if _, err := os.Lstat(archive); err != nil {
		t.Fatal("the archive of the earlier release is missing", err)
	}

	update := approve(current, Request{Schema: 1, Mode: "update"})
	if action := operation(t, update.Plan, "cli.claude-code").Action; action != "install" {
		t.Fatal("Update did not install the channel of Claude Code", action)
	}
	if action := operation(t, update.Plan, "tool.claude").Action; action != "retain" {
		t.Fatal("Update changed the archive of the earlier release", action)
	}
	command := agentCommandPath(t, d, "cli.claude-code", "claude")
	exerciseAgentCLI(t, command, "Claude Code", home)

	apply := approve(current, Request{Schema: 1, Mode: "apply", Selected: []string{"claude-code"}})
	if action := operation(t, apply.Plan, "tool.claude").Action; action != "remove" {
		t.Fatal("apply did not remove the archive of the earlier release", action)
	}
	if _, err := os.Lstat(archive); !os.IsNotExist(err) {
		t.Fatal("the archive of the earlier release remains", err)
	}
	exerciseAgentCLI(t, command, "Claude Code", home)
	if result := current(Request{Schema: 1, Mode: "check"}); result.Status != "ready" {
		t.Fatal("Check after the move", result)
	}

	state, err = LoadState(statePath, folders.Home)
	if err != nil {
		t.Fatal(err)
	}
	removeShared := []string{"tool.git", "tool.node"}
	switch platform.OS {
	case "darwin":
		removeShared = append(removeShared, "cli.claude-code")
	case "windows":
		removeShared = append(removeShared, "tool.powershell")
	}
	removeShared = slices.DeleteFunc(removeShared, func(id string) bool {
		_, recorded := state.Receipts[id]
		return !recorded
	})
	approve(current, Request{Schema: 1, Mode: "apply", Selected: []string{}, RemoveShared: removeShared})
	if _, err := os.Lstat(command); !os.IsNotExist(err) {
		t.Fatal("the removed Claude Code command remains", err)
	}
}
