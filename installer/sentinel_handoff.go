package installer

import (
	"errors"
	"slices"
)

const sentinelEarlierRules = "integration.sentinel"

var sentinelEarlierSkills = []string{"skills.sentinel-agents", "skills.sentinel-claude", "skills.sentinel-kiro", "skills.sentinel-copilot"}

func (d *SentinelDriver) observeEarlier(r Resource, receipt Receipt) (Observation, error) {
	o := Observation{Provider: "sentinel-handoff", Identity: r.ID, Scope: "user"}
	if receipt.Ownership == "" || receipt.Ownership == "reused" {
		return o, nil
	}
	record, err := d.readRecord()
	switch {
	case err != nil:
		o.Pending = err.Error()
		return o, nil
	case record != nil && record.Complete:
		return o, nil
	}
	step := "This installer no longer hands the Sentinel files that dotfiles 1.0 copied to the Sentinel installer, and the Sentinel step of " + supportFloor + " stopped working when the Sentinel history was rewritten. Open an issue at https://github.com/lgmr-dev/dotfiles/issues before you change this machine"
	if !slices.Contains(d.Selected, sentinelResource) {
		o.Pending = step + "."
		return o, nil
	}
	return o, errors.New(step)
}
