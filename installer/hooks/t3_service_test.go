package hooks_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/lgmr-dev/dotfiles/installer/catalog"
	"github.com/lgmr-dev/dotfiles/installer/engine"
	"github.com/lgmr-dev/dotfiles/installer/hooks"
	"github.com/lgmr-dev/dotfiles/installer/platform"
)

const t3ServiceMark = "tool.t3:service"

type t3Build struct {
	command string
	pin     string
	changed bool
}

func (b *t3Build) Inspect(context.Context, catalog.Resource, engine.Want, engine.Records) (engine.Finding, error) {
	installed, err := os.ReadFile(b.command)
	f := engine.Finding{Status: engine.Satisfied, Version: string(installed), Token: string(installed)}
	switch {
	case err != nil:
		f.Status = engine.Missing
	case b.changed:
		f.Status = engine.Changed
	case f.Version != b.pin:
		f.Status = engine.Outdated
	}
	return f, nil
}

func (b *t3Build) Apply(context.Context, catalog.Resource, engine.Finding, engine.Records) error {
	return os.WriteFile(b.command, []byte(b.pin), 0755)
}

func (b *t3Build) Remove(context.Context, catalog.Resource, engine.Finding, engine.Records) error {
	return os.Remove(b.command)
}

type t3ServiceFixture struct {
	t                 *testing.T
	env               *sentinelEnv
	build             *t3Build
	home              string
	version           string
	queries, installs int
	fail              error
	queued            bool
	reports           string
}

func (f *t3ServiceFixture) install(version string) {
	f.t.Helper()
	sentinelWrite(f.t, filepath.Join(f.home, "runtime", "service-state.json"), `{"protocol":4,"activeVersion":"`+version+`"}`, 0600)
	f.version = version
}

func (f *t3ServiceFixture) query(_ context.Context, c platform.Command) ([]byte, error) {
	f.queries++
	if c.Path != f.build.command || !slices.Equal(c.Args, []string{"status", "--json", "--base-dir", f.home}) {
		f.t.Errorf("unexpected T3 query %v", c)
	}
	installed, version := f.version != "", "null"
	if installed {
		version = strconv.Quote(f.version)
	}
	return fmt.Appendf(nil, `{"service":{"supported":true,"installed":%t,"installedVersion":%s,"otherBaseDir":null},"connect":null}`, installed, version), nil
}

func (f *t3ServiceFixture) Run(_ context.Context, c platform.Command) ([]byte, error) {
	if c.Path != f.build.command || !slices.Equal(c.Args, []string{"service", "install", "--base-dir", f.home}) {
		f.t.Errorf("unexpected T3 command %v", c)
	}
	if !slices.Contains(f.env.State().Pending, t3ServiceMark) {
		f.t.Error("t3 service install started without its pending mark")
	}
	f.installs++
	if f.fail != nil || f.queued {
		return nil, f.fail
	}
	if f.reports != "" {
		f.install(f.reports)
		return nil, nil
	}
	f.install(sentinelRead(f.t, c.Path))
	return nil, nil
}

func newT3ServiceFixture(t *testing.T, installed string) (*hooks.T3Service, *t3ServiceFixture) {
	t.Helper()
	e := newSentinelEnv(t)
	f := &t3ServiceFixture{t: t, env: e, home: filepath.Join(e.home, ".t3"), build: &t3Build{command: filepath.Join(e.home, "t3"), pin: installed}}
	sentinelWrite(t, f.build.command, installed, 0755)
	return &hooks.T3Service{Provider: f.build, Home: f.home, Command: f.build.command, Release: installed, Query: f.query, Runner: f}, f
}

func (f *t3ServiceFixture) inspect(p *hooks.T3Service, update bool) engine.Finding {
	f.t.Helper()
	finding, err := p.Inspect(context.Background(), catalog.Resource{ID: hooks.T3Resource}, engine.Want{Present: true, Update: update}, f.env)
	if err != nil {
		f.t.Fatal(err)
	}
	return finding
}

func TestT3ApplyMovesAnOlderBackgroundServiceToTheInstalledRelease(t *testing.T) {
	exited := 1
	for name, test := range map[string]struct {
		service, pin, want string
		installs           int
		fail               error
		queued, marked     bool
	}{
		"no service":               {"", "0.1.13", "", 0, nil, false, false},
		"older service, same pin":  {"0.1.10", "0.1.11", "0.1.11", 1, nil, false, false},
		"older service, newer pin": {"0.1.11", "0.1.13", "0.1.13", 1, nil, false, false},
		"same release":             {"0.1.13", "0.1.13", "0.1.13", 0, nil, false, false},
		"newer service":            {"0.1.14", "0.1.13", "0.1.14", 0, nil, false, false},
		"service install fails":    {"0.1.10", "0.1.13", "0.1.13", 2, &platform.CommandError{Message: "t3 failed", ExitCode: &exited}, false, true},
		"service install no start": {"0.1.10", "0.1.13", "0.1.13", 2, errors.New("t3 did not start"), false, false},
		"T3 queues the move":       {"0.1.10", "0.1.13", "0.1.13", 2, nil, true, true},
	} {
		t.Run(name, func(t *testing.T) {
			p, f := newT3ServiceFixture(t, "0.1.11")
			if test.service != "" {
				f.install(test.service)
			}
			f.build.pin, p.Release, f.fail, f.queued = test.pin, test.pin, test.fail, test.queued
			stops := test.fail != nil || test.queued
			review := f.inspect(p, true)
			if review.Status == engine.Satisfied || review.Pending != (test.service != "") {
				t.Fatalf("the review of t3@%s over a service on t3@%q is %+v", test.pin, test.service, review)
			}
			if err := p.Apply(context.Background(), catalog.Resource{ID: hooks.T3Resource}, review, f.env); (err != nil) != stops {
				t.Fatal("apply", err)
			}
			if stops {
				if sentinelRead(t, f.build.command) != test.pin {
					t.Fatal("a failed service install withheld the new t3")
				}
				if marked := slices.Contains(f.env.State().Pending, t3ServiceMark); marked != test.marked {
					t.Fatalf("pending mark after the failed service install: %t, want %t", marked, test.marked)
				}
				again := f.inspect(p, true)
				if again.Status != engine.Unhealthy || !again.Pending {
					t.Fatal("a service on an older release passed the check", again)
				}
				f.fail, f.queued = nil, false
				if err := p.Apply(context.Background(), catalog.Resource{ID: hooks.T3Resource}, again, f.env); err != nil {
					t.Fatal("second apply", err)
				}
			}
			if after := f.inspect(p, true); after.Status != engine.Satisfied || len(f.env.State().Pending) != 0 {
				t.Fatal("check after apply", after, f.env.State().Pending)
			}
			if f.version != test.want || f.installs != test.installs {
				t.Fatalf("service runs t3@%q after %d installs, want t3@%q after %d", f.version, f.installs, test.want, test.installs)
			}
			if test.service == "" && f.queries != 0 {
				t.Fatal("setup ran t3 although no background service was ever installed")
			}
		})
	}
}

func TestT3CheckReportsAServiceThatItCannotRead(t *testing.T) {
	p, f := newT3ServiceFixture(t, "0.1.13")
	f.install("0.1.13")
	p.Query = func(context.Context, platform.Command) ([]byte, error) { return nil, errors.New("t3 status failed") }
	if finding := f.inspect(p, false); finding.Status != engine.Unhealthy {
		t.Fatal("a service that setup cannot read passed the check", finding)
	}
	p.Query = func(context.Context, platform.Command) ([]byte, error) {
		return []byte(`{"service":{"installed":true,"installedVersion":null,"otherBaseDir":null}}`), nil
	}
	if finding := f.inspect(p, false); finding.Status != engine.Unhealthy {
		t.Fatal("an installed service without a release passed the check", finding)
	}
}

func TestT3ApplyKeepsAServiceWhoseRestartTheReviewDidNotName(t *testing.T) {
	p, f := newT3ServiceFixture(t, "0.1.11")
	f.build.pin, p.Release = "0.1.13", "0.1.13"
	review := f.inspect(p, true)
	f.install("0.1.11")
	if kept := f.inspect(p, false); kept.Pending || review.Pending {
		t.Fatal("a review without a restart names one", review, kept)
	}
	if err := p.Apply(context.Background(), catalog.Resource{ID: hooks.T3Resource}, review, f.env); err == nil || f.installs != 0 || f.version != "0.1.11" {
		t.Fatalf("apply restarted a service that the review did not name: %v, %d installs, t3@%s", err, f.installs, f.version)
	}
	f.build.changed = true
	if replacement := f.inspect(p, false); !replacement.Pending {
		t.Fatal("the review of a replaced build does not name the restart", replacement)
	}
	f.build.changed = false
	if err := p.Apply(context.Background(), catalog.Resource{ID: hooks.T3Resource}, f.inspect(p, false), f.env); err != nil || f.version != "0.1.13" {
		t.Fatalf("the reviewed move left the service on t3@%s: %v", f.version, err)
	}
}

func TestT3ApplyKeepsTheMarkUntilT3ReportsTheInstalledOrANewerRelease(t *testing.T) {
	for reports, marked := range map[string]bool{"0.1.13-nightly.20261125.5245": true, "0.1.12": true, "0.1.14": false} {
		p, f := newT3ServiceFixture(t, "0.1.13")
		f.install("0.1.10")
		f.reports = reports
		err := p.Apply(context.Background(), catalog.Resource{ID: hooks.T3Resource}, f.inspect(p, false), f.env)
		if got := slices.Contains(f.env.State().Pending, t3ServiceMark); got != marked || (err != nil) != marked {
			t.Fatalf("T3 reports t3@%s after the move to t3@0.1.13: mark %t, want %t, error %v", reports, got, marked, err)
		}
	}
}
