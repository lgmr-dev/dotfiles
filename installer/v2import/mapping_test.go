package v2import_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lgmr-dev/dotfiles/installer/catalog"
	"github.com/lgmr-dev/dotfiles/installer/engine"
	"github.com/lgmr-dev/dotfiles/installer/hooks"
	"github.com/lgmr-dev/dotfiles/installer/platform"
	"github.com/lgmr-dev/dotfiles/installer/state"
	"github.com/lgmr-dev/dotfiles/installer/system"
	"github.com/lgmr-dev/dotfiles/installer/targets"
	"github.com/lgmr-dev/dotfiles/installer/v2import"
)

func value(text string) string {
	return "value:" + base64.StdEncoding.EncodeToString([]byte(text))
}

func mustMap(t *testing.T, f *fx) v2import.Mapping {
	t.Helper()
	mapping, err := v2import.Map(context.Background(), f.options())
	if err != nil {
		t.Fatal(err)
	}
	return mapping
}

func rowOf(mapping v2import.Mapping, resource, target string) string {
	for _, row := range mapping.Rows {
		if row.Resource == resource && (target == "" || row.Target == target) {
			return row.Result
		}
	}
	return ""
}

func owned(t *testing.T, st state.State, key, resource, kind, before string, made ...string) {
	t.Helper()
	record, ok := st.Targets[key]
	if !ok || record.Resource != resource || record.Kind != kind || record.Applied == "" || record.Before != before || !slices.Equal(record.Made, made) || record.Next != "" || record.Release {
		t.Fatalf("%s: want an owned %s of %s with the baseline %q and created %v, got %+v (recorded: %v)", key, kind, resource, before, made, record, ok)
	}
}

func baselineOnly(t *testing.T, st state.State, key, resource, kind, before string) {
	t.Helper()
	record, ok := st.Targets[key]
	if !ok || record.Resource != resource || record.Kind != kind || record.Applied != "" || record.Before != before {
		t.Fatalf("%s: want a record of %s with only the baseline %q, got %+v (recorded: %v)", key, resource, before, record, ok)
	}
}

func TestMappingOfALinuxInstallation(t *testing.T) {
	f := linuxFixture(t)
	original := f.save()
	before := describe(t, f.root)
	mapping := mustMap(t, f)
	if after := describe(t, f.root); after != before {
		t.Fatal("the mapping wrote to the machine")
	}
	st := mapping.State
	if st.Schema != 2 || st.V2Restore != "switching" || st.Target != "linux/amd64:"+f.home || string(mapping.Original) != string(original) {
		t.Fatalf("mapped state header: %+v", st)
	}
	if !slices.Equal(st.Selected, []string{"fonts", "keyboard", "neovim", "sentinel", "shell", "tmux", "vscode"}) {
		t.Fatalf("the selection maps by identity, with the retired capability merged: %v", st.Selected)
	}
	if !slices.Equal(st.Keep, []string{"tool.lazygit"}) {
		t.Fatalf("keep must drop the retired Flatpak and gain the resource that only release v2 retained: %v", st.Keep)
	}
	if len(st.System) != 1 || !slices.Equal(st.System["apt"], []string{"code", "zsh"}) {
		t.Fatalf("only created and present system items get a record: %v", st.System)
	}

	nvim := filepath.Join(f.home, ".config", "nvim")
	owned(t, st, nvim, "config.nvim", "link", "absent", filepath.Join(f.home, ".config"))
	tmux := filepath.Join(f.home, ".tmux.conf")
	backup := filepath.Join(f.home, ".dotfiles-config-"+operation("config.tmux")+"-0", "previous")
	owned(t, st, tmux, "config.tmux", "link", "backup:"+backup)
	if read(t, backup) != "# my own tmux configuration\n" {
		t.Fatal("the baseline of release v2 must stay where it is")
	}
	shellsDir := filepath.Join(f.state, "shells")
	owned(t, st, filepath.Join(shellsDir, "env.sh"), shells, "file", "absent", shellsDir)
	owned(t, st, filepath.Join(shellsDir, "init.sh"), shells, "file", "absent")
	owned(t, st, targets.Key(filepath.Join(f.home, ".zshrc"), shells), shells, "block", "absent")
	bashrc := filepath.Join(f.home, ".bashrc")
	owned(t, st, targets.Key(bashrc, shells), shells, "block", "absent", bashrc)
	baselineOnly(t, st, targets.Key(filepath.Join(f.home, ".tmux.plugins.conf"), plugins), plugins, "block", "absent")
	settings := filepath.Join(f.home, ".config", "Code", "User", "settings.json")
	owned(t, st, targets.Key(settings, "workbench.colorTheme"), vscode, "field", value("\"Personal \\u003cDark\\u003e\""))
	owned(t, st, targets.Key(settings, "update.mode"), vscode, "field", "absent")
	owned(t, st, f.fontPath(), hooks.FontResource, "link", "absent", filepath.Dir(f.fontPath()), filepath.Dir(filepath.Dir(f.fontPath())))
	owned(t, st, targets.Key(f.fontPath(), hooks.FontSlot), hooks.FontResource, "font", "absent")
	owned(t, st, f.keyboard, "system.keyboard-access", "file", "absent")
	if st.Targets[f.keyboard].Applied != system.KeyboardRuleFingerprint([]byte(keyboardRule(operation("keyboard")))) {
		t.Fatal("the keyboard record must hold the fingerprint of the installed bytes")
	}
	owned(t, st, f.publicRuntime(), hooks.NvimResource, "link", "absent")
	checkout, err := hooks.SentinelCheckoutFingerprint(filepath.Join(f.state, "sentinel", "checkout"))
	if err != nil {
		t.Fatal(err)
	}
	baselineOnly(t, st, hooks.SentinelCheckoutKey(f.state), hooks.SentinelResource, "tree", "fp:"+checkout)
	if len(st.Targets) != 14 {
		t.Fatalf("unexpected records: %v", slices.Sorted(maps.Keys(st.Targets)))
	}
	for resource, want := range map[string]string{
		"tool.nvim":              "private payload",
		"integration.sentinel":   "retired Sentinel record: dropped",
		"skills.sentinel-claude": "retired Sentinel record: dropped",
		"tool.tmux":              "present before release v2",
		"tool.zsh":               "recorded as installed by setup",
		"tool.lazygit":           "private payload",
		"tool.flatpak":           "retired in release v2: its record is dropped and its files stay",
	} {
		if got := rowOf(mapping, resource, ""); !strings.Contains(got, want) {
			t.Fatalf("mapping row of %s: %q, want %q", resource, got, want)
		}
	}
	if len(mapping.Deferred) != 0 || len(mapping.Legacy) != 0 {
		t.Fatalf("Linux defers nothing: %v %v", mapping.Deferred, mapping.Legacy)
	}
	if err := st.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestMappingMovesAnAgentToItsChannelAndDropsItsPrivatePayload(t *testing.T) {
	for _, selected := range []bool{false, true} {
		f := linuxFixture(t)
		f.catalog.Resources = append(f.catalog.Resources,
			catalog.Resource{ID: "claude-code", Name: "Claude Code", Capability: true, Requires: []string{"cli.claude-code"}},
			catalog.Resource{ID: "cli.claude-code", Name: "Claude Code program", Action: "package", Bindings: map[string]catalog.Binding{"linux": {Provider: "npm-global", Package: "@anthropic-ai/claude-code"}}},
			catalog.Resource{ID: "tool.claude", Name: "Claude Code archive", Action: "archive", Bindings: map[string]catalog.Binding{"linux": {Provider: "archive", Package: "pinned"}}})
		f.receipt("tool.claude", "archive", "created", true)
		if selected {
			f.v1.Selected = append(f.v1.Selected, "claude-code")
		}
		f.save()
		mapping := mustMap(t, f)
		rows := slices.DeleteFunc(slices.Clone(mapping.Rows), func(row v2import.Row) bool { return row.Resource != "tool.claude" })
		if len(rows) != 1 || !strings.Contains(rows[0].Result, "no menu entry of release v3 uses") || !strings.Contains(rows[0].Result, "the folder of release v2 stays") {
			t.Fatalf("mapping rows of tool.claude: %v", rows)
		}
		st := mapping.State
		if !slices.Equal(st.Keep, []string{"tool.lazygit"}) || slices.Contains(st.Selected, "tool.claude") {
			t.Fatal("the import keeps the private payload of the agent", st.Keep, st.Selected)
		}
		for key, record := range st.Targets {
			if record.Resource == "tool.claude" {
				t.Fatal("the import recorded the private payload of the agent", key)
			}
		}
		if selected != slices.Contains(st.Selected, "claude-code") {
			t.Fatal("the capability of the agent did not keep its identity", st.Selected)
		}
	}
}

func TestMappingRecordsTheChannelPackageOfAnAgentThatAReleaseV2Installed(t *testing.T) {
	npm := linuxFixture(t)
	npm.catalog.Resources = append(npm.catalog.Resources,
		catalog.Resource{ID: "cli.claude-code", Name: "Claude Code program", Action: "package", Bindings: map[string]catalog.Binding{"linux": {Provider: "npm-global", Package: "@anthropic-ai/claude-code"}}})
	prefix := filepath.Join(npm.state, "npm-global")
	write(t, filepath.Join(prefix, "lib", "node_modules", "@anthropic-ai", "claude-code", "package.json"), `{"name":"@anthropic-ai/claude-code","version":"1.0.0","bin":{"claude":"cli.js"}}`, 0644)
	write(t, filepath.Join(prefix, "bin", "claude"), "#!/bin/sh\n", 0755)
	node := filepath.Join(npm.state, "tools", "tool.node", "current", "bin")
	npm.providers = map[string]engine.Provider{"cli.claude-code": &system.NPM{OS: "linux", Prefix: prefix, Node: filepath.Join(node, "node"), CLI: filepath.Join(node, "npm-cli.js"), Launcher: filepath.Join(node, "npm")}}
	npm.receipt("cli.claude-code", "npm-global", "created", true)
	npm.save()
	if st := mustMap(t, npm).State; !slices.Equal(st.System["npm"], []string{"@anthropic-ai/claude-code"}) {
		t.Fatal("the npm package of release v2 in the same prefix has no npm record", st.System)
	}

	cask := darwinFixture(t)
	cask.catalog.Resources = append(cask.catalog.Resources,
		catalog.Resource{ID: "cli.claude-code", Name: "Claude Code program", Action: "package", Bindings: map[string]catalog.Binding{"darwin": {Provider: "homebrew-cask", Package: "claude-code"}}})
	cask.receipt("cli.claude-code", "homebrew-cask", "created", true)
	cask.present["cli.claude-code"] = true
	cask.save()
	if st := mustMap(t, cask).State; !slices.Equal(st.System["cask"], []string{"claude-code"}) {
		t.Fatal("the cask of release v2 has no cask record", st.System)
	}
}

func TestMappingGivesNoOwnershipWithoutAMatchingFingerprint(t *testing.T) {
	f := linuxFixture(t)
	f.save()
	nvim := filepath.Join(f.home, ".config", "nvim")
	if err := os.Remove(nvim); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(nvim, "init.lua"), "-- my own configuration\n", 0644)
	zshrc := filepath.Join(f.home, ".zshrc")
	write(t, zshrc, strings.Replace(read(t, zshrc), ". v2-init", ". edited", 1), 0644)
	settings := filepath.Join(f.home, ".config", "Code", "User", "settings.json")
	write(t, settings, strings.Replace(read(t, settings), `"none"`, `"default"`, 1), 0644)
	write(t, f.keyboard, strings.Replace(read(t, f.keyboard), "uaccess", "uaccess, MODE=\"0666\"", 1), 0644)
	if err := os.Remove(f.publicRuntime()); err != nil {
		t.Fatal(err)
	}
	link(t, filepath.Join(f.home, "my-runtime"), f.publicRuntime())
	f.present["tool.vscode"] = false
	mapping := mustMap(t, f)
	st := mapping.State
	baselineOnly(t, st, nvim, "config.nvim", "tree", "absent")
	baselineOnly(t, st, targets.Key(zshrc, shells), shells, "block", "absent")
	for _, generated := range []string{"env.sh", "init.sh"} {
		if _, has := st.Targets[filepath.Join(f.state, "shells", generated)]; has {
			t.Fatal("a generated file of a changed resource must get no record")
		}
	}
	baselineOnly(t, st, targets.Key(settings, "workbench.colorTheme"), vscode, "field", value("\"Personal \\u003cDark\\u003e\""))
	if _, has := st.Targets[targets.Key(settings, "update.mode")]; has {
		t.Fatal("a field without ownership and without an earlier value must get no record")
	}
	for _, key := range []string{f.keyboard, f.publicRuntime()} {
		if _, has := st.Targets[key]; has {
			t.Fatalf("%s must get no record without proof", key)
		}
	}
	if !slices.Equal(st.System["apt"], []string{"zsh"}) || !strings.Contains(rowOf(mapping, "tool.vscode", ""), "not present now") {
		t.Fatalf("a created system item that is absent now must get no record: %v", st.System)
	}
}

func TestMappingOfAMacInstallationDefersTheThreeApplications(t *testing.T) {
	f := darwinFixture(t)
	f.save()
	mapping := mustMap(t, f)
	st := mapping.State
	if !slices.Equal(st.System["brew"], []string{"tmux"}) || len(st.System["cask"]) != 0 {
		t.Fatalf("system records: %v", st.System)
	}
	application := filepath.Join(f.home, "Applications", "Visual Studio Code.app")
	owned(t, st, application, "desktop.vscode", "link", "absent", filepath.Dir(application))
	if !slices.Equal(mapping.Deferred, []string{"desktop.vscode", "infra.homebrew", "tool.vscode"}) {
		t.Fatalf("deferred resources: %v", mapping.Deferred)
	}
	legacy := filepath.Join(f.state, "packages", "tool.vscode", "current", "Visual Studio Code.app", "Contents", "Resources", "app", "bin")
	if !slices.Equal(mapping.Legacy, []string{legacy}) || !slices.Equal(v2import.LegacyCommandDirectories(f.state, st, f.ctx), []string{legacy}) {
		t.Fatalf("legacy command folders: %v", mapping.Legacy)
	}
	settings := filepath.Join(f.home, "Library", "Application Support", "Code", "User", "settings.json")
	owned(t, st, targets.Key(settings, "update.mode"), vscode, "field", "absent")
	if !slices.Equal(st.Selected, []string{"fonts", "neovim", "sentinel", "shell", "tmux", "vscode"}) {
		t.Fatalf("the selection keeps the deferred tool: %v", st.Selected)
	}
	if err := os.Remove(application); err != nil {
		t.Fatal(err)
	}
	if got := v2import.LegacyCommandDirectories(f.state, st, f.ctx); len(got) != 0 {
		t.Fatalf("after the release of the legacy link no legacy folder stays: %v", got)
	}
}

func TestMappingOfAWindowsInstallation(t *testing.T) {
	f := windowsFixture(t)
	f.save()
	mapping := mustMap(t, f)
	st := mapping.State
	if len(st.System) != 1 || !slices.Equal(st.System["windows"], []string{"tool.vcredist"}) {
		t.Fatalf("system records: %v", st.System)
	}
	owned(t, st, filepath.Join(f.home, ".config", "nvim"), "config.nvim", "tree", "absent", filepath.Join(f.home, ".config"))
	owned(t, st, filepath.Join(f.state, "shells", "init.ps1"), shells, "file", "absent", filepath.Join(f.state, "shells"))
	owned(t, st, targets.Key(filepath.Join(f.home, "Documents", "PowerShell", "profile.ps1"), shells), shells, "block", "absent")
	legacy := filepath.Join(f.home, "Documents", "WindowsPowerShell", "profile.ps1")
	owned(t, st, targets.Key(legacy, shells), shells, "block", "absent", legacy, filepath.Dir(legacy))
	if len(mapping.Deferred) != 0 || !slices.Equal(st.Selected, []string{"neovim", "shell", "vscode"}) {
		t.Fatalf("%v %v", mapping.Deferred, st.Selected)
	}
}

func TestImportRefusesAStateItCannotUseAndWritesNothing(t *testing.T) {
	cases := map[string]func(f *fx){
		"pending transaction": func(f *fx) { f.v1.Transaction = json.RawMessage(`{"plan":{"schema":1},"next":2}`) },
		"in-progress receipt": func(f *fx) {
			receipt := f.v1.Receipts["tool.zsh"]
			receipt.Status = "in-progress"
			f.v1.Receipts["tool.zsh"] = receipt
		},
		"missing baseline": func(f *fx) {
			if err := os.Remove(filepath.Join(f.state, f.recovery("config.nvim"), "configuration.json")); err != nil {
				f.t.Fatal(err)
			}
		},
		"baseline of another receipt": func(f *fx) {
			receipt := f.v1.Receipts[shells]
			receipt.Before.Fingerprint = "0000"
			f.v1.Receipts[shells] = receipt
		},
		"unknown created resource": func(f *fx) { f.receipt("tool.unknown", "archive", "created", true) },
		"retired resource":         func(f *fx) { f.receipt("integration.vscode", "profile-block", "created", true) },
		"other home":               func(f *fx) { f.v1.Target = "/home/bob" },
		"unknown field": func(f *fx) {
			f.save()
			path := filepath.Join(f.state, "state.json")
			write(f.t, path, strings.Replace(read(f.t, path), "\"schema\": 1,", "\"schema\": 1,\n  \"future\": true,", 1), 0600)
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			f := linuxFixture(t)
			if name != "unknown field" {
				change(f)
				f.save()
			} else {
				change(f)
			}
			before := describe(t, f.root)
			_, err := f.preview()
			if !errors.Is(err, v2import.ErrRefused) || !strings.Contains(err.Error(), "check out v2.3.0, run its setup and finish or abandon the interrupted operation") {
				t.Fatalf("want a refusal with the remedy, got %v", err)
			}
			if after := describe(t, f.root); after != before {
				t.Fatal("a refused import wrote to the machine")
			}
		})
	}
}

func TestMappingOwnsOnlyTheFontRegistrationsThatReleaseV2Made(t *testing.T) {
	type face struct{ file, postScript string }
	faces := []face{}
	for _, family := range [][2]string{{"HackNerdFont", "HackNF"}, {"HackNerdFontMono", "HackNFM"}, {"HackNerdFontPropo", "HackNFP"}} {
		for _, style := range []string{"Regular", "Bold", "Italic", "BoldItalic"} {
			faces = append(faces, face{family[0] + "-" + style + ".ttf", family[1] + "-" + style})
		}
	}
	for _, test := range []struct {
		name       string
		redirected int
		inventory  bool
	}{
		{"one registration points elsewhere", 5, true},
		{"no registration inventory", -1, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := windowsFixture(t)
			local := filepath.Join(f.home, "AppData", "Local")
			paths := []string{}
			for _, face := range faces {
				paths = append(paths, filepath.Join(local, "Microsoft", "Windows", "Fonts", "Dotfiles-"+face.file))
			}
			f.configurationOf(hooks.FontResource, "native-font", paths, func(path string) { write(t, path, "v2 font "+filepath.Base(path)+"\n", 0644) })
			receipt := f.v1.Receipts[hooks.FontResource]
			if test.inventory {
				receipt.Before.Inventory, receipt.After.Inventory = digest(t, make([]string, len(paths))), digest(t, paths)
			}
			f.v1.Receipts[hooks.FontResource] = receipt
			f.v1.Selected = append(f.v1.Selected, "fonts")
			registrations := slices.Clone(paths)
			if test.redirected >= 0 {
				registrations[test.redirected] = filepath.Join(f.home, "Fonts", "Mine.ttf")
			}
			query := func(context.Context, platform.Command) ([]byte, error) {
				result := []map[string]any{}
				for i, face := range faces {
					sum := sha256.Sum256([]byte(read(t, paths[i])))
					result = append(result, map[string]any{"name": face.postScript, "path": "", "hash": hex.EncodeToString(sum[:]), "glyph": true, "registration": registrations[i]})
				}
				return json.Marshal(result)
			}
			fonts := &hooks.Fonts{Context: f.ctx, Folders: platform.Folders{Home: f.home, LocalAppData: local}, StateDir: f.state, Query: query}
			f.extraKinds = fonts.Kinds()
			f.save()
			mapping := mustMap(t, f)
			notes := strings.Join(mapping.Notes, "\n")
			for i, path := range paths {
				key := targets.Key(path, hooks.FontSlot)
				if test.inventory && i != test.redirected {
					owned(t, mapping.State, key, hooks.FontResource, "font", "absent")
					continue
				}
				record := mapping.State.Targets[key]
				if record.Resource != hooks.FontResource || record.Kind != "font" || record.Applied != "" || !strings.HasPrefix(record.Before, "fp:font:") {
					t.Fatalf("%s: a registration that release v2 did not provably make must be baseline-only: %+v", key, record)
				}
				if !strings.Contains(notes, key) {
					t.Fatalf("the notes must name %s: %v", key, mapping.Notes)
				}
			}
		})
	}
}
