package installer

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const npmProvider = "npm-global"

var npmPackageName = regexp.MustCompile(`^(?:@[a-z0-9][a-z0-9._-]*/)?[a-z0-9][a-z0-9._-]*$`)

// NpmDriver installs npm packages into one private global prefix with the
// managed Node.js. The prefix is the npm channel that T3 Code and the
// package's own updater use later, so setup pins no version there.
type NpmDriver struct {
	Prefix, Records, Node, Path string
	Windows                     bool
	Packages                    map[string]string
	Run                         func(context.Context, nativeCommand) ([]byte, error)
}

type npmRecord struct {
	Schema    int    `json:"schema"`
	Resource  string `json:"resource"`
	Package   string `json:"package"`
	Operation string `json:"operation"`
	Action    string `json:"action"`
	Complete  bool   `json:"complete,omitempty"`
}

func configureNpm(catalog *Catalog, target Context, stateDirectory, node string, systemDirectories []string, run func(context.Context, nativeCommand) ([]byte, error)) *NpmDriver {
	separator := ":"
	if target.OS == "windows" {
		separator = ";"
	}
	path := strings.Join(append([]string{filepath.Dir(node)}, systemDirectories...), separator)
	d := &NpmDriver{Prefix: filepath.Join(stateDirectory, "npm-global"), Records: filepath.Join(stateDirectory, "npm"), Node: node, Path: path, Windows: target.OS == "windows", Packages: map[string]string{}, Run: run}
	for _, resource := range catalog.Resources {
		if binding := resource.Bindings[target.OS]; binding.Provider == npmProvider {
			d.Packages[resource.ID] = binding.Package
		}
	}
	return d
}

func npmCommandDirectories(catalog *Catalog, target Context, d *NpmDriver, selected []string) []string {
	for _, id := range selected {
		if resource, ok := catalog.Resource(id); ok && resource.Bindings[target.OS].Provider == npmProvider {
			return []string{d.binDirectory()}
		}
	}
	return nil
}

func (d *NpmDriver) binDirectory() string {
	if d.Windows {
		return d.Prefix
	}
	return filepath.Join(d.Prefix, "bin")
}

func (d *NpmDriver) packageDirectory(name string) string {
	if d.Windows {
		return filepath.Join(d.Prefix, "node_modules", filepath.FromSlash(name))
	}
	return filepath.Join(d.Prefix, "lib", "node_modules", filepath.FromSlash(name))
}

func (d *NpmDriver) record(id string) string { return filepath.Join(d.Records, id+".json") }

func (d *NpmDriver) validate(r Resource) (string, error) {
	name, ok := d.Packages[r.ID]
	for _, path := range []string{d.Prefix, d.Records, d.Node} {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path {
			ok = false
		}
	}
	if !ok || !npmPackageName.MatchString(name) || !resourceID.MatchString(r.ID) {
		return "", errors.New("invalid npm provider boundary")
	}
	return name, nil
}

func (d *NpmDriver) readRecord(id string) (*npmRecord, error) {
	data, err := readDocument(d.record(id))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	var record npmRecord
	if err == nil {
		err = Decode(data, &record)
	}
	if err == nil && (record.Schema != 1 || record.Resource != id || record.Package != d.Packages[id] || !operationID.MatchString(record.Operation) || !slices.Contains([]string{"install", "update", "repair", "remove"}, record.Action)) {
		err = errors.New("invalid identity")
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read the npm record %s: %w", d.record(id), err)
	}
	return &record, nil
}

type npmPackage struct {
	Present  bool
	Version  string
	Commands []string
}

func (d *NpmDriver) checkPrivateFolders(name string) error {
	for _, folder := range []string{d.packageDirectory(name), d.binDirectory()} {
		relative, err := filepath.Rel(d.Prefix, folder)
		if err != nil {
			return err
		}
		path := d.Prefix
		for _, part := range append([]string{"."}, strings.Split(relative, string(filepath.Separator))...) {
			path = filepath.Join(path, part)
			info, err := os.Lstat(path)
			if errors.Is(err, os.ErrNotExist) {
				break
			}
			if err != nil {
				return err
			}
			if info.Mode().Type() != os.ModeDir {
				return errors.New(path + " is not a private folder of setup. Setup does not run npm through it.")
			}
		}
	}
	return nil
}

func (d *NpmDriver) inspect(name string) (npmPackage, error) {
	data, err := os.ReadFile(filepath.Join(d.packageDirectory(name), "package.json"))
	if errors.Is(err, os.ErrNotExist) {
		if _, folderErr := os.Lstat(d.packageDirectory(name)); !errors.Is(folderErr, os.ErrNotExist) {
			return npmPackage{}, errors.Join(errors.New("the npm package folder of "+name+" has no package.json"), folderErr)
		}
		return npmPackage{}, nil
	}
	if err != nil {
		return npmPackage{}, err
	}
	var manifest struct {
		Name    string          `json:"name"`
		Version string          `json:"version"`
		Bin     json.RawMessage `json:"bin"`
	}
	if len(data) > 1<<20 || json.Unmarshal(data, &manifest) != nil || manifest.Name != name {
		return npmPackage{}, errors.New("the npm package manifest differs from " + name)
	}
	pkg := npmPackage{Present: true, Version: manifest.Version}
	var single string
	var named map[string]string
	switch {
	case json.Unmarshal(manifest.Bin, &named) == nil && len(named) > 0:
	case json.Unmarshal(manifest.Bin, &single) == nil && single != "":
		named = map[string]string{name[strings.LastIndex(name, "/")+1:]: single}
	default:
		return pkg, errors.New("the npm package " + name + " declares no command")
	}
	for command := range named {
		if command == "" || command == "." || command == ".." || strings.ContainsAny(command, `/\:`) {
			return pkg, errors.New("the npm package " + name + " declares an invalid command")
		}
		if d.Windows {
			command += ".cmd"
		}
		pkg.Commands = append(pkg.Commands, filepath.Join(d.binDirectory(), command))
	}
	slices.Sort(pkg.Commands)
	for _, shim := range pkg.Commands {
		info, statErr := os.Stat(shim)
		if err == nil && (statErr != nil || !info.Mode().IsRegular() || !d.Windows && info.Mode().Perm()&0111 == 0) {
			err = errors.New("the command " + filepath.Base(shim) + " is missing or cannot run")
		}
	}
	return pkg, err
}

func (d *NpmDriver) Observe(ctx context.Context, r Resource, receipt Receipt) (Observation, error) {
	if err := ctx.Err(); err != nil {
		return Observation{}, err
	}
	name, err := d.validate(r)
	if err != nil {
		return Observation{}, err
	}
	o := Observation{Provider: npmProvider, Identity: d.packageDirectory(name), Scope: "user",
		ApplyDetail:   "install the npm package " + name + " with the managed Node.js into " + d.Prefix + ". npm, its own updater and T3 Code can update it. Personal settings stay.",
		RemovalDetail: "uninstall the npm package " + name + " from " + d.Prefix + ". Personal settings stay."}
	if err := d.checkPrivateFolders(name); err != nil {
		return Observation{Unknown: true, Provider: npmProvider, Scope: "user", Pending: err.Error()}, nil
	}
	record, err := d.readRecord(r.ID)
	if err != nil {
		return Observation{Unknown: true, Provider: npmProvider, Scope: "user", Pending: err.Error()}, nil
	}
	pkg, err := d.inspect(name)
	present := pkg.Present
	fingerprint, digestErr := digest(struct{ Provider, Prefix, Package string }{npmProvider, d.Prefix, name})
	if digestErr != nil {
		return o, digestErr
	}
	if record != nil && !record.Complete && receipt.Status == "in-progress" && receipt.OperationID == record.Operation {
		token, err := digest(struct {
			Record  npmRecord
			Present bool
		}{*record, present})
		if present {
			o.Present, o.Fingerprint = true, fingerprint
		}
		o.Pending = "resume the saved npm " + record.Action
		o.ResourceResume = &ResourceResume{Operation: record.Operation, Token: token}
		return o, err
	}
	if err != nil && receipt.Ownership == "created" {
		o.Present, o.Fingerprint, o.HealthIssue = true, fingerprint, err.Error()
		return o, nil
	}
	if err != nil && record != nil && !record.Complete && record.Action != "remove" {
		o.HealthIssue = "an earlier npm " + record.Action + " did not finish: " + err.Error() + ". Apply installs it again."
		return o, nil
	}
	if err != nil && !present {
		return Observation{Unknown: true, Provider: npmProvider, Scope: "user", Pending: d.foreignPackage(name, err)}, nil
	}
	o.Present = present
	if present {
		o.Fingerprint = fingerprint
		o.Healthy = err == nil
		if err != nil {
			o.HealthIssue = err.Error()
			o.ApplyBlocked = d.foreignPackage(name, err)
		}
	}
	if record == nil {
		return o, nil
	}
	if !record.Complete {
		if present && receipt.Ownership == "created" {
			o.HealthIssue = "an earlier npm " + record.Action + " did not finish. Apply runs it again."
			o.Healthy = false
		}
		return o, nil
	}
	if record.Action == "remove" && !present || record.Action != "remove" && o.Healthy {
		o.CompletedOperation = record.Operation
	}
	return o, nil
}

func (d *NpmDriver) foreignPackage(name string, err error) string {
	return err.Error() + ". Setup did not install this package. Remove it with `npm uninstall --global --prefix " + d.Prefix + " " + name + "`, then run setup again."
}

func (d *NpmDriver) Apply(ctx context.Context, r Resource, op Operation, receipt Receipt) (Observation, error) {
	action := op.Action
	if !slices.Contains([]string{"install", "update", "repair"}, action) {
		return Observation{}, fmt.Errorf("npm cannot %s %s", action, r.Name)
	}
	return d.change(ctx, r, action, receipt)
}

func (d *NpmDriver) Remove(ctx context.Context, r Resource, receipt Receipt) (Observation, error) {
	return d.change(ctx, r, "remove", receipt)
}

// ResumeResource runs the saved npm command again. npm install and uninstall
// are idempotent, so a second run finishes an interrupted one.
func (d *NpmDriver) ResumeResource(ctx context.Context, r Resource, op Operation, receipt Receipt) (Observation, error) {
	record, err := d.readRecord(r.ID)
	if err != nil {
		return Observation{}, err
	}
	if record == nil || record.Complete || record.Operation != receipt.OperationID {
		return Observation{}, errors.New("the saved npm operation differs from the approved recovery")
	}
	return d.change(ctx, r, record.Action, receipt)
}

func (d *NpmDriver) change(ctx context.Context, r Resource, action string, receipt Receipt) (Observation, error) {
	name, err := d.validate(r)
	if err != nil {
		return Observation{}, err
	}
	if d.Run == nil || !operationID.MatchString(receipt.OperationID) {
		return Observation{}, errors.New("npm mutation requires its saved operation")
	}
	if err := d.checkPrivateFolders(name); err != nil {
		return Observation{}, err
	}
	record := npmRecord{Schema: 1, Resource: r.ID, Package: name, Operation: receipt.OperationID, Action: action}
	if err := saveDocument(d.record(r.ID), record); err != nil {
		return Observation{}, err
	}
	run := true
	if action == "update" {
		if run, err = d.newerRelease(ctx, name); err != nil {
			run = false
			reportDetail(ctx, "%s: setup keeps the installed version, because %v", name, err)
		}
	}
	arguments := []string{"install", "--global", "--prefix", d.Prefix, "--no-fund", "--no-audit", "--no-update-notifier", "--ignore-scripts=false", "--allow-scripts=" + name, name + "@latest"}
	if action == "remove" {
		arguments = []string{"uninstall", "--global", "--prefix", d.Prefix, "--no-fund", "--no-audit", "--no-update-notifier", name}
	}
	if run {
		if _, err := d.npm(ctx, arguments...); err != nil {
			err = fmt.Errorf("npm could not %s %s: %w", action, name, err)
			if _, missing := os.Lstat(d.packageDirectory(name)); action == "install" && errors.Is(missing, os.ErrNotExist) {
				err = errors.Join(err, os.Remove(d.record(r.ID)))
			}
			return Observation{}, err
		}
	}
	if pkg, err := d.inspect(name); err != nil || pkg.Present == (action == "remove") {
		return Observation{}, errors.Join(fmt.Errorf("npm did not %s %s", action, name), err)
	}
	record.Complete = true
	if err := saveDocument(d.record(r.ID), record); err != nil {
		return Observation{}, err
	}
	return d.Observe(ctx, r, receipt)
}

func (d *NpmDriver) npm(ctx context.Context, arguments ...string) ([]byte, error) {
	cli := filepath.Join(filepath.Dir(filepath.Dir(d.Node)), "lib", "node_modules", "npm", "bin", "npm-cli.js")
	if d.Windows {
		cli = filepath.Join(filepath.Dir(d.Node), "node_modules", "npm", "bin", "npm-cli.js")
	}
	command := nativeCommand{Program: d.Node, Arguments: append([]string{cli}, arguments...), Environment: []string{"PATH=" + d.Path}}
	if err := command.validate(); err != nil {
		return nil, err
	}
	return d.Run(ctx, command)
}

func (d *NpmDriver) newerRelease(ctx context.Context, name string) (bool, error) {
	pkg, err := d.inspect(name)
	if err != nil && !pkg.Present {
		return false, err
	}
	output, err := d.npm(ctx, "view", "--json", "--no-update-notifier", "--loglevel=error", "--fetch-retries=0", "--fetch-timeout=30000", name+"@latest", "version")
	lines := strings.Fields(strings.TrimSpace(string(output)))
	var latest string
	if err != nil || len(lines) == 0 || json.Unmarshal([]byte(lines[len(lines)-1]), &latest) != nil {
		return false, errors.Join(fmt.Errorf("npm gave no latest version of %s", name), err)
	}
	return npmLater(latest, pkg.Version)
}

type npmVersion struct {
	core       [3]int
	prerelease []string
}

func parseNpmVersion(text string) (npmVersion, bool) {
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
	a, okA := parseNpmVersion(latest)
	b, okB := parseNpmVersion(installed)
	if !okA || !okB {
		return false, fmt.Errorf("npm gave a version that is not semantic: %q or %q", latest, installed)
	}
	return a.compare(b) > 0, nil
}
