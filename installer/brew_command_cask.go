package installer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type brewCommandCask struct {
	Token, Command string
}

var brewCommandCasks = map[string]brewCommandCask{
	"cli.claude-code": {Token: "claude-code", Command: "claude"},
	"cli.codex":       {Token: "codex", Command: "codex"},
	"cli.copilot":     {Token: "copilot-cli", Command: "copilot"},
}

func (d *BrewDriver) isCask(id string) bool {
	_, app := d.Casks[id]
	_, command := d.CommandCasks[id]
	return app || command
}

func commandCaskArguments(action, token string) []string {
	switch action {
	case "install":
		return []string{"install", "--cask", "--require-sha", token}
	case "repair":
		return []string{"reinstall", "--cask", "--require-sha", token}
	case "update":
		return []string{"upgrade", "--cask", "--require-sha", token}
	case "remove":
		return []string{"uninstall", "--cask", token}
	}
	return nil
}

func (d *BrewDriver) caskroom(token string) string {
	return filepath.Join(filepath.Dir(d.Cellar), "Caskroom", token)
}

func (d *BrewDriver) commandCaskBinary(cask brewCommandCask) string {
	return filepath.Join(filepath.Dir(d.Cellar), "bin", cask.Command)
}

func (d *BrewDriver) commandCaskLinked(cask brewCommandCask) bool {
	target, err := filepath.EvalSymlinks(d.commandCaskBinary(cask))
	if err != nil {
		return false
	}
	root, err := filepath.EvalSymlinks(d.caskroom(cask.Token))
	return err == nil && strings.HasPrefix(target, root+string(filepath.Separator))
}

func (d *BrewDriver) observeCommandCask(o Observation, cask brewCommandCask) Observation {
	o.Provider, o.Identity = "homebrew-cask", d.caskroom(cask.Token)
	o.ApplyDetail = "install the official Homebrew cask; brew upgrade, its own updater and T3 Code can update it; personal settings stay"
	o.RemovalDetail = "uninstall the Homebrew cask without its zap step; personal settings stay"
	if o.Present && o.Healthy && !d.commandCaskLinked(cask) {
		o.Healthy, o.HealthIssue = false, "the "+cask.Command+" command does not run from its Homebrew cask"
	}
	if !o.Present {
		if _, err := os.Lstat(d.commandCaskBinary(cask)); err == nil {
			o.ApplyBlocked = "preserve the existing " + cask.Command + " command at " + d.commandCaskBinary(cask) + "; it does not come from the Homebrew cask"
		} else if !errors.Is(err, os.ErrNotExist) {
			o.ApplyBlocked = "inspect " + d.commandCaskBinary(cask) + ": " + err.Error()
		}
	}
	return o
}

func (d *BrewDriver) checkCommandCaskMutation(ctx context.Context, intent brewIntent, cask brewCommandCask) error {
	if intent.Action == "install" {
		if _, err := os.Lstat(d.commandCaskBinary(cask)); !errors.Is(err, os.ErrNotExist) {
			return errors.Join(errors.New("preserve the existing "+cask.Command+" command"), err)
		}
	}
	installed, err := brewInventory(ctx, d.Query)
	if err != nil {
		return err
	}
	if _, exists := installed["cask/"+intent.Package]; exists {
		if err := d.commandCaskInstalledRecipe(cask); err != nil {
			return err
		}
	}
	if intent.Action == "remove" {
		return nil
	}
	output, err := d.Query(ctx, false, "brew", nil, "info", "--json=v2", "--cask", intent.Package)
	if err != nil {
		return err
	}
	var doc struct {
		Casks []json.RawMessage `json:"casks"`
	}
	if len(output) > 1<<20 || json.Unmarshal(output, &doc) != nil || len(doc.Casks) != 1 {
		return errors.New("Homebrew cask metadata is incomplete")
	}
	return validateCommandCaskMetadata(doc.Casks[0], cask, d.commandCaskBinary(cask), false)
}

func validateCommandCaskMetadata(data []byte, cask brewCommandCask, binary string, installed bool) error {
	var doc brewApplicationMetadata
	if len(data) > 1<<20 || json.Unmarshal(data, &doc) != nil || doc.Token != cask.Token || doc.FullToken != cask.Token || doc.Tap != "homebrew/cask" {
		return errors.New("Homebrew cask metadata has an unverified source")
	}
	if !installed {
		changed := !operationID.MatchString(doc.SHA256)
		for key := range doc.DependsOn {
			changed = changed || key != "macos"
		}
		if changed {
			return errors.New("Homebrew cask changed its checksum or dependency contract")
		}
	}
	return validateCommandCaskArtifacts(doc.Artifacts, cask, binary)
}

func validateCommandCaskArtifacts(artifacts []map[string]json.RawMessage, cask brewCommandCask, binary string) error {
	binaries := 0
	for _, artifact := range artifacts {
		kind := ""
		for key := range artifact {
			if key != "target" {
				if kind != "" {
					return errors.New("ambiguous Homebrew cask artifact")
				}
				kind = key
			}
		}
		if _, targeted := artifact["target"]; targeted && kind != "binary" {
			return errors.New("Homebrew cask artifact " + kind + " has an unexpected target")
		}
		switch kind {
		case "binary":
			if err := validateCommandCaskBinary(artifact, cask.Command, binary); err != nil {
				return err
			}
			binaries++
		case "generate_completions_from_executable":
		case "zap":
			var zap []map[string]json.RawMessage
			if json.Unmarshal(artifact[kind], &zap) != nil {
				return errors.New("invalid unused zap metadata")
			}
			for _, item := range zap {
				for key := range item {
					if key != "trash" && key != "rmdir" {
						return errors.New("unsupported zap metadata")
					}
				}
			}
		default:
			return fmt.Errorf("Homebrew cask contains unsupported artifact %s", kind)
		}
	}
	if binaries != 1 {
		return errors.New("Homebrew cask must link exactly its one command")
	}
	return nil
}

func validateCommandCaskBinary(artifact map[string]json.RawMessage, command, binary string) error {
	var values []json.RawMessage
	var source string
	if json.Unmarshal(artifact["binary"], &values) != nil || len(values) < 1 || len(values) > 2 || json.Unmarshal(values[0], &source) != nil || source == "" || strings.HasPrefix(source, "/") || strings.HasPrefix(source, "$") || slices.Contains(strings.Split(source, "/"), "..") {
		return errors.New("Homebrew cask command differs from its reviewed contract")
	}
	var targets []string
	if len(values) == 2 {
		var options map[string]string
		if json.Unmarshal(values[1], &options) != nil || len(options) != 1 || options["target"] == "" {
			return errors.New("Homebrew cask command differs from its reviewed contract")
		}
		targets = append(targets, options["target"])
	}
	if raw, ok := artifact["target"]; ok {
		var target string
		if json.Unmarshal(raw, &target) != nil {
			return errors.New("Homebrew cask command differs from its reviewed contract")
		}
		targets = append(targets, target)
	}
	if len(targets) == 0 && filepath.Base(source) != command {
		return errors.New("Homebrew cask command was redirected")
	}
	for _, target := range targets {
		if target != "$HOMEBREW_PREFIX/bin/"+command && target != binary && target != command {
			return errors.New("Homebrew cask command was redirected")
		}
	}
	return nil
}

func (d *BrewDriver) commandCaskInstalledRecipe(cask brewCommandCask) error {
	root := filepath.Join(d.caskroom(cask.Token), ".metadata")
	paths, err := filepath.Glob(filepath.Join(root, "*", "*", "Casks", "*"))
	if err != nil {
		return err
	}
	if len(paths) != 1 || filepath.Base(paths[0]) != cask.Token+".json" {
		return errors.New("Homebrew cask uninstall recipe is ambiguous or executable")
	}
	bound, err := bindConfigDestination(paths[0])
	if err != nil || bound != paths[0] {
		return errors.Join(errors.New("Homebrew cask recipe was redirected"), err)
	}
	data, err := readDocument(paths[0])
	if err != nil {
		return err
	}
	var compact map[string]json.RawMessage
	if json.Unmarshal(data, &compact) != nil {
		return errors.New("invalid Homebrew cask installed metadata")
	}
	if len(compact) != 0 {
		return validateCommandCaskMetadata(data, cask, d.commandCaskBinary(cask), true)
	}
	data, err = readDocument(filepath.Join(root, "INSTALL_RECEIPT.json"))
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
		return errors.New("Homebrew cask receipt has an unverified source or executable uninstall hooks")
	}
	return validateCommandCaskArtifacts(receipt.Artifacts, cask, d.commandCaskBinary(cask))
}
