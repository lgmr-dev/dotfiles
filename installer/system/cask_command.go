package system

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lgmr-dev/dotfiles/installer/catalog"
	"github.com/lgmr-dev/dotfiles/installer/engine"
	"github.com/lgmr-dev/dotfiles/installer/platform"
	"github.com/lgmr-dev/dotfiles/installer/state"
)

// CommandCask is the reviewed recipe of a cask that holds only commands,
// such as a terminal coding agent. Homebrew links each command into the bin
// folder of its prefix. The cask updates through Homebrew or by itself, so
// the recipe holds no version.
type CommandCask struct {
	Token    string
	Commands []string
}

var commandCasks = map[string]CommandCask{
	"cli.claude-code": {Token: "claude-code", Commands: []string{"claude"}},
	"cli.codex":       {Token: "codex", Commands: []string{"codex"}},
	"cli.copilot":     {Token: "copilot-cli", Commands: []string{"copilot"}},
}

// IsCommandCask reports that the resource is a command cask: its commands
// are in the bin folder of Homebrew.
func IsCommandCask(id string) bool {
	_, ok := commandCasks[id]
	return ok
}

type commandCaskObservation struct {
	Token, Source, Version, Issue string
	Installed, Healthy, Recorded  bool
	Occupied                      string
	Current                       string
	Outdated                      bool
}

func (s *brewSession) commandCaskPath(command string) string {
	return filepath.Join(s.location.Prefix, "bin", command)
}

func (s *brewSession) observeCommandCask(ctx context.Context, cask CommandCask, st state.State, want engine.Want) (commandCaskObservation, error) {
	o := commandCaskObservation{Token: cask.Token, Recorded: st.HasSystem("cask", cask.Token)}
	installed, err := brewInventory(ctx, s.query)
	if err != nil {
		return o, err
	}
	pkg, present := installed["cask/"+cask.Token]
	o.Installed, o.Source, o.Version = present, pkg.Source, pkg.Version
	room := filepath.Join(s.location.Prefix, "Caskroom", cask.Token)
	if resolved, err := filepath.EvalSymlinks(room); err == nil {
		room = resolved
	} else if !errors.Is(err, os.ErrNotExist) {
		return o, err
	}
	room += string(filepath.Separator)
	for _, command := range cask.Commands {
		path := s.commandCaskPath(command)
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			if o.Issue == "" {
				o.Issue = "Homebrew does not link the command " + path
			}
			continue
		} else if err != nil {
			return o, err
		}
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil || !strings.HasPrefix(resolved, room) {
			o.Occupied = path
			if o.Issue == "" {
				o.Issue = "the command " + path + " is not the one of the " + cask.Token + " cask"
			}
		}
	}
	if !present {
		return o, nil
	}
	if o.Source != cask.Token {
		o.Issue = "the cask uses a different Homebrew source " + o.Source
		return o, nil
	}
	if o.Issue != "" {
		return o, nil
	}
	if _, err := s.query(ctx, s.commandCaskPath(cask.Commands[0]), "--version"); err != nil {
		if ctx.Err() != nil {
			return o, ctx.Err()
		}
		o.Issue = "the command " + cask.Commands[0] + " failed its version check: " + err.Error()
		return o, nil
	}
	o.Healthy = true
	if want.Update && want.Present && o.Recorded {
		o.Current, o.Outdated, err = brewOutdatedCask(ctx, s.query, cask.Token)
	}
	return o, err
}

func brewOutdatedCask(ctx context.Context, query MacQuery, token string) (current string, outdated bool, err error) {
	data, queryErr := query(ctx, "brew", "outdated", "--json=v2", "--cask", "--greedy-auto-updates", token)
	var document struct {
		Casks []struct {
			Name    string `json:"name"`
			Current string `json:"current_version"`
		} `json:"casks"`
	}
	if len(data) > 1<<20 || json.Unmarshal(data, &document) != nil || document.Casks == nil {
		return "", false, errors.Join(errors.New("Homebrew gave no list of outdated casks"), queryErr)
	}
	for _, cask := range document.Casks {
		if cask.Name == token {
			return cask.Current, true, nil
		}
	}
	return "", false, nil
}

// ValidateCommandCaskMetadata checks one cask document of `brew info
// --json=v2 --cask` against the contract of a command cask: the
// homebrew/cask tap, a SHA-256, no dependency except the macOS requirement,
// and only these artifacts: one binary for each command of the recipe, linked
// at the bin folder of Homebrew, the completions that Homebrew generates from
// the command, and a zap of trash and rmdir items. A binary target is the bare
// command name, or its path under $HOMEBREW_PREFIX/bin or under the bin folder
// of prefix.
func ValidateCommandCaskMetadata(data []byte, cask CommandCask, prefix string) error {
	var doc caskMetadata
	if len(data) > 1<<20 || json.Unmarshal(data, &doc) != nil || doc.Token != cask.Token || doc.FullToken != cask.Token || doc.Tap != "homebrew/cask" {
		return errors.New("the " + cask.Token + " cask metadata has an unverified source")
	}
	if !homebrewSHA256.MatchString(doc.SHA256) {
		return errors.New("the " + cask.Token + " cask has no SHA-256")
	}
	for key := range doc.DependsOn {
		if key != "macos" {
			return errors.New("the " + cask.Token + " cask has a dependency other than macOS")
		}
	}
	return validateCommandCaskArtifacts(doc.Artifacts, cask, prefix)
}

func validateCommandCaskArtifacts(artifacts []map[string]json.RawMessage, cask CommandCask, prefix string) error {
	linked := map[string]bool{}
	for _, artifact := range artifacts {
		kind := ""
		for key := range artifact {
			if key != "target" {
				if kind != "" {
					return errors.New("ambiguous artifact in the " + cask.Token + " cask")
				}
				kind = key
			}
		}
		if _, targeted := artifact["target"]; targeted && kind != "binary" {
			return errors.New("redirected " + kind + " in the " + cask.Token + " cask")
		}
		switch kind {
		case "generate_completions_from_executable":
		case "zap":
			var zap []map[string]json.RawMessage
			if json.Unmarshal(artifact[kind], &zap) != nil {
				return errors.New("invalid zap in the " + cask.Token + " cask")
			}
			for _, item := range zap {
				for key := range item {
					if key != "trash" && key != "rmdir" {
						return errors.New("unsupported zap in the " + cask.Token + " cask")
					}
				}
			}
		case "binary":
			command, valid := commandCaskBinary(artifact, prefix)
			if !valid {
				return errors.New("invalid or redirected binary in the " + cask.Token + " cask")
			}
			if !slices.Contains(cask.Commands, command) || linked[command] {
				return errors.New("unexpected binary " + command + " in the " + cask.Token + " cask")
			}
			linked[command] = true
		default:
			return fmt.Errorf("the %s cask has the unsupported artifact %q", cask.Token, kind)
		}
	}
	if len(linked) != len(cask.Commands) {
		return errors.New("the " + cask.Token + " cask does not link each reviewed command")
	}
	return nil
}

func commandCaskBinary(artifact map[string]json.RawMessage, prefix string) (string, bool) {
	var parts []json.RawMessage
	var source string
	if json.Unmarshal(artifact["binary"], &parts) != nil || len(parts) == 0 || len(parts) > 2 || json.Unmarshal(parts[0], &source) != nil {
		return "", false
	}
	if source == "" || strings.HasPrefix(source, "/") || strings.HasPrefix(source, "$") || slices.Contains(strings.Split(source, "/"), "..") {
		return "", false
	}
	targets := []json.RawMessage{}
	if raw, targeted := artifact["target"]; targeted {
		targets = append(targets, raw)
	}
	if len(parts) == 2 {
		var options map[string]json.RawMessage
		if json.Unmarshal(parts[1], &options) != nil || len(options) != 1 || options["target"] == nil {
			return "", false
		}
		targets = append(targets, options["target"])
	}
	switch len(targets) {
	case 0:
		return path.Base(source), true
	case 1:
		var target string
		if json.Unmarshal(targets[0], &target) != nil {
			return "", false
		}
		for _, folder := range []string{"$HOMEBREW_PREFIX/bin/", path.Join(prefix, "bin") + "/", ""} {
			if command, found := strings.CutPrefix(target, folder); found && command != "" && command != "." && command != ".." && !strings.Contains(command, "/") {
				return command, true
			}
		}
	}
	return "", false
}

func (s *brewSession) checkInstalledCommandCask(cask CommandCask) error {
	room, err := filepath.EvalSymlinks(filepath.Join(s.location.Prefix, "Caskroom", cask.Token))
	if err != nil {
		return err
	}
	root := filepath.Join(room, ".metadata")
	paths, err := filepath.Glob(filepath.Join(root, "*", "*", "Casks", "*"))
	if err != nil {
		return err
	}
	if len(paths) != 1 || filepath.Base(paths[0]) != cask.Token+".json" {
		return errors.New("the installed recipe of the " + cask.Token + " cask is ambiguous or executable")
	}
	bound, err := platform.BindDestination(paths[0])
	if err != nil || bound != paths[0] {
		return errors.Join(errors.New("the installed recipe of the "+cask.Token+" cask was redirected"), err)
	}
	data, err := platform.ReadDocument(paths[0])
	if err != nil {
		return err
	}
	var compact map[string]json.RawMessage
	if json.Unmarshal(data, &compact) != nil {
		return errors.New("the installed recipe of the " + cask.Token + " cask is not valid")
	}
	if len(compact) != 0 {
		return ValidateCommandCaskMetadata(data, cask, s.location.Prefix)
	}
	data, err = platform.ReadDocument(filepath.Join(root, "INSTALL_RECEIPT.json"))
	if err != nil {
		return err
	}
	var receipt struct {
		FlightBlocks *bool `json:"uninstall_flight_blocks"`
		Source       struct {
			Tap string `json:"tap"`
		} `json:"source"`
		Artifacts []map[string]json.RawMessage `json:"uninstall_artifacts"`
	}
	if len(data) > 1<<20 || json.Unmarshal(data, &receipt) != nil || receipt.FlightBlocks == nil || *receipt.FlightBlocks || receipt.Source.Tap != "homebrew/cask" {
		return errors.New("the " + cask.Token + " cask receipt has an unverified source or executable uninstall hooks")
	}
	return validateCommandCaskArtifacts(receipt.Artifacts, cask, s.location.Prefix)
}

func (s *brewSession) checkCommandCaskMetadata(ctx context.Context, cask CommandCask) error {
	output, err := s.query(ctx, "brew", "info", "--json=v2", "--cask", cask.Token)
	if err != nil {
		return err
	}
	var doc struct {
		Casks []json.RawMessage `json:"casks"`
	}
	if len(output) > 1<<20 || json.Unmarshal(output, &doc) != nil || len(doc.Casks) != 1 {
		return errors.New("the " + cask.Token + " cask metadata is incomplete")
	}
	return ValidateCommandCaskMetadata(doc.Casks[0], cask, s.location.Prefix)
}

func commandCaskArguments(verb, token string) []string {
	return []string{verb, "--cask", "--require-sha", token}
}

func (s *brewSession) inspectCommandCask(ctx context.Context, cask CommandCask, want engine.Want, st state.State) (engine.Finding, error) {
	o, err := s.observeCommandCask(ctx, cask, st, want)
	if err != nil {
		return engine.Finding{}, err
	}
	token, err := macosDigest(struct {
		Observation commandCaskObservation
		Want        engine.Want
	}{o, want})
	if err != nil {
		return engine.Finding{}, err
	}
	f := engine.Finding{Status: engine.Satisfied, Version: o.Version, Token: token}
	setup := func(title, verb string) {
		f.Pending = true
		f.Commands = []engine.CommandBlock{{Title: title + " " + cask.Token + " with Homebrew", By: "setup", Lines: []string{s.line(true, commandCaskArguments(verb, cask.Token)...)}}}
	}
	if !want.Present {
		switch {
		case !o.Installed:
			f.Status, f.Reason = engine.Absent, "the cask is not installed"
		case o.Recorded:
			block, note := s.removalBlock(cask.Token, true)
			f.Commands, f.Notes = []engine.CommandBlock{block}, []string{note, "Personal data of " + cask.Token + " stays. Setup never runs zap."}
		}
		return f, nil
	}
	switch {
	case !o.Installed && o.Occupied != "":
		f.Status, f.Reason = engine.Blocked, "preserve the existing file at "+o.Occupied+"; the "+cask.Token+" cask links its own command there"
	case !o.Installed:
		f.Status = engine.Missing
		setup("Install", "install")
	case o.Source != cask.Token:
		f.Status, f.Reason = engine.Blocked, o.Issue+"; preserve it"
	case !o.Healthy && !o.Recorded:
		f.Status, f.Reason = engine.Blocked, o.Issue+"; setup did not install this cask and does not change it: repair it yourself"
		f.Commands = []engine.CommandBlock{{Title: "Repair " + cask.Token + " with Homebrew", By: "you", Lines: []string{s.line(true, commandCaskArguments("reinstall", cask.Token)...)}}}
	case !o.Healthy && o.Occupied != "":
		f.Status, f.Reason = engine.Blocked, o.Issue+"; preserve that file"
	case !o.Healthy:
		f.Status, f.Reason = engine.Unhealthy, o.Issue
		setup("Repair", "reinstall")
	case !o.Recorded:
		f.Notes = []string{"Setup did not install the " + cask.Token + " cask; it uses the cask and does not update it."}
	case o.Outdated:
		f.Status, f.Reason = engine.Outdated, fmt.Sprintf("Homebrew has version %s; version %s is installed", o.Current, o.Version)
		setup("Update", "upgrade")
	}
	return f, nil
}

func (d *Brew) applyCommandCask(ctx context.Context, s *brewSession, r catalog.Resource, cask CommandCask, approved engine.Finding, rec engine.Records) error {
	o, err := s.observeCommandCask(ctx, cask, rec.State(), engine.Want{Present: true})
	if err != nil {
		return err
	}
	verb, action := "", ""
	switch approved.Status {
	case engine.Missing:
		verb, action = "install", "install"
		if o.Installed || o.Occupied != "" {
			return errors.New("the " + cask.Token + " cask or its command appeared before the installation; review a fresh plan")
		}
	case engine.Unhealthy:
		verb, action = "reinstall", "repair"
	case engine.Outdated:
		verb, action = "upgrade", "update"
	default:
		return errors.New("Homebrew has no approved change for " + cask.Token)
	}
	if verb != "install" && (!o.Installed || !o.Recorded || o.Source != cask.Token) {
		return errors.New("pre-existing Homebrew package cannot be updated or repaired implicitly")
	}
	if verb != "install" {
		if err := s.checkInstalledCommandCask(cask); err != nil {
			return err
		}
	}
	if err := s.checkCommandCaskMetadata(ctx, cask); err != nil {
		return err
	}
	mark, provisional := brewMark(r, action), ""
	if !o.Recorded {
		provisional = cask.Token
	}
	if err := d.begin(rec, mark, "cask", provisional); err != nil {
		return err
	}
	if err := d.run(ctx, rec, s.command(true, commandCaskArguments(verb, cask.Token)...), mark, "cask", provisional); err != nil {
		return err
	}
	after, err := s.observeCommandCask(ctx, cask, rec.State(), engine.Want{Present: true})
	if err != nil {
		return err
	}
	if !after.Installed || !after.Healthy {
		return errors.New("Homebrew cask " + cask.Token + " did not pass its command check: " + after.Issue)
	}
	return macosClearMark(rec, mark)
}
