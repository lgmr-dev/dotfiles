package system

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/lgmr-dev/dotfiles/installer/catalog"
	"github.com/lgmr-dev/dotfiles/installer/engine"
	"github.com/lgmr-dev/dotfiles/installer/platform"
)

const npmTestPackage = "@anthropic-ai/claude-code"

type npmFixture struct {
	t       *testing.T
	d       *NPM
	r       catalog.Resource
	rec     *macTestRecords
	runner  *macTestRunner
	latest  string
	pending [][]string
}

func newNPMFixture(t *testing.T, system string) *npmFixture {
	t.Helper()
	if system != "windows" && runtime.GOOS == "windows" {
		t.Skip("a Linux npm prefix needs POSIX execute bits")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	node := filepath.Join(root, "tools", "tool.node", "current", "bin")
	f := &npmFixture{t: t, rec: newMacTestRecords(), runner: &macTestRunner{}, latest: "1.0.0",
		d: &NPM{OS: system, Prefix: filepath.Join(root, "npm-global"), Node: filepath.Join(node, "node"), CLI: filepath.Join(root, "npm-cli.js"),
			Launcher: filepath.Join(node, "npm"), Path: "/usr/bin"},
		r: catalog.Resource{ID: "cli.claude-code", Action: "package", Bindings: map[string]catalog.Binding{system: {Provider: "npm-global", Package: npmTestPackage}}}}
	f.d.Runner = f.runner
	f.runner.run = func(c platform.Command, _ string) ([]byte, error) {
		f.pending = append(f.pending, f.rec.State().Pending)
		switch c.Args[1] {
		case "view":
			return []byte(`"` + f.latest + `"`), nil
		case "install":
			f.publish(f.latest)
		case "uninstall":
			if err := os.RemoveAll(f.d.packageDir(npmTestPackage)); err != nil {
				t.Fatal(err)
			}
		}
		return nil, nil
	}
	return f
}

func (f *npmFixture) publish(version string) {
	f.t.Helper()
	manifest := `{"name":"` + npmTestPackage + `","version":"` + version + `","bin":{"claude":"cli.js"}}`
	for path, content := range map[string]string{filepath.Join(f.d.packageDir(npmTestPackage), "package.json"): manifest, f.d.shim("claude"): "shim"} {
		if err := os.RemoveAll(path); err != nil {
			f.t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			f.t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0755); err != nil {
			f.t.Fatal(err)
		}
	}
}

func (f *npmFixture) inspect(want engine.Want) engine.Finding {
	f.t.Helper()
	found, err := f.d.Inspect(context.Background(), f.r, want, f.rec)
	if err != nil {
		f.t.Fatal(err)
	}
	return found
}

func (f *npmFixture) verbs() []string {
	verbs := []string{}
	for _, c := range f.runner.commands {
		verbs = append(verbs, c.Args[1])
	}
	return verbs
}

func TestNPMInstallsUpdatesAndRemovesARecordedPackageInThePrivatePrefix(t *testing.T) {
	for system, path := range map[string]string{"linux": ":/usr/bin", "windows": ";/usr/bin"} {
		t.Run(system, func(t *testing.T) {
			f := newNPMFixture(t, system)
			args := []string{"install", "--global", "--prefix", f.d.Prefix, "--no-fund", "--no-audit", "--no-update-notifier", "--ignore-scripts=false", "--allow-scripts=" + npmTestPackage, npmTestPackage + "@latest"}
			install := f.d.line(args...)
			missing := f.inspect(engine.Want{Present: true, Update: true})
			if missing.Status != engine.Missing || !missing.Pending || len(missing.Commands) != 1 || missing.Commands[0].By != "setup" || !slices.Equal(missing.Commands[0].Lines, []string{install}) {
				t.Fatal(missing)
			}
			if err := f.d.Apply(context.Background(), f.r, missing, f.rec); err != nil {
				t.Fatal(err)
			}
			c := f.runner.commands[0]
			if c.Path != f.d.Node || !slices.Equal(c.Args, append([]string{f.d.CLI}, args...)) || !slices.Equal(c.Env, []string{"PATH=" + filepath.Dir(f.d.Node) + path}) {
				t.Fatal("npm did not run with the managed Node.js, the private prefix and the PATH of the system", c)
			}
			if st := f.rec.State(); !slices.Equal(f.pending[0], []string{"cli.claude-code:npm-install"}) || len(st.Pending) != 0 || !st.HasSystem("npm", npmTestPackage) {
				t.Fatal("the installation has no mark or no record", f.pending, st)
			}
			if found := f.inspect(engine.Want{Present: true, Update: true}); found.Status != engine.Satisfied || found.Version != "1.0.0" {
				t.Fatal(found)
			}

			f.latest = "1.1.0"
			if found := f.inspect(engine.Want{Present: true}); found.Status != engine.Satisfied || slices.Contains(f.verbs()[2:], "view") {
				t.Fatal("an Apply request asked npm for updates", found, f.verbs())
			}
			outdated := f.inspect(engine.Want{Present: true, Update: true})
			if outdated.Status != engine.Outdated || !strings.Contains(outdated.Reason, "1.1.0") || !slices.Equal(outdated.Commands[0].Lines, []string{install}) {
				t.Fatal(outdated)
			}
			if err := f.d.Apply(context.Background(), f.r, outdated, f.rec); err != nil {
				t.Fatal(err)
			}
			if found := f.inspect(engine.Want{Present: true, Update: true}); found.Status != engine.Satisfied || found.Version != "1.1.0" {
				t.Fatal(found)
			}

			released := f.inspect(engine.Want{})
			uninstall := []string{"uninstall", "--global", "--prefix", f.d.Prefix, "--no-fund", "--no-audit", "--no-update-notifier", npmTestPackage}
			if !released.Pending || len(released.Commands) != 1 || released.Commands[0].By != "setup" || !slices.Equal(released.Commands[0].Lines, []string{f.d.line(uninstall...)}) {
				t.Fatal(released)
			}
			ran := len(f.runner.commands)
			if err := f.d.Remove(context.Background(), f.r, released, f.rec); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(f.runner.commands[ran].Args, append([]string{f.d.CLI}, uninstall...)) || !slices.Equal(f.pending[len(f.pending)-1], []string{"cli.claude-code:npm-remove"}) {
				t.Fatal("the removal did not run npm uninstall after its mark", f.runner.commands[ran].Args, f.pending)
			}
			if st := f.rec.State(); st.HasSystem("npm", npmTestPackage) || len(st.Pending) != 0 {
				t.Fatal("the removal left its record or its mark", st)
			}
			if found := f.inspect(engine.Want{}); found.Status != engine.Absent {
				t.Fatal(found)
			}
		})
	}
}

func TestNPMUpdateNeverMovesToAnEarlierOrEqualVersion(t *testing.T) {
	for installed, latest := range map[string]string{"2.0.0": "1.9.9", "1.2.0": "1.2.0", "1.10.0": "1.9.0", "1.0.0": "1.0.0-rc.2", "1.0.0-rc.10": "1.0.0-rc.9"} {
		f := newNPMFixture(t, "linux")
		f.latest = installed
		if err := f.d.Apply(context.Background(), f.r, engine.Finding{Status: engine.Missing}, f.rec); err != nil {
			t.Fatal(err)
		}
		f.latest = latest
		if found := f.inspect(engine.Want{Present: true, Update: true}); found.Status != engine.Satisfied || len(found.Commands) != 0 {
			t.Fatal("Update moves", installed, "to", latest, found)
		}
	}
	for installed, latest := range map[string]string{"1.9.0": "1.10.0", "1.0.0-rc.9": "1.0.0-rc.10", "1.0.0-rc.1": "1.0.0", "1.0.0-alpha": "1.0.0-alpha.1"} {
		f := newNPMFixture(t, "linux")
		f.latest = installed
		if err := f.d.Apply(context.Background(), f.r, engine.Finding{Status: engine.Missing}, f.rec); err != nil {
			t.Fatal(err)
		}
		f.latest = latest
		if found := f.inspect(engine.Want{Present: true, Update: true}); found.Status != engine.Outdated {
			t.Fatal("Update does not move", installed, "to", latest, found)
		}
	}
}

func TestNPMUpdateReadsTheVersionWhenNPMWritesNotices(t *testing.T) {
	f := newNPMFixture(t, "linux")
	if err := f.d.Apply(context.Background(), f.r, engine.Finding{Status: engine.Missing}, f.rec); err != nil {
		t.Fatal(err)
	}
	f.latest = "1.1.0"
	plain := f.runner.run
	f.runner.run = func(c platform.Command, input string) ([]byte, error) {
		output, err := plain(c, input)
		if c.Args[1] != "view" {
			return output, err
		}
		if !slices.Contains(c.Args, "--loglevel=error") {
			output = append([]byte("npm warn config production Use `--omit=dev` instead.\n"), output...)
		}
		if !slices.Contains(c.Args, "--no-update-notifier") {
			output = append(output, "\nnpm notice New minor version of npm available!\n"...)
		}
		return output, err
	}
	if found := f.inspect(engine.Want{Present: true, Update: true}); found.Status != engine.Outdated || len(found.Notes) != 0 {
		t.Fatal("a notice of npm hid the update", found)
	}
}

func TestNPMUpdateReadsTheVersionAfterAWarningOfNode(t *testing.T) {
	f := newNPMFixture(t, "linux")
	if err := f.d.Apply(context.Background(), f.r, engine.Finding{Status: engine.Missing}, f.rec); err != nil {
		t.Fatal(err)
	}
	f.latest = "1.8.0"
	plain := f.runner.run
	f.runner.run = func(c platform.Command, input string) ([]byte, error) {
		output, err := plain(c, input)
		if c.Args[1] == "view" {
			output = append([]byte("Warning: Ignoring extra certs from `/missing.pem`, load failed: error:80000002:system library::No such file or directory\n"), output...)
		}
		return output, err
	}
	outdated := f.inspect(engine.Want{Present: true, Update: true})
	if outdated.Status != engine.Outdated {
		t.Fatal("a warning of Node hid the update", outdated)
	}
	if err := f.d.Apply(context.Background(), f.r, outdated, f.rec); err != nil {
		t.Fatal(err)
	}
	if found := f.inspect(engine.Want{Present: true}); found.Version != "1.8.0" {
		t.Fatal("Update did not install the newer release", found)
	}
}

func TestNPMRepairsAShimThatIsNotAnExecutableFile(t *testing.T) {
	faults := map[string]func(string) error{
		"directory": func(shim string) error {
			if err := os.Remove(shim); err != nil {
				return err
			}
			return os.Mkdir(shim, 0755)
		},
	}
	if runtime.GOOS != "windows" {
		faults["no execute bit"] = func(shim string) error { return os.Chmod(shim, 0644) }
	}
	for name, fault := range faults {
		t.Run(name, func(t *testing.T) {
			f := newNPMFixture(t, runtime.GOOS)
			if err := f.d.Apply(context.Background(), f.r, engine.Finding{Status: engine.Missing}, f.rec); err != nil {
				t.Fatal(err)
			}
			if err := fault(f.d.shim("claude")); err != nil {
				t.Fatal(err)
			}
			broken := f.inspect(engine.Want{Present: true})
			if broken.Status != engine.Unhealthy {
				t.Fatal("a broken shim passes its check", broken)
			}
			if err := f.d.Apply(context.Background(), f.r, broken, f.rec); err != nil {
				t.Fatal(err)
			}
			if found := f.inspect(engine.Want{Present: true}); found.Status != engine.Satisfied {
				t.Fatal("the repair did not restore the command", found)
			}
		})
	}
}

func TestNPMNeverFollowsALinkOutOfThePrivatePrefix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fixture needs a POSIX symbolic link")
	}
	for name, part := range map[string]func(*NPM) string{
		"prefix":       func(d *NPM) string { return d.Prefix },
		"lib":          func(d *NPM) string { return filepath.Join(d.Prefix, "lib") },
		"node_modules": func(d *NPM) string { return filepath.Join(d.Prefix, "lib", "node_modules") },
		"scope":        func(d *NPM) string { return filepath.Dir(d.packageDir(npmTestPackage)) },
		"package":      func(d *NPM) string { return d.packageDir(npmTestPackage) },
		"bin":          func(d *NPM) string { return d.CommandDirectory() },
	} {
		t.Run(name, func(t *testing.T) {
			f := newNPMFixture(t, "linux")
			if err := f.d.Apply(context.Background(), f.r, engine.Finding{Status: engine.Missing}, f.rec); err != nil {
				t.Fatal(err)
			}
			folder := part(f.d)
			personal := filepath.Join(t.TempDir(), "personal")
			if err := os.Rename(folder, personal); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(personal, folder); err != nil {
				t.Fatal(err)
			}
			ran := len(f.runner.commands)
			for _, want := range []engine.Want{{Present: true}, {}} {
				if found := f.inspect(want); found.Status != engine.Blocked || found.Pending {
					t.Fatal("setup accepts a link in its npm prefix", want, found)
				}
			}
			if err := f.d.Remove(context.Background(), f.r, f.inspect(engine.Want{}), f.rec); err == nil {
				t.Fatal("setup removed a package through a link in its npm prefix")
			}
			if err := f.d.Apply(context.Background(), f.r, engine.Finding{Status: engine.Unhealthy}, f.rec); err == nil {
				t.Fatal("setup repaired a package through a link in its npm prefix")
			}
			if len(f.runner.commands) != ran {
				t.Fatal("npm ran through a link in the private prefix", f.verbs()[ran:])
			}
			for _, path := range []string{filepath.Join(f.d.packageDir(npmTestPackage), "package.json"), f.d.shim("claude")} {
				if _, err := os.Stat(path); err != nil {
					t.Fatal("the personal package lost a file", err)
				}
			}
		})
	}
}

func TestNPMBlocksAFileInPlaceOfAFolderOfThePrefix(t *testing.T) {
	f := newNPMFixture(t, "linux")
	if err := f.d.Apply(context.Background(), f.r, engine.Finding{Status: engine.Missing}, f.rec); err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(f.d.Prefix, "lib")
	if err := os.RemoveAll(lib); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lib, []byte("file"), 0644); err != nil {
		t.Fatal(err)
	}
	ran := len(f.runner.commands)
	for _, want := range []engine.Want{{Present: true}, {}} {
		found, err := f.d.Inspect(context.Background(), f.r, want, f.rec)
		if err != nil || found.Status != engine.Blocked || !strings.Contains(found.Reason, lib) {
			t.Fatal("a file in place of a folder of the prefix is not Blocked", want, found, err)
		}
	}
	if len(f.runner.commands) != ran {
		t.Fatal("npm ran with a file in place of a folder of the prefix", f.verbs()[ran:])
	}
}

func TestNPMReportsAnUnreadablePrefixAsAnErrorAndNotAsALink(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("the fixture needs a POSIX folder that the user cannot read")
	}
	f := newNPMFixture(t, "linux")
	if err := f.d.Apply(context.Background(), f.r, engine.Finding{Status: engine.Missing}, f.rec); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(f.d.Prefix, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(f.d.Prefix, 0755); err != nil {
			t.Error(err)
		}
	})
	_, err := f.d.Inspect(context.Background(), f.r, engine.Want{Present: true}, f.rec)
	if !errors.Is(err, os.ErrPermission) {
		t.Fatal("an unreadable prefix is not reported as its error", err)
	}
}

func TestNPMRemovalFailureKeepsTheMarkAndTheRecord(t *testing.T) {
	f := newNPMFixture(t, "linux")
	if err := f.d.Apply(context.Background(), f.r, engine.Finding{Status: engine.Missing}, f.rec); err != nil {
		t.Fatal(err)
	}
	f.runner.run = func(platform.Command, string) ([]byte, error) { return nil, macTestExit(1) }
	if err := f.d.Remove(context.Background(), f.r, f.inspect(engine.Want{}), f.rec); err == nil {
		t.Fatal("a failed npm uninstall passed")
	}
	if st := f.rec.State(); !slices.Contains(st.Pending, "cli.claude-code:npm-remove") || !st.HasSystem("npm", npmTestPackage) {
		t.Fatal("a failed removal lost its mark or its record", st.Pending, st.System)
	}
	f.runner.run = func(platform.Command, string) ([]byte, error) {
		return nil, os.RemoveAll(f.d.packageDir(npmTestPackage))
	}
	if err := f.d.Remove(context.Background(), f.r, f.inspect(engine.Want{}), f.rec); err != nil {
		t.Fatal(err)
	}
	if st := f.rec.State(); len(st.Pending) != 0 || st.HasSystem("npm", npmTestPackage) {
		t.Fatal("the next removal did not complete", st.Pending, st.System)
	}
}

func TestNPMUsesAPackageThatSetupDidNotInstallAndNeverChangesIt(t *testing.T) {
	f := newNPMFixture(t, "linux")
	f.publish("0.9.0")
	found := f.inspect(engine.Want{Present: true, Update: true})
	if found.Status != engine.Satisfied || len(found.Notes) != 1 || len(found.Commands) != 0 || len(f.runner.commands) != 0 {
		t.Fatal("setup took over a package that it did not install", found)
	}
	for _, status := range []engine.Status{engine.Missing, engine.Outdated, engine.Unhealthy} {
		if err := f.d.Apply(context.Background(), f.r, engine.Finding{Status: status}, f.rec); err == nil || len(f.runner.commands) != 0 {
			t.Fatal("setup changed a package that it did not install", status, err)
		}
	}
	if err := f.d.Remove(context.Background(), f.r, found, f.rec); err == nil || len(f.runner.commands) != 0 {
		t.Fatal("setup removed a package that it did not install", err)
	}
	if err := os.Remove(f.d.shim("claude")); err != nil {
		t.Fatal(err)
	}
	if broken := f.inspect(engine.Want{Present: true}); broken.Status != engine.Blocked || broken.Commands[0].By != "you" {
		t.Fatal("a broken package that setup did not install is not left to the operator", broken)
	}
}

func TestNPMFailureKeepsTheMarkUntilTheResultIsKnown(t *testing.T) {
	for _, c := range []struct {
		name    string
		failure error
		partial bool
		kept    bool
	}{
		{"not started", errors.New("no such file"), false, false},
		{"exit before a write", macTestExit(1), false, false},
		{"exit after a partial write", macTestExit(1), true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newNPMFixture(t, "linux")
			f.runner.run = func(platform.Command, string) ([]byte, error) {
				if c.partial {
					f.publish("1.0.0")
				}
				return nil, c.failure
			}
			if err := f.d.Apply(context.Background(), f.r, engine.Finding{Status: engine.Missing}, f.rec); err == nil {
				t.Fatal("a failed npm passed")
			}
			st := f.rec.State()
			if slices.Contains(st.Pending, "cli.claude-code:npm-install") != c.kept || st.HasSystem("npm", npmTestPackage) != c.kept {
				t.Fatal("the mark and the record do not follow the result of npm", st.Pending, st.System)
			}
			if c.kept {
				return
			}
			f.publish("0.9.0")
			if err := os.Remove(f.d.shim("claude")); err != nil {
				t.Fatal(err)
			}
			if broken := f.inspect(engine.Want{Present: true}); broken.Status != engine.Blocked || broken.Commands[0].By != "you" {
				t.Fatal("setup takes over a personal package after its own failed install", broken)
			}
		})
	}
}
