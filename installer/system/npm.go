package system

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/lgmr-dev/dotfiles/installer/catalog"
	"github.com/lgmr-dev/dotfiles/installer/engine"
	"github.com/lgmr-dev/dotfiles/installer/platform"
	"github.com/lgmr-dev/dotfiles/installer/state"
)

// NPM is the provider of the npm-global bindings. It installs each package
// with the npm of the managed Node.js into the private prefix Prefix, so that
// the package and its updater, such as the Update all button of T3 Code, use
// the same prefix. The npm channel decides the version: install takes the
// latest release, and update takes it only when it is later than the
// installed version. Setup made the prefix, so it removes a package that it
// recorded. A package that it did not record stays.
//
// OS is the host system. Node is the managed node executable, CLI the
// npm-cli.js of the managed Node.js and Launcher the npm command beside it
// for the copy-ready lines. Path is the PATH of the process, which the npm
// commands get after the folder of Node, with the list separator of OS. Runner runs the npm commands in the
// foreground.
type NPM struct {
	OS, Prefix          string
	Node, CLI, Launcher string
	Path                string
	Runner              platform.Runner
}

var npmPackageName = regexp.MustCompile(`^(@[a-z0-9][a-z0-9._-]{0,100}/)?[a-z0-9][a-z0-9._-]{0,100}$`)

type npmObservation struct {
	Package, Version     string
	Present, Healthy     bool
	Recorded, Newer      bool
	Redirected           bool
	Issue, Latest, Query string
	Commands             []string
}

func (d *NPM) validate(r catalog.Resource) (string, error) {
	binding := r.Bindings[d.OS]
	if binding.Provider != "npm-global" || !npmPackageName.MatchString(binding.Package) {
		return "", fmt.Errorf("%s has no npm binding on %s", r.ID, d.OS)
	}
	for _, folder := range []string{d.Prefix, d.Node, d.CLI, d.Launcher} {
		if !filepath.IsAbs(folder) || filepath.Clean(folder) != folder {
			return "", errors.New("the npm provider requires absolute clean paths")
		}
	}
	return binding.Package, nil
}

func (d *NPM) packageDir(name string) string {
	root := filepath.Join(d.Prefix, "lib", "node_modules")
	if d.OS == "windows" {
		root = filepath.Join(d.Prefix, "node_modules")
	}
	return filepath.Join(root, filepath.FromSlash(name))
}

func (d *NPM) shim(command string) string {
	if d.OS == "windows" {
		return filepath.Join(d.Prefix, command+".cmd")
	}
	return filepath.Join(d.Prefix, "bin", command)
}

// CommandDirectory returns the folder of the command shims of the prefix.
func (d *NPM) CommandDirectory() string {
	if d.OS == "windows" {
		return d.Prefix
	}
	return filepath.Join(d.Prefix, "bin")
}

type npmManifest struct {
	Name    string          `json:"name"`
	Version string          `json:"version"`
	Bin     json.RawMessage `json:"bin"`
}

func (m npmManifest) commands() ([]string, error) {
	var single string
	if json.Unmarshal(m.Bin, &single) == nil && single != "" {
		return []string{path.Base(m.Name)}, nil
	}
	var named map[string]string
	if err := json.Unmarshal(m.Bin, &named); err != nil || len(named) == 0 {
		return nil, errors.New("the package names no command")
	}
	commands := []string{}
	for name := range named {
		if name == "" || strings.ContainsAny(name, `/\:`) || name == "." || name == ".." {
			return nil, errors.New("the package names an invalid command")
		}
		commands = append(commands, name)
	}
	slices.Sort(commands)
	return commands, nil
}

func (d *NPM) redirection(name string) (string, error) {
	for _, end := range []string{d.packageDir(name), d.CommandDirectory()} {
		chain := []string{}
		for path := end; path != d.Prefix; path = filepath.Dir(path) {
			chain = append(chain, path)
		}
		chain = append(chain, d.Prefix)
		slices.Reverse(chain)
		for _, path := range chain {
			info, err := os.Lstat(path)
			if errors.Is(err, os.ErrNotExist) {
				break
			}
			if err != nil {
				return "", err
			}
			if info.Mode().Type() != fs.ModeDir {
				return path + " is a link or not a folder; setup does not follow it out of its npm prefix", nil
			}
		}
	}
	return "", nil
}

func (d *NPM) physical(name string) error {
	issue, err := d.redirection(name)
	if err == nil && issue != "" {
		err = errors.New(issue)
	}
	return err
}

func (d *NPM) observe(name string, st state.State) (npmObservation, error) {
	o := npmObservation{Package: name, Recorded: st.HasSystem("npm", name)}
	issue, err := d.redirection(name)
	if err != nil {
		return o, err
	}
	if issue != "" {
		o.Present, o.Redirected, o.Issue = true, true, issue
		return o, nil
	}
	dir := d.packageDir(name)
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return o, nil
	}
	if err != nil {
		return o, err
	}
	o.Present = true
	if !info.IsDir() {
		o.Issue = dir + " is not a package folder"
		return o, nil
	}
	data, err := platform.ReadDocument(filepath.Join(dir, "package.json"))
	if err != nil {
		o.Issue = "the package has no readable package.json: " + err.Error()
		return o, nil
	}
	var manifest npmManifest
	if err := json.Unmarshal(data, &manifest); err != nil || manifest.Name != name {
		o.Issue = "the package.json of " + dir + " does not name " + name
		return o, nil
	}
	o.Version = manifest.Version
	if o.Commands, err = manifest.commands(); err != nil {
		o.Issue = err.Error()
		return o, nil
	}
	for _, command := range o.Commands {
		info, err := os.Stat(d.shim(command))
		if err != nil || !info.Mode().IsRegular() || d.OS != "windows" && info.Mode()&0111 == 0 {
			o.Issue = "the command " + d.shim(command) + " is missing, broken or not executable"
			return o, nil
		}
	}
	o.Healthy = true
	return o, nil
}

func (d *NPM) command(args ...string) platform.Command {
	path := filepath.Dir(d.Node)
	if d.Path != "" {
		separator := ":"
		if d.OS == "windows" {
			separator = ";"
		}
		path += separator + d.Path
	}
	return platform.Command{Path: d.Node, Args: append([]string{d.CLI}, args...), Env: []string{"PATH=" + path}}
}

func (d *NPM) line(args ...string) string {
	words := append([]string{d.Launcher}, args...)
	if d.OS == "windows" {
		for i, word := range words {
			words[i] = "'" + strings.ReplaceAll(word, "'", "''") + "'"
		}
		return "& " + strings.Join(words, " ")
	}
	for i, word := range words {
		words[i] = macosShellWord(word)
	}
	return strings.Join(words, " ")
}

func (d *NPM) install(name string) []string {
	return []string{"install", "--global", "--prefix", d.Prefix, "--no-fund", "--no-audit", "--no-update-notifier", "--ignore-scripts=false", "--allow-scripts=" + name, name + "@latest"}
}

func (d *NPM) uninstall(name string) []string {
	return []string{"uninstall", "--global", "--prefix", d.Prefix, "--no-fund", "--no-audit", "--no-update-notifier", name}
}

type npmVersion struct {
	core       [3]int
	prerelease []string
}

func parseNPMVersion(text string) (npmVersion, bool) {
	var v npmVersion
	text, _, _ = strings.Cut(text, "+")
	core, prerelease, hasPrerelease := strings.Cut(text, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, part := range parts {
		number, err := strconv.Atoi(part)
		if err != nil || number < 0 || part != strconv.Itoa(number) {
			return v, false
		}
		v.core[i] = number
	}
	if hasPrerelease {
		v.prerelease = strings.Split(prerelease, ".")
		if slices.Contains(v.prerelease, "") {
			return v, false
		}
	}
	return v, true
}

func comparePrerelease(a, b string) int {
	x, errX := strconv.Atoi(a)
	y, errY := strconv.Atoi(b)
	switch {
	case errX == nil && errY == nil:
		return cmp.Compare(x, y)
	case errX == nil:
		return -1
	case errY == nil:
		return 1
	}
	return strings.Compare(a, b)
}

func (v npmVersion) compare(o npmVersion) int {
	if c := slices.Compare(v.core[:], o.core[:]); c != 0 {
		return c
	}
	switch {
	case len(v.prerelease) == 0 && len(o.prerelease) == 0:
		return 0
	case len(v.prerelease) == 0:
		return 1
	case len(o.prerelease) == 0:
		return -1
	}
	return slices.CompareFunc(v.prerelease, o.prerelease, comparePrerelease)
}

func npmLater(latest, installed string) (bool, error) {
	a, okA := parseNPMVersion(latest)
	b, okB := parseNPMVersion(installed)
	if !okA || !okB {
		return false, fmt.Errorf("npm gave a version that is not semantic: %q or %q", latest, installed)
	}
	return a.compare(b) > 0, nil
}

func (d *NPM) latest(ctx context.Context, name string) (string, error) {
	if d.Runner == nil {
		return "", errors.New("the provider has no command runner")
	}
	output, err := d.Runner.Run(ctx, d.command("view", "--json", "--no-update-notifier", "--loglevel=error", "--fetch-retries=0", "--fetch-timeout=30000", name+"@latest", "version"))
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	var version string
	if json.Unmarshal([]byte(strings.TrimSpace(lines[len(lines)-1])), &version) != nil || version == "" {
		return "", errors.New("npm gave no version")
	}
	return version, nil
}

// Inspect reports the package in the prefix. A package that setup did not
// record stays as it is. A link or a file in place of a folder of the prefix,
// from the prefix down to the package and its command folder, gives Blocked:
// setup never follows it, and Apply and Remove refuse it before npm starts.
// In update mode it asks npm for the latest version of a recorded package.
func (d *NPM) Inspect(ctx context.Context, r catalog.Resource, want engine.Want, rec engine.Records) (engine.Finding, error) {
	if err := ctx.Err(); err != nil {
		return engine.Finding{}, err
	}
	name, err := d.validate(r)
	if err != nil {
		return engine.Finding{}, err
	}
	o, err := d.observe(name, rec.State())
	if err != nil {
		return engine.Finding{}, err
	}
	if want.Present && want.Update && o.Recorded && o.Healthy {
		if o.Latest, err = d.latest(ctx, name); err != nil {
			if ctx.Err() != nil {
				return engine.Finding{}, ctx.Err()
			}
			o.Query = "setup could not ask npm for the latest version of " + name
		} else if o.Newer, err = npmLater(o.Latest, o.Version); err != nil {
			o.Query = err.Error()
		}
	}
	token, err := macosDigest(struct {
		Observation npmObservation
		Want        engine.Want
	}{o, want})
	if err != nil {
		return engine.Finding{}, err
	}
	f := engine.Finding{Status: engine.Satisfied, Version: o.Version, Token: token}
	setup := func(title string) {
		f.Pending = true
		f.Commands = []engine.CommandBlock{{Title: title + " " + name + " with npm", By: "setup", Lines: []string{d.line(d.install(name)...)}}}
	}
	if o.Redirected {
		f.Status, f.Reason = engine.Blocked, o.Issue+": move it away, then run setup again"
		return f, nil
	}
	if !want.Present {
		switch {
		case !o.Present:
			f.Status, f.Reason = engine.Absent, "the package is not installed"
		case o.Recorded:
			f.Pending = true
			f.Commands = []engine.CommandBlock{{Title: "Remove " + name + " from the npm prefix of setup", By: "setup", Lines: []string{d.line(d.uninstall(name)...)}}}
		}
		return f, nil
	}
	switch {
	case !o.Present:
		f.Status = engine.Missing
		setup("Install")
	case !o.Healthy && !o.Recorded:
		f.Status, f.Reason = engine.Blocked, o.Issue+"; setup did not install this package and does not change it: repair it yourself"
		f.Commands = []engine.CommandBlock{{Title: "Repair " + name + " with npm", By: "you", Lines: []string{d.line(d.install(name)...)}}}
	case !o.Healthy:
		f.Status, f.Reason = engine.Unhealthy, o.Issue
		setup("Repair")
	case !o.Recorded:
		f.Notes = []string{"Setup did not install " + name + " in " + d.Prefix + "; it uses the package and does not update it."}
	case o.Query != "":
		f.Notes = []string{o.Query + "; Update tools leaves version " + o.Version + "."}
	case o.Newer:
		f.Status, f.Reason = engine.Outdated, fmt.Sprintf("npm has version %s; version %s is installed", o.Latest, o.Version)
		setup("Update")
	}
	return f, nil
}

func npmMark(r catalog.Resource) string { return r.ID + ":npm-install" }

// Apply installs a missing package, or repairs or updates a recorded one,
// with the latest release. It writes the pending mark and, for a new
// install, the provisional record before npm starts. It clears the mark after
// the package passes its check. When npm leaves no package folder of a new
// install, it drops the mark and the record.
func (d *NPM) Apply(ctx context.Context, r catalog.Resource, approved engine.Finding, rec engine.Records) error {
	name, err := d.validate(r)
	if err != nil {
		return err
	}
	o, err := d.observe(name, rec.State())
	if err != nil {
		return err
	}
	switch approved.Status {
	case engine.Missing:
		if o.Present {
			return errors.New("the npm package " + name + " appeared before its installation; review a fresh plan")
		}
	case engine.Unhealthy, engine.Outdated:
		if !o.Recorded {
			return errors.New("setup does not change an npm package that it did not install")
		}
	default:
		return errors.New("npm has no approved change for " + name)
	}
	if d.Runner == nil {
		return errors.New("the provider has no command runner")
	}
	if err := d.physical(name); err != nil {
		return err
	}
	if err := platform.PrepareDirectory(d.Prefix); err != nil {
		return err
	}
	mark := npmMark(r)
	if err := rec.Update(func(st *state.State) error {
		st.Mark(mark)
		st.AddSystem("npm", name)
		return nil
	}); err != nil {
		return err
	}
	wroteNothing := func() bool {
		_, err := os.Lstat(d.packageDir(name))
		return !o.Recorded && errors.Is(err, os.ErrNotExist)
	}
	if err := d.run(ctx, rec, mark, d.install(name), wroteNothing, func(st *state.State) {
		if !o.Recorded {
			st.RemoveSystem("npm", name)
		}
	}); err != nil {
		return err
	}
	after, err := d.observe(name, rec.State())
	if err != nil {
		return err
	}
	if !after.Healthy {
		return errors.New("the npm package " + name + " did not pass its check after the installation: " + after.Issue)
	}
	return rec.Update(func(st *state.State) error { st.Clear(mark); return nil })
}

func npmRemoveMark(r catalog.Resource) string { return r.ID + ":npm-remove" }

func (d *NPM) run(ctx context.Context, rec engine.Records, mark string, args []string, wroteNothing func() bool, forget func(*state.State)) error {
	if _, err := d.Runner.Run(ctx, d.command(args...)); err != nil {
		text := "npm did not start"
		if _, started := platform.ExitCode(err); started && !wroteNothing() {
			return fmt.Errorf("npm failed; examine its output, run setup again and confirm that the command exited: %w", err)
		} else if started {
			text = "npm stopped before it wrote the package; examine its output and run setup again"
		}
		return errors.Join(fmt.Errorf("%s: %w", text, err), rec.Update(func(st *state.State) error {
			st.Clear(mark)
			forget(st)
			return nil
		}))
	}
	return nil
}

// Remove uninstalls a package that setup recorded from the prefix. It writes
// the pending mark before npm starts and deletes the record and the mark after
// it verified that the prefix does not hold the package. A package without a
// record stays.
func (d *NPM) Remove(ctx context.Context, r catalog.Resource, _ engine.Finding, rec engine.Records) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	name, err := d.validate(r)
	if err != nil {
		return err
	}
	o, err := d.observe(name, rec.State())
	if err != nil {
		return err
	}
	done := func(st *state.State) error {
		st.RemoveSystem("npm", name)
		st.Clear(npmMark(r))
		st.Clear(npmRemoveMark(r))
		return nil
	}
	if !o.Present {
		return rec.Update(done)
	}
	if !o.Recorded {
		return fmt.Errorf("setup did not install %s in %s and does not remove it", name, d.Prefix)
	}
	if d.Runner == nil {
		return errors.New("the provider has no command runner")
	}
	if err := d.physical(name); err != nil {
		return err
	}
	mark := npmRemoveMark(r)
	if err := rec.Update(func(st *state.State) error { st.Mark(mark); return nil }); err != nil {
		return err
	}
	if err := d.run(ctx, rec, mark, d.uninstall(name), func() bool { return false }, func(*state.State) {}); err != nil {
		return err
	}
	after, err := d.observe(name, rec.State())
	if err != nil {
		return err
	}
	if after.Present {
		return errors.New("the npm package " + name + " is still in " + d.Prefix + " after its removal")
	}
	return rec.Update(done)
}
