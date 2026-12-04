package installer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const t3Resource = "tool.t3"

func (d *ArchiveDriver) t3Service(ctx context.Context) (string, error) {
	if _, err := os.Lstat(filepath.Join(d.T3Home, "runtime", "service-state.json")); errors.Is(err, os.ErrNotExist) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	command, err := d.CommandPath(t3Resource, "t3")
	if err != nil {
		return "", err
	}
	output, err := d.Query(ctx, nativeCommand{Program: command, Arguments: []string{"status", "--json", "--base-dir", d.T3Home}})
	if err != nil {
		return "", err
	}
	var status struct {
		Service struct {
			Installed        bool    `json:"installed"`
			InstalledVersion *string `json:"installedVersion"`
			OtherBaseDir     *string `json:"otherBaseDir"`
		} `json:"service"`
	}
	if err := json.Unmarshal(output, &status); err != nil {
		return "", fmt.Errorf("t3 status --json: %w", err)
	}
	if !status.Service.Installed || status.Service.OtherBaseDir != nil || status.Service.InstalledVersion == nil {
		return "", nil
	}
	return *status.Service.InstalledVersion, nil
}

func t3Older(a, b string) bool { return sentinelOlder("v"+a, "v"+b) }

func (d *ArchiveDriver) observeT3Service(ctx context.Context, o *Observation) {
	release := d.Pins[t3Resource].Version
	service, err := d.t3Service(ctx)
	switch {
	case err != nil:
		o.Healthy, o.HealthIssue = false, "setup could not read the T3 Code background service: "+err.Error()
	case service != "" && t3Older(service, release):
		o.Healthy, o.HealthIssue = false, fmt.Sprintf("the T3 Code background service runs t3@%s, older than t3@%s", service, release)
	case service != "" && service != release:
		o.Notes = append(o.Notes, fmt.Sprintf("The T3 Code background service runs t3@%s, not t3@%s. Setup moves only an older service.", service, release))
	}
}

func (d *ArchiveDriver) syncT3Service(ctx context.Context, after Observation) Observation {
	service, err := d.t3Service(ctx)
	if err == nil && service != "" && t3Older(service, after.Version) {
		var command string
		command, err = d.CommandPath(t3Resource, "t3")
		if err == nil {
			_, err = d.Run(ctx, nativeCommand{Program: command, Arguments: []string{"service", "install", "--base-dir", d.T3Home}})
		}
		if err == nil {
			service, err = d.t3Service(ctx)
		}
		if err == nil && service != after.Version {
			err = fmt.Errorf("it still runs t3@%s", service)
		}
	}
	if err != nil {
		after.Pending = fmt.Sprintf("the T3 Code background service did not move to t3@%s: %v; choose Resume interrupted operation to try again", after.Version, err)
	}
	return after
}
