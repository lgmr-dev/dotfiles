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

func requirePOSIXNpmPrefix(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("a Linux npm prefix needs POSIX execute bits")
	}
}

func TestNpmAgentLifecycleAcceptsVendorUpdates(t *testing.T) {
	for _, system := range []struct{ os, node, cli, pkg, bin, shim, separator string }{
		{"linux", "node/bin/node", "node/lib/node_modules/npm/bin/npm-cli.js", "state/npm-global/lib/node_modules/@anthropic-ai/claude-code", "state/npm-global/bin", "claude", ":"},
		{"windows", "node/node.exe", "node/node_modules/npm/bin/npm-cli.js", "state/npm-global/node_modules/@anthropic-ai/claude-code", "state/npm-global", "claude.cmd", ";"},
	} {
		t.Run(system.os, func(t *testing.T) {
			if system.os == "linux" {
				requirePOSIXNpmPrefix(t)
			}
			root, err := resolveConfigPath(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			node := filepath.Join(root, system.node)
			pkg := filepath.Join(root, system.pkg)
			bin := filepath.Join(root, system.bin)
			shim := filepath.Join(bin, system.shim)
			catalog := &Catalog{Schema: 1, Resources: []Resource{
				{ID: "claude", Name: "Claude", Capability: true, Requires: []string{"cli.claude-code"}},
				{ID: "tool.node", Name: "Node.js"},
				{ID: "cli.claude-code", Name: "Claude Code", Action: "package", Scope: "user", Requires: []string{"tool.node"}, Bindings: map[string]Binding{system.os: {Provider: npmProvider, Package: "@anthropic-ai/claude-code"}}},
			}}
			target := Context{OS: system.os, Arch: "amd64"}
			var commands []nativeCommand
			latest, broken, offline := "1.0.0", true, false
			manifest := func(version string) {
				writeConfigFixture(t, filepath.Join(pkg, "package.json"), `{"name":"@anthropic-ai/claude-code","version":"`+version+`","bin":{"claude":"cli.js"}}`)
			}
			installed := func() string {
				data, err := os.ReadFile(filepath.Join(pkg, "package.json"))
				if err != nil {
					t.Fatal(err)
				}
				return string(data)
			}
			d := configureNpm(catalog, target, filepath.Join(root, "state"), node, []string{"/usr/bin", "/bin"}, func(_ context.Context, command nativeCommand) ([]byte, error) {
				commands = append(commands, command)
				switch command.Arguments[1] {
				case "uninstall":
					return nil, errors.Join(os.RemoveAll(pkg), os.Remove(shim))
				case "view":
					if offline {
						return []byte("npm error code ENOTFOUND"), errors.New("exit status 1")
					}
					return []byte("Warning: Ignoring extra certs from `missing.pem`, load failed\n\"" + latest + "\"\n"), nil
				}
				manifest(latest)
				if !broken {
					if err := os.RemoveAll(shim); err != nil {
						t.Fatal(err)
					}
					writeConfigFixture(t, shim, "shim")
					if err := os.Chmod(shim, 0755); err != nil {
						t.Fatal(err)
					}
				}
				return nil, nil
			})
			if got := npmCommandDirectories(catalog, target, d, []string{"cli.claude-code"}); !slices.Equal(got, []string{bin}) {
				t.Fatal("the shell profile does not find the npm channel", got)
			}
			c := Controller{Catalog: catalog, Context: target, Source: "npm-fixture", Home: root, StatePath: filepath.Join(root, "state.json"), Driver: d}

			request := Request{Schema: 1, Mode: "apply", Selected: []string{"claude"}}
			preview, err := c.Dispatch(context.Background(), request)
			if err != nil {
				t.Fatal(err)
			}
			request.ExpectedPlan = preview.Plan.ID
			if _, err := c.Dispatch(context.Background(), request); err == nil {
				t.Fatal("an npm install without its command passed")
			}
			broken = false
			retry := Request{Schema: 1, Mode: "apply", Retry: true}
			preview, err = c.Dispatch(context.Background(), retry)
			if err != nil {
				t.Fatal(err)
			}
			retry.ExpectedPlan = preview.Plan.ID
			if result, err := c.Dispatch(context.Background(), retry); err != nil || result.Status == "needs-action" && dispatchApproved(t, c, Request{Schema: 1, Mode: "apply", Retry: true}).Status != "ready" {
				t.Fatal("the retry did not finish the npm install", result, err)
			}
			manifest("2.0.0-next.1")
			if result, err := c.Dispatch(context.Background(), Request{Schema: 1, Mode: "check"}); err != nil || result.Status != "ready" {
				t.Fatal("a vendor update of the npm agent lost its ownership", result, err)
			}
			dispatchApproved(t, c, Request{Schema: 1, Mode: "update"})
			if !strings.Contains(installed(), "2.0.0-next.1") {
				t.Fatal("Update replaced a later vendor version with the latest tag", installed())
			}
			offline = true
			dispatchApproved(t, c, Request{Schema: 1, Mode: "update"})
			if !strings.Contains(installed(), "2.0.0-next.1") {
				t.Fatal("an offline Update changed the CLI", installed())
			}
			latest, offline = "2.0.0", false
			dispatchApproved(t, c, Request{Schema: 1, Mode: "update"})
			if !strings.Contains(installed(), `"2.0.0"`) {
				t.Fatal("Update did not install the later latest tag", installed())
			}
			damages := map[string]func() error{
				"removed":   func() error { return os.Remove(shim) },
				"directory": func() error { return errors.Join(os.Remove(shim), os.Mkdir(shim, 0755)) },
			}
			if system.os != "windows" {
				damages["not executable"] = func() error { return os.Chmod(shim, 0644) }
			}
			for name, damage := range damages {
				if err := damage(); err != nil {
					t.Fatal(err)
				}
				if result, err := c.Dispatch(context.Background(), Request{Schema: 1, Mode: "check"}); err != nil || result.Status == "ready" {
					t.Fatal("check did not report the damaged npm command", name, result, err)
				}
				dispatchApproved(t, c, Request{Schema: 1, Mode: "update"})
			}
			dispatchApproved(t, c, Request{Schema: 1, Mode: "apply", Selected: []string{}})

			cli := filepath.Join(root, system.cli)
			prefix := filepath.Join(root, "state", "npm-global")
			install := []string{cli, "install", "--global", "--prefix", prefix, "--no-fund", "--no-audit", "--no-update-notifier", "--ignore-scripts=false", "--allow-scripts=@anthropic-ai/claude-code", "@anthropic-ai/claude-code@latest"}
			view := []string{cli, "view", "--json", "--no-update-notifier", "--loglevel=error", "--fetch-retries=0", "--fetch-timeout=30000", "@anthropic-ai/claude-code@latest", "version"}
			want := [][]string{install, install, view, view, view, install}
			for range damages {
				want = append(want, install)
			}
			want = append(want, []string{cli, "uninstall", "--global", "--prefix", prefix, "--no-fund", "--no-audit", "--no-update-notifier", "@anthropic-ai/claude-code"})
			path := "PATH=" + filepath.Dir(node) + system.separator + "/usr/bin" + system.separator + "/bin"
			for i, command := range commands {
				if i >= len(want) || command.Program != node || !slices.Equal(command.Arguments, want[i]) || !slices.Equal(command.Environment, []string{path}) {
					t.Fatal("npm does not run the standard global commands with the managed Node.js", commands)
				}
			}
			if len(commands) != len(want) {
				t.Fatal("npm ran an unexpected number of commands", commands)
			}
			if _, err := os.Lstat(shim); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("removal left the npm agent command", err)
			}
		})
	}
}

func TestInterruptedNpmInstallFinishes(t *testing.T) {
	requirePOSIXNpmPrefix(t)
	for _, damage := range []string{"none", "no command", "cut manifest", "nothing written"} {
		for _, recovery := range []string{"retry", "abandon"} {
			t.Run(damage+"/"+recovery, func(t *testing.T) {
				root, err := resolveConfigPath(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				pkg := filepath.Join(root, "state", "npm-global", "lib", "node_modules", "@anthropic-ai", "claude-code")
				shim := filepath.Join(root, "state", "npm-global", "bin", "claude")
				catalog := &Catalog{Schema: 1, Resources: []Resource{
					{ID: "claude", Name: "Claude", Capability: true, Requires: []string{"cli.claude-code"}},
					{ID: "tool.node", Name: "Node.js"},
					{ID: "cli.claude-code", Name: "Claude Code", Action: "package", Scope: "user", Requires: []string{"tool.node"}, Bindings: map[string]Binding{"linux": {Provider: npmProvider, Package: "@anthropic-ai/claude-code"}}},
				}}
				target := Context{OS: "linux", Arch: "amd64"}
				interrupted := true
				d := configureNpm(catalog, target, filepath.Join(root, "state"), filepath.Join(root, "node", "bin", "node"), []string{"/usr/bin"}, func(_ context.Context, command nativeCommand) ([]byte, error) {
					manifest := `{"name":"@anthropic-ai/claude-code","version":"1.0.0","bin":{"claude":"cli.js"}}`
					if interrupted && damage == "cut manifest" {
						manifest = manifest[:20]
					}
					if interrupted && damage == "nothing written" {
						return nil, errors.New("npm is offline")
					}
					writeConfigFixture(t, filepath.Join(pkg, "package.json"), manifest)
					if !interrupted || damage == "none" {
						writeConfigFixture(t, shim, "shim")
						if err := os.Chmod(shim, 0755); err != nil {
							t.Fatal(err)
						}
					}
					if interrupted {
						return nil, errors.New("interrupted")
					}
					return nil, nil
				})
				c := Controller{Catalog: catalog, Context: target, Source: "npm-fixture", Home: root, StatePath: filepath.Join(root, "state.json"), Driver: d}
				request := Request{Schema: 1, Mode: "apply", Selected: []string{"claude"}}
				preview, err := c.Dispatch(context.Background(), request)
				if err != nil {
					t.Fatal(err)
				}
				request.ExpectedPlan = preview.Plan.ID
				if _, err := c.Dispatch(context.Background(), request); err == nil {
					t.Fatal("the fixture did not interrupt npm")
				}
				interrupted = false
				if recovery == "retry" {
					retry := Request{Schema: 1, Mode: "apply", Retry: true}
					if result := dispatchApprovedOrAction(t, c, retry); result.Status == "needs-action" {
						dispatchApproved(t, c, retry)
					}
				} else {
					dispatchApproved(t, c, Request{Schema: 1, Mode: "abandon"})
					dispatchApproved(t, c, Request{Schema: 1, Mode: "apply", Selected: []string{"claude"}})
				}
				if result, err := c.Dispatch(context.Background(), Request{Schema: 1, Mode: "check"}); err != nil || result.Status != "ready" {
					t.Fatal("the interrupted npm install did not finish", result, err)
				}
			})
		}
	}
}

func TestOwnedNpmPackageThatBreaksIsRepairedOrRemoved(t *testing.T) {
	requirePOSIXNpmPrefix(t)
	for _, flow := range []string{"cut manifest/repair", "cut manifest/remove", "no manifest/remove", "interrupted update/abandon/remove"} {
		t.Run(flow, func(t *testing.T) {
			root, err := resolveConfigPath(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			pkg := filepath.Join(root, "state", "npm-global", "lib", "node_modules", "@anthropic-ai", "claude-code")
			shim := filepath.Join(root, "state", "npm-global", "bin", "claude")
			manifest := func(version string) string {
				return `{"name":"@anthropic-ai/claude-code","version":"` + version + `","bin":{"claude":"cli.js"}}`
			}
			catalog := &Catalog{Schema: 1, Resources: []Resource{
				{ID: "claude", Name: "Claude", Capability: true, Requires: []string{"cli.claude-code"}},
				{ID: "tool.node", Name: "Node.js"},
				{ID: "cli.claude-code", Name: "Claude Code", Action: "package", Scope: "user", Requires: []string{"tool.node"}, Bindings: map[string]Binding{"linux": {Provider: npmProvider, Package: "@anthropic-ai/claude-code"}}},
			}}
			target := Context{OS: "linux", Arch: "amd64"}
			interrupted := false
			var commands []string
			d := configureNpm(catalog, target, filepath.Join(root, "state"), filepath.Join(root, "node", "bin", "node"), []string{"/usr/bin"}, func(_ context.Context, command nativeCommand) ([]byte, error) {
				commands = append(commands, command.Arguments[1])
				switch command.Arguments[1] {
				case "view":
					return []byte(`"2.0.0"`), nil
				case "uninstall":
					return nil, errors.Join(os.RemoveAll(pkg), os.RemoveAll(shim))
				}
				writeConfigFixture(t, filepath.Join(pkg, "package.json"), manifest("1.0.0"))
				if interrupted {
					writeConfigFixture(t, filepath.Join(pkg, "package.json"), manifest("2.0.0"))
					return nil, errors.Join(os.Remove(shim), errors.New("interrupted"))
				}
				writeConfigFixture(t, shim, "shim")
				return nil, os.Chmod(shim, 0755)
			})
			c := Controller{Catalog: catalog, Context: target, Source: "npm-fixture", Home: root, StatePath: filepath.Join(root, "state.json"), Driver: d}
			dispatchApproved(t, c, Request{Schema: 1, Mode: "apply", Selected: []string{"claude"}})
			switch {
			case strings.HasPrefix(flow, "cut manifest"):
				writeConfigFixture(t, filepath.Join(pkg, "package.json"), manifest("1.0.0")[:20])
			case strings.HasPrefix(flow, "no manifest"):
				if err := os.Remove(filepath.Join(pkg, "package.json")); err != nil {
					t.Fatal(err)
				}
			default:
				interrupted = true
				request := Request{Schema: 1, Mode: "update"}
				preview, err := c.Dispatch(context.Background(), request)
				if err != nil {
					t.Fatal(err)
				}
				request.ExpectedPlan = preview.Plan.ID
				if _, err := c.Dispatch(context.Background(), request); err == nil {
					t.Fatal("the fixture did not interrupt the npm update")
				}
				interrupted = false
				dispatchApproved(t, c, Request{Schema: 1, Mode: "abandon"})
			}
			if result, err := c.Dispatch(context.Background(), Request{Schema: 1, Mode: "check"}); err != nil || result.Status == "ready" {
				t.Fatal("check did not report the broken npm package", result, err)
			}
			if strings.HasSuffix(flow, "repair") {
				dispatchApproved(t, c, Request{Schema: 1, Mode: "repair"})
				if result, err := c.Dispatch(context.Background(), Request{Schema: 1, Mode: "check"}); err != nil || result.Status != "ready" {
					t.Fatal("repair did not fix the owned npm package", result, err)
				}
				return
			}
			dispatchApproved(t, c, Request{Schema: 1, Mode: "apply", Selected: []string{}})
			if _, err := os.Lstat(pkg); !errors.Is(err, os.ErrNotExist) || !slices.Contains(commands, "uninstall") {
				t.Fatal("removal left the broken owned npm package", commands, err)
			}
		})
	}
}

func TestBrokenNpmPackageThatSetupDidNotInstallNamesItsRemoval(t *testing.T) {
	for _, damage := range []string{"no command", "no manifest", "no command after a failed install"} {
		t.Run(damage, func(t *testing.T) {
			root, err := resolveConfigPath(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			prefix := filepath.Join(root, "state", "npm-global")
			pkg := filepath.Join(prefix, "lib", "node_modules", "@anthropic-ai", "claude-code")
			personalInstall := func() {
				if damage == "no manifest" {
					writeConfigFixture(t, filepath.Join(pkg, "cli.js"), "cli")
				} else {
					writeConfigFixture(t, filepath.Join(pkg, "package.json"), `{"name":"@anthropic-ai/claude-code","version":"1.0.0","bin":{"claude":"cli.js"}}`)
				}
			}
			failedInstall := damage == "no command after a failed install"
			if !failedInstall {
				personalInstall()
			}
			catalog := &Catalog{Schema: 1, Resources: []Resource{
				{ID: "claude", Name: "Claude", Capability: true, Requires: []string{"cli.claude-code"}},
				{ID: "tool.node", Name: "Node.js"},
				{ID: "cli.claude-code", Name: "Claude Code", Action: "package", Scope: "user", Requires: []string{"tool.node"}, Bindings: map[string]Binding{"linux": {Provider: npmProvider, Package: "@anthropic-ai/claude-code"}}},
			}}
			target := Context{OS: "linux", Arch: "amd64"}
			d := configureNpm(catalog, target, filepath.Join(root, "state"), filepath.Join(root, "node", "bin", "node"), []string{"/usr/bin"}, func(context.Context, nativeCommand) ([]byte, error) {
				if !failedInstall {
					t.Fatal("setup ran npm for a package that it did not install")
				}
				return nil, errors.New("npm is offline")
			})
			c := Controller{Catalog: catalog, Context: target, Source: "npm-fixture", Home: root, StatePath: filepath.Join(root, "state.json"), Driver: d}
			if failedInstall {
				request := Request{Schema: 1, Mode: "apply", Selected: []string{"claude"}}
				preview, err := c.Dispatch(context.Background(), request)
				if err != nil {
					t.Fatal(err)
				}
				request.ExpectedPlan = preview.Plan.ID
				if _, err := c.Dispatch(context.Background(), request); err == nil {
					t.Fatal("the fixture did not fail npm")
				}
				dispatchApproved(t, c, Request{Schema: 1, Mode: "abandon"})
				failedInstall = false
				personalInstall()
			}
			plan, err := c.Preview(context.Background(), Request{Schema: 1, Mode: "apply", Selected: []string{"claude"}})
			if err != nil {
				t.Fatal(err)
			}
			want := "npm uninstall --global --prefix " + prefix + " @anthropic-ai/claude-code"
			if op := operation(t, plan, "cli.claude-code"); op.Action != "pending" || !strings.Contains(op.Reason, want) {
				t.Fatal("a broken npm package that setup did not install does not name its removal", op)
			}
		})
	}
}

func dispatchApprovedOrAction(t *testing.T, c Controller, request Request) Result {
	t.Helper()
	preview, err := c.Dispatch(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	request.ExpectedPlan = preview.Plan.ID
	result, err := c.Dispatch(context.Background(), request)
	if err != nil || result.Status != "ready" && result.Status != "needs-action" {
		t.Fatal(result, err)
	}
	return result
}

func TestNpmRemovalKeepsAPersonalPrefixBehindALink(t *testing.T) {
	requirePOSIXNpmPrefix(t)
	for _, link := range []string{".", "lib/node_modules", "lib/node_modules/@anthropic-ai", "bin"} {
		for _, afterPreview := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/afterPreview=%v", link, afterPreview), func(t *testing.T) {
				root, err := resolveConfigPath(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				layout := func(prefix string) {
					writeConfigFixture(t, filepath.Join(prefix, "lib", "node_modules", "@anthropic-ai", "claude-code", "package.json"), `{"name":"@anthropic-ai/claude-code","version":"1.0.0","bin":{"claude":"cli.js"}}`)
					writeConfigFixture(t, filepath.Join(prefix, "bin", "claude"), "shim")
					if err := os.Chmod(filepath.Join(prefix, "bin", "claude"), 0755); err != nil {
						t.Fatal(err)
					}
				}
				private := filepath.Join(root, "state", "npm-global")
				personal := filepath.Join(root, "personal")
				catalog := &Catalog{Schema: 1, Resources: []Resource{
					{ID: "claude", Name: "Claude", Capability: true, Requires: []string{"cli.claude-code"}},
					{ID: "tool.node", Name: "Node.js"},
					{ID: "cli.claude-code", Name: "Claude Code", Action: "package", Scope: "user", Requires: []string{"tool.node"}, Bindings: map[string]Binding{"linux": {Provider: npmProvider, Package: "@anthropic-ai/claude-code"}}},
				}}
				target := Context{OS: "linux", Arch: "amd64"}
				var commands []string
				d := configureNpm(catalog, target, filepath.Join(root, "state"), filepath.Join(root, "node", "bin", "node"), []string{"/usr/bin"}, func(_ context.Context, command nativeCommand) ([]byte, error) {
					commands = append(commands, command.Arguments[1])
					if command.Arguments[1] == "uninstall" {
						return nil, errors.Join(os.RemoveAll(filepath.Join(private, "lib", "node_modules", "@anthropic-ai", "claude-code")), os.Remove(filepath.Join(private, "bin", "claude")))
					}
					layout(private)
					return nil, nil
				})
				c := Controller{Catalog: catalog, Context: target, Source: "npm-fixture", Home: root, StatePath: filepath.Join(root, "state.json"), Driver: d}
				dispatchApproved(t, c, Request{Schema: 1, Mode: "apply", Selected: []string{"claude"}})
				redirect := func() {
					layout(personal)
					from, to := filepath.Join(private, link), filepath.Join(personal, link)
					if err := errors.Join(os.RemoveAll(from), os.Symlink(to, from)); err != nil {
						t.Fatal(err)
					}
				}
				request := Request{Schema: 1, Mode: "apply", Selected: []string{}}
				if !afterPreview {
					redirect()
				}
				if preview, err := c.Dispatch(context.Background(), request); err == nil {
					request.ExpectedPlan = preview.Plan.ID
					if afterPreview {
						redirect()
					}
					_, _ = c.Dispatch(context.Background(), request)
				}
				if slices.Contains(commands, "uninstall") {
					t.Fatal("removal ran npm through a link to a personal prefix", commands)
				}
				for _, file := range []string{"lib/node_modules/@anthropic-ai/claude-code/package.json", "bin/claude"} {
					if _, err := os.Stat(filepath.Join(personal, file)); err != nil {
						t.Fatal("removal changed the personal prefix", file, err)
					}
				}
			})
		}
	}
}
