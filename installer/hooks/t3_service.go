package hooks

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/lgmr-dev/dotfiles/installer/catalog"
	"github.com/lgmr-dev/dotfiles/installer/engine"
	"github.com/lgmr-dev/dotfiles/installer/platform"
	"github.com/lgmr-dev/dotfiles/installer/state"
)

// T3Resource is the resource of the t3 command.
const T3Resource = "tool.t3"

const t3ServiceMark = T3Resource + ":service"

const t3ServiceRestart = "setup moves an older T3 Code background service to this release and restarts it, which stops its running agent turns"

// T3Service keeps the background service of T3 Code on the installed t3
// release. Provider is the provider of the t3 build. Home is the T3 folder of
// the account. Command is the stable path of the t3 command, and Release is
// the version of its reviewed pin. Query runs the read-only status command;
// nil uses a bounded query. Runner runs `t3 service install` under the
// pending mark "tool.t3:service".
type T3Service struct {
	engine.Provider
	Home    string
	Command string
	Release string
	Query   func(context.Context, platform.Command) ([]byte, error)
	Runner  platform.Runner
}

type t3ServiceObservation struct {
	Build      string
	Known      bool
	Service    string
	Unreadable bool
}

func (o t3ServiceObservation) token() string {
	data, err := json.Marshal(o)
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (p *T3Service) known() (bool, error) {
	_, err := os.Lstat(filepath.Join(p.Home, "runtime", "service-state.json"))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return true, err
}

func (p *T3Service) service(ctx context.Context) (string, error) {
	known, err := p.known()
	if !known || err != nil {
		return "", err
	}
	return p.status(ctx)
}

func (p *T3Service) status(ctx context.Context) (string, error) {
	query := p.Query
	if query == nil {
		query = func(ctx context.Context, c platform.Command) ([]byte, error) {
			return sentinelQueryRun(ctx, c, 2*time.Minute, true)
		}
	}
	output, err := query(ctx, platform.Command{Path: p.Command, Args: []string{"status", "--json", "--base-dir", p.Home}})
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
	if !status.Service.Installed || status.Service.OtherBaseDir != nil {
		return "", nil
	}
	if status.Service.InstalledVersion == nil {
		return "", errors.New("T3 reports an installed service without its release; run `t3 status`, then `t3 service install`")
	}
	return *status.Service.InstalledVersion, nil
}

func t3Older(a, b string) bool { return sentinelOlder("v"+a, "v"+b) }

// Inspect adds the background service to the inspection of the t3 build. It
// reads the service only when T3 wrote a service state and the build is the
// verified reviewed release, so that a check never runs changed bytes. A
// service on an older release, or one that setup cannot read, makes the
// result Unhealthy. A newer service is a note. With a service state, the
// review of each other change to t3 names the restart and sets Pending. For
// changed content, the text names the replacement that causes the restart.
// Apply moves the service only after such a review.
func (p *T3Service) Inspect(ctx context.Context, r catalog.Resource, want engine.Want, rec engine.Records) (engine.Finding, error) {
	f, err := p.Provider.Inspect(ctx, r, want, rec)
	if err != nil || !want.Present {
		return f, err
	}
	o := t3ServiceObservation{Build: f.Token}
	o.Known, err = p.known()
	switch {
	case err == nil && !o.Known:
	case f.Status == engine.Satisfied:
		if err == nil {
			o.Service, err = p.status(ctx)
		}
		switch {
		case err != nil:
			o.Unreadable = true
			f.Status, f.Reason = engine.Unhealthy, "setup could not read the T3 Code background service: "+err.Error()
		case o.Service != "" && t3Older(o.Service, p.Release):
			f.Status, f.Pending = engine.Unhealthy, true
			f.Reason = fmt.Sprintf("the T3 Code background service runs t3@%s, older than t3@%s; %s", o.Service, p.Release, t3ServiceRestart)
		case o.Service != "" && o.Service != p.Release:
			f.Notes = append(f.Notes, fmt.Sprintf("The T3 Code background service runs t3@%s, not t3@%s. Setup moves only an older service.", o.Service, p.Release))
		}
	case f.Status == engine.Changed:
		f.Pending = true
		f.Notes = append(f.Notes, "when you approve the replacement of this content, "+t3ServiceRestart)
	case f.Status == engine.Missing || f.Status == engine.Unhealthy || f.Status == engine.Outdated && want.Update:
		f.Pending = true
		f.Notes = append(f.Notes, t3ServiceRestart)
	}
	f.Token = o.token()
	return f, nil
}

func (p *T3Service) move(ctx context.Context, rec engine.Records) error {
	if err := rec.Update(func(s *state.State) error { s.Mark(t3ServiceMark); return nil }); err != nil {
		return err
	}
	clear := func() error { return rec.Update(func(s *state.State) error { s.Clear(t3ServiceMark); return nil }) }
	if _, err := p.Runner.Run(ctx, platform.Command{Path: p.Command, Args: []string{"service", "install", "--base-dir", p.Home}}); err != nil {
		if _, started := platform.ExitCode(err); !started {
			return errors.Join(fmt.Errorf("%w; run setup again to repeat the move", err), clear())
		}
		return fmt.Errorf("%w; run setup again, confirm that the command exited, and setup repeats the move", err)
	}
	service, err := p.service(ctx)
	if err != nil {
		return fmt.Errorf("setup could not read the service after the command: %w; run setup again and confirm that the command exited", err)
	}
	if service == "" {
		return errors.New("T3 reports no installed service after the command; run `t3 status`, then run setup again and confirm that the command exited")
	}
	if service == p.Release || t3Older(p.Release, service) {
		return clear()
	}
	if t3Older(service, p.Release) {
		return fmt.Errorf("T3 still reports the service on t3@%s. T3 queues the move when setup runs in a T3 Code session: wait until the service restarts, then run setup again and confirm that the command exited", service)
	}
	return fmt.Errorf("T3 reports the service on t3@%s, which setup cannot compare with t3@%s; run `t3 status`, then run setup again and confirm that the command exited", service, p.Release)
}

// Apply applies the t3 build. Then it moves a background service on an older
// release to the installed release with `t3 service install`, and reads the
// service again. The pending mark stays until that read gives the installed
// release. On Linux, T3 queues the move when setup runs in a T3 Code session,
// and the read then gives the earlier release. On Windows, T3 records the new
// release before the queued restart, so the read cannot show that queue.
// A service on the same or a newer release stays as it is. When the approved
// review did not name the restart, the service stays and Apply fails, so that
// the next review names it.
func (p *T3Service) Apply(ctx context.Context, r catalog.Resource, approved engine.Finding, rec engine.Records) error {
	if err := p.Provider.Apply(ctx, r, approved, rec); err != nil {
		return err
	}
	service, err := p.service(ctx)
	if err != nil {
		return fmt.Errorf("setup could not read the T3 Code background service: %w", err)
	}
	if service == "" || !t3Older(service, p.Release) {
		return nil
	}
	if !approved.Pending {
		return fmt.Errorf("the review did not name the restart of the T3 Code background service on t3@%s; run setup again to review its move to t3@%s", service, p.Release)
	}
	if err := p.move(ctx, rec); err != nil {
		return fmt.Errorf("the T3 Code background service did not move to t3@%s: %w", p.Release, err)
	}
	return nil
}
