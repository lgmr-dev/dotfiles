package system

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/lgmr-dev/dotfiles/installer/catalog"
	"github.com/lgmr-dev/dotfiles/installer/engine"
	"github.com/lgmr-dev/dotfiles/installer/state"
)

type commandCaskFixture struct {
	*brewFixture
	r    catalog.Resource
	cask CommandCask
}

func newCommandCaskFixture(t *testing.T, id string) *commandCaskFixture {
	t.Helper()
	cask := commandCasks[id]
	if catalog.ReviewedCasks[id] != cask.Token {
		t.Fatal("the command cask differs from the reviewed cask of the catalog", id, cask.Token)
	}
	f := &commandCaskFixture{brewFixture: newBrewFixture(t), cask: cask,
		r: catalog.Resource{ID: id, Action: "package", PlatformRequires: map[string][]string{"darwin": {"infra.homebrew"}},
			Bindings: map[string]catalog.Binding{"darwin": {Provider: "homebrew-cask", Package: cask.Token}}}}
	f.metadata[cask.Token] = caskTestMetadata(t, cask.Token)
	return f
}

func (f *commandCaskFixture) command() string {
	return filepath.Join(f.location.Prefix, "bin", f.cask.Commands[0])
}

func (f *commandCaskFixture) link(upgrade bool) {
	f.t.Helper()
	version := "1"
	if upgrade {
		version = "2"
	}
	target := filepath.Join(f.location.Prefix, "Caskroom", f.cask.Token, version, f.cask.Commands[0])
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("#!/bin/sh\n"), 0755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.Remove(f.command()); err != nil && !os.IsNotExist(err) {
		f.t.Fatal(err)
	}
	if err := os.Symlink(target, f.command()); err != nil {
		f.t.Fatal(err)
	}
	metadata := filepath.Join(f.location.Prefix, "Caskroom", f.cask.Token, ".metadata")
	if err := os.RemoveAll(metadata); err != nil {
		f.t.Fatal(err)
	}
	macTestWrite(f.t, filepath.Join(metadata, version, "20260101000000.000", "Casks", f.cask.Token+".json"), string(caskTestJSON(f.t, f.metadata[f.cask.Token])), 0644)
	f.installed["cask/"+f.cask.Token] = brewPackage{Name: "cask/" + f.cask.Token, Source: f.cask.Token, Version: version, Healthy: true}
	delete(f.outdated, f.cask.Token)
}

func (f *commandCaskFixture) recordCask(token string) {
	f.t.Helper()
	if err := f.rec.Update(func(s *state.State) error { s.AddSystem("cask", token); return nil }); err != nil {
		f.t.Fatal(err)
	}
}

func TestCommandCaskInstallsAndUpdatesThroughHomebrewAndNeverRemoves(t *testing.T) {
	for id := range commandCasks {
		t.Run(id, func(t *testing.T) {
			f := newCommandCaskFixture(t, id)
			token := f.cask.Token
			missing := f.inspect(f.r, engine.Want{Present: true, Update: true})
			if missing.Status != engine.Missing || !missing.Pending || !slices.Equal(brewTestBlocks(missing, "setup"), []string{f.line(true, "install", "--cask", "--require-sha", token)}) {
				t.Fatal(missing)
			}
			f.onRun = func([]string) error { f.link(false); return nil }
			if err := f.d.Apply(context.Background(), f.r, missing, f.rec); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(f.states[0].Pending, []string{id + ":brew-install"}) || len(f.rec.State().Pending) != 0 || !f.rec.State().HasSystem("cask", token) {
				t.Fatal("the installation has no mark or no record", f.states[0].Pending, f.rec.State())
			}
			if found := f.inspect(f.r, engine.Want{Present: true, Update: true}); found.Status != engine.Satisfied || found.Version != "1" {
				t.Fatal(found)
			}

			f.outdated[token] = "2"
			if found := f.inspect(f.r, engine.Want{Present: true}); found.Status != engine.Satisfied {
				t.Fatal("an Apply request must not ask Homebrew for updates", found)
			}
			outdated := f.inspect(f.r, engine.Want{Present: true, Update: true})
			if outdated.Status != engine.Outdated || !slices.Equal(brewTestBlocks(outdated, "setup"), []string{f.line(true, "upgrade", "--cask", "--require-sha", token)}) {
				t.Fatal(outdated)
			}
			f.onRun = func([]string) error { f.link(true); return nil }
			if err := f.d.Apply(context.Background(), f.r, outdated, f.rec); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(f.mutations(), [][]string{{"install", "--cask", "--require-sha", token}, {"upgrade", "--cask", "--require-sha", token}}) {
				t.Fatal(f.mutations())
			}
			if found := f.inspect(f.r, engine.Want{Present: true, Update: true}); found.Status != engine.Satisfied || found.Version != "2" {
				t.Fatal(found)
			}

			released := f.inspect(f.r, engine.Want{})
			if !slices.Equal(brewTestBlocks(released, "you"), []string{f.line(true, "uninstall", "--cask", token)}) || len(brewTestBlocks(released, "setup")) != 0 {
				t.Fatal(released)
			}
			if err := f.d.Remove(context.Background(), f.r, released, f.rec); err == nil || !strings.Contains(err.Error(), "setup never removes a system package") || len(f.runner.commands) != 2 {
				t.Fatal("setup removed a command cask", err)
			}
		})
	}
}

func TestCommandCaskUsesAPersonalCaskAndKeepsAForeignCommand(t *testing.T) {
	for id := range commandCasks {
		t.Run(id, func(t *testing.T) {
			f := newCommandCaskFixture(t, id)
			if err := os.WriteFile(f.command(), []byte("personal"), 0755); err != nil {
				t.Fatal(err)
			}
			if found := f.inspect(f.r, engine.Want{Present: true}); found.Status != engine.Blocked || !strings.Contains(found.Reason, f.command()) {
				t.Fatal("setup did not keep a foreign command", found)
			}
			if err := f.d.Apply(context.Background(), f.r, engine.Finding{Status: engine.Missing}, f.rec); err == nil || len(f.runner.commands) != 0 {
				t.Fatal("setup installed over a foreign command", err)
			}

			f = newCommandCaskFixture(t, id)
			f.link(false)
			f.outdated[f.cask.Token] = "2"
			personal := f.inspect(f.r, engine.Want{Present: true, Update: true})
			if personal.Status != engine.Satisfied || len(personal.Commands) != 0 || len(personal.Notes) != 1 {
				t.Fatal("setup took over a cask that it did not install", personal)
			}
			if err := f.d.Apply(context.Background(), f.r, engine.Finding{Status: engine.Outdated}, f.rec); err == nil || len(f.runner.commands) != 0 {
				t.Fatal("setup updated a cask that it did not install", err)
			}
		})
	}
}

func TestCommandCaskRefusesARecipeOutsideTheCommandContract(t *testing.T) {
	for name, change := range map[string]func(map[string]any){
		"preflight": func(d map[string]any) {
			d["artifacts"] = append(d["artifacts"].([]any), map[string]any{"preflight": nil})
		},
		"installer": func(d map[string]any) {
			d["artifacts"] = append(d["artifacts"].([]any), map[string]any{"installer": []any{map[string]any{"script": "x"}}})
		},
		"app": func(d map[string]any) {
			d["artifacts"] = append(d["artifacts"].([]any), map[string]any{"app": []any{"Agent.app"}})
		},
		"uninstall": func(d map[string]any) {
			d["artifacts"] = append(d["artifacts"].([]any), map[string]any{"uninstall": []any{map[string]any{"script": "x"}}})
		},
		"other binary": func(d map[string]any) {
			d["artifacts"] = append(d["artifacts"].([]any), map[string]any{"binary": []any{"helper"}})
		},
		"redirected": func(d map[string]any) { d["artifacts"].([]any)[0].(map[string]any)["target"] = "/usr/local/bin/x" },
		"no binary":  func(d map[string]any) { d["artifacts"] = d["artifacts"].([]any)[1:] },
		"zap target": func(d map[string]any) {
			d["artifacts"] = append(d["artifacts"].([]any), map[string]any{"zap": []any{map[string]any{"trash": "~/.agent"}}, "target": "/usr/local/bin/agent"})
		},
		"zap script": func(d map[string]any) {
			d["artifacts"] = append(d["artifacts"].([]any), map[string]any{"zap": []any{map[string]any{"script": "x"}}})
		},
		"empty source": func(d map[string]any) { commandCaskTestBinary(d)["binary"] = []any{""} },
		"absolute source": func(d map[string]any) {
			commandCaskTestBinary(d)["binary"] = []any{"/opt/" + commandCaskTestCommand(d)}
		},
		"variable source": func(d map[string]any) {
			commandCaskTestBinary(d)["binary"] = []any{"$HOME/" + commandCaskTestCommand(d)}
		},
		"parent source": func(d map[string]any) { commandCaskTestBinary(d)["binary"] = []any{"../" + commandCaskTestCommand(d)} },
		"other target": func(d map[string]any) {
			binary := commandCaskTestBinary(d)
			binary["binary"] = []any{binary["binary"].([]any)[0], map[string]any{"target": "/usr/local/bin/" + commandCaskTestCommand(d)}}
		},
		"extra option": func(d map[string]any) {
			binary := commandCaskTestBinary(d)
			binary["binary"] = []any{binary["binary"].([]any)[0], map[string]any{"target": commandCaskTestCommand(d), "chmod": "0755"}}
		},
		"formula":        func(d map[string]any) { d["depends_on"] = map[string]any{"formula": []any{"node"}} },
		"no checksum":    func(d map[string]any) { d["sha256"] = "no_check" },
		"another source": func(d map[string]any) { d["tap"] = "someone/tap" },
	} {
		for id := range commandCasks {
			t.Run(name+"/"+id, func(t *testing.T) {
				f := newCommandCaskFixture(t, id)
				change(f.metadata[f.cask.Token].(map[string]any))
				f.onRun = func([]string) error { f.link(false); return nil }
				if err := f.d.Apply(context.Background(), f.r, f.inspect(f.r, engine.Want{Present: true}), f.rec); err == nil || len(f.runner.commands) != 0 {
					t.Fatal("setup installed a cask outside the command contract", err)
				}
			})
		}
	}
}

func TestCommandCaskRefusesAnInstalledRecipeOutsideTheCommandContract(t *testing.T) {
	recipe := func(f *commandCaskFixture) string {
		return filepath.Join(f.location.Prefix, "Caskroom", f.cask.Token, ".metadata", "1", "20260101000000.000", "Casks", f.cask.Token+".json")
	}
	receipt := func(f *commandCaskFixture) string {
		return filepath.Join(f.location.Prefix, "Caskroom", f.cask.Token, ".metadata", "INSTALL_RECEIPT.json")
	}
	compact := func(f *commandCaskFixture, flightBlocks bool, extra ...any) {
		macTestWrite(t, recipe(f), "{}", 0644)
		artifacts := append(slices.Clone(f.metadata[f.cask.Token].(map[string]any)["artifacts"].([]any)), extra...)
		macTestWrite(t, receipt(f), string(caskTestJSON(t, map[string]any{"uninstall_flight_blocks": flightBlocks, "source": map[string]string{"tap": "homebrew/cask"}, "uninstall_artifacts": artifacts}, "$HOMEBREW_PREFIX", f.location.Prefix)), 0644)
	}
	for name, change := range map[string]func(*commandCaskFixture){
		"uninstall script": func(f *commandCaskFixture) {
			installed := caskTestCopy(f.metadata[f.cask.Token].(map[string]any))
			installed["artifacts"] = append(slices.Clone(installed["artifacts"].([]any)), map[string]any{"uninstall": []any{map[string]any{"script": "x"}}})
			macTestWrite(t, recipe(f), string(caskTestJSON(t, installed)), 0644)
		},
		"redirected zap": func(f *commandCaskFixture) {
			installed := caskTestCopy(f.metadata[f.cask.Token].(map[string]any))
			installed["artifacts"] = append(slices.Clone(installed["artifacts"].([]any)), map[string]any{"zap": []any{map[string]any{"trash": "~/.agent"}}, "target": "/usr/local/bin/agent"})
			macTestWrite(t, recipe(f), string(caskTestJSON(t, installed)), 0644)
		},
		"receipt flight blocks": func(f *commandCaskFixture) { compact(f, true) },
		"receipt artifact":      func(f *commandCaskFixture) { compact(f, false, map[string]any{"pkgutil": "com.other"}) },
		"two recipes": func(f *commandCaskFixture) {
			macTestWrite(t, filepath.Join(f.location.Prefix, "Caskroom", f.cask.Token, ".metadata", "0", "20250101000000.000", "Casks", f.cask.Token+".json"), "{}", 0644)
		},
	} {
		for _, status := range []engine.Status{engine.Unhealthy, engine.Outdated} {
			t.Run(name+"/"+status.String(), func(t *testing.T) {
				f := newCommandCaskFixture(t, "cli.codex")
				f.link(false)
				f.recordCask(f.cask.Token)
				change(f)
				f.onRun = func([]string) error { f.link(true); return nil }
				if err := f.d.Apply(context.Background(), f.r, engine.Finding{Status: status}, f.rec); err == nil || len(f.runner.commands) != 0 {
					t.Fatal("setup ran Homebrew with an installed recipe outside the command contract", err)
				}
			})
		}
	}
	f := newCommandCaskFixture(t, "cli.codex")
	f.link(false)
	f.recordCask(f.cask.Token)
	compact(f, false)
	f.onRun = func([]string) error { f.link(true); return nil }
	if err := f.d.Apply(context.Background(), f.r, engine.Finding{Status: engine.Unhealthy}, f.rec); err != nil {
		t.Fatal("the receipt form of the installed recipe was refused", err)
	}
}

func commandCaskTestCommand(d map[string]any) string {
	for _, cask := range commandCasks {
		if cask.Token == d["token"] {
			return cask.Commands[0]
		}
	}
	panic("the fixture is not a command cask")
}

func commandCaskTestBinary(d map[string]any) map[string]any {
	for _, artifact := range d["artifacts"].([]any) {
		if _, found := artifact.(map[string]any)["binary"]; found {
			return artifact.(map[string]any)
		}
	}
	panic("the fixture has no binary")
}

func TestCommandCaskFollowsAPrefixWithALinkedCaskroom(t *testing.T) {
	f := newCommandCaskFixture(t, "cli.claude-code")
	f.link(false)
	f.recordCask(f.cask.Token)
	moved := filepath.Join(f.root, "caskroom-volume")
	if err := os.Rename(filepath.Join(f.location.Prefix, "Caskroom"), moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(moved, filepath.Join(f.location.Prefix, "Caskroom")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(f.command()); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(f.location.Prefix, "Caskroom", f.cask.Token, "1", "claude"), f.command()); err != nil {
		t.Fatal(err)
	}
	if found := f.inspect(f.r, engine.Want{Present: true}); found.Status != engine.Satisfied {
		t.Fatal("a Caskroom behind a link is not the cask", found)
	}
}
