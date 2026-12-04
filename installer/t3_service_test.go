package installer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"testing"
)

type t3ServiceFixture struct {
	t                 *testing.T
	command, home     string
	version           string
	queries, installs int
	fail              bool
}

func (f *t3ServiceFixture) install(version string) {
	f.t.Helper()
	writeConfigFixture(f.t, filepath.Join(f.home, "runtime", "service-state.json"), `{"protocol":4,"activeVersion":"`+version+`"}`)
	f.version = version
}

func (f *t3ServiceFixture) query(_ context.Context, command nativeCommand) ([]byte, error) {
	f.queries++
	if command.Program != f.command || !slices.Equal(command.Arguments, []string{"status", "--json", "--base-dir", f.home}) {
		f.t.Errorf("unexpected T3 query %v", command)
	}
	installed, version := f.version != "", "null"
	if installed {
		version = strconv.Quote(f.version)
	}
	return fmt.Appendf(nil, `{"service":{"supported":true,"installed":%t,"installedVersion":%s,"otherBaseDir":null},"connect":null,"lan":{"enabled":false,"inheritedDefault":false,"hostOverride":null}}`, installed, version), nil
}

func (f *t3ServiceFixture) run(_ context.Context, command nativeCommand) ([]byte, error) {
	if command.Program != f.command || !slices.Equal(command.Arguments, []string{"service", "install", "--base-dir", f.home}) {
		f.t.Errorf("unexpected T3 command %v", command)
	}
	if f.fail {
		return nil, errors.New("t3 service install failed")
	}
	cli, err := os.ReadFile(command.Program)
	if err != nil {
		return nil, err
	}
	f.install(string(cli))
	f.installs++
	return []byte("Service updated · t3@" + f.version + "\n"), nil
}

func t3ServiceController(t *testing.T, version string) (Controller, *ArchiveDriver, *t3ServiceFixture) {
	t.Helper()
	home, err := resolveConfigPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	catalog := &Catalog{Schema: 1, Resources: []Resource{{ID: "t3-code", Name: "T3 Code server", Capability: true, Requires: []string{"tool.t3"}}, {ID: "tool.t3", Name: "T3 Code", Action: "archive"}}}
	if err := catalog.Validate(); err != nil {
		t.Fatal(err)
	}
	d := &ArchiveDriver{Directory: filepath.Join(home, "packages"), Pins: map[string]ArchivePin{}, T3Home: filepath.Join(home, ".t3")}
	setT3Pin(t, d, version)
	service := &t3ServiceFixture{t: t, home: d.T3Home}
	d.Query, d.Run = service.query, service.run
	if service.command, err = d.CommandPath("tool.t3", "t3"); err != nil {
		t.Fatal(err)
	}
	return Controller{Catalog: catalog, Context: Context{OS: runtime.GOOS, Arch: runtime.GOARCH}, Source: "t3-fixture", Home: home, StatePath: filepath.Join(home, "state", "state.json"), Driver: d}, d, service
}

func setT3Pin(t *testing.T, d *ArchiveDriver, version string) {
	t.Helper()
	pin, client, _ := archivePinFor(t, archiveTar(t, []archiveFixtureEntry{{Name: "t3", Text: version, Mode: 0755}}), "tar.gz")
	pin.Version, pin.Commands = version, map[string]string{"t3": "t3"}
	d.Pins["tool.t3"], d.Client = pin, client
}

func TestT3UpdateMovesAnOlderBackgroundServiceToTheInstalledRelease(t *testing.T) {
	for name, test := range map[string]struct {
		service, pin, want string
		installs           int
		fail               bool
	}{
		"no service":               {"", "0.1.13", "", 0, false},
		"older service, same pin":  {"0.1.10", "0.1.11", "0.1.11", 1, false},
		"older service, newer pin": {"0.1.11", "0.1.13", "0.1.13", 1, false},
		"same release":             {"0.1.13", "0.1.13", "0.1.13", 0, false},
		"newer service":            {"0.1.14", "0.1.13", "0.1.14", 0, false},
		"failed service install":   {"0.1.10", "0.1.13", "0.1.13", 1, true},
	} {
		t.Run(name, func(t *testing.T) {
			c, d, service := t3ServiceController(t, "0.1.11")
			dispatchApproved(t, c, Request{Schema: 1, Mode: "apply", Selected: []string{"t3-code"}})
			if test.service != "" {
				service.install(test.service)
			}
			setT3Pin(t, d, test.pin)
			service.fail = test.fail
			if test.fail {
				update := Request{Schema: 1, Mode: "update"}
				preview, err := c.Dispatch(context.Background(), update)
				if err != nil {
					t.Fatal(err)
				}
				update.ExpectedPlan = preview.Plan.ID
				result, err := c.Dispatch(context.Background(), update)
				state, stateErr := LoadState(c.StatePath, c.Home)
				if err != nil || stateErr != nil || result.Status != "needs-action" || state.Receipts["tool.t3"].Status != "needs-action" {
					t.Fatal("failed service install did not ask for action", result, err, stateErr)
				}
				if command, err := os.ReadFile(service.command); err != nil || string(command) != test.pin {
					t.Fatal("failed service install withheld the new t3", string(command), err)
				}
				service.fail = false
				if state.Transaction == nil {
					t.Fatal("failed service install left no operation to resume")
				}
				dispatchApproved(t, c, Request{Schema: 1, Mode: state.Transaction.Plan.Mode, Retry: true})
			} else {
				dispatchApproved(t, c, Request{Schema: 1, Mode: "update"})
				check, err := c.Dispatch(context.Background(), Request{Schema: 1, Mode: "check"})
				if err != nil || check.Status != "ready" {
					t.Fatal("check after update", check, err)
				}
			}
			if service.version != test.want || service.installs != test.installs {
				t.Fatalf("service runs t3@%q after %d installs, want t3@%q after %d", service.version, service.installs, test.want, test.installs)
			}
			if test.service == "" && service.queries != 0 {
				t.Fatal("setup ran t3 although no background service was ever installed")
			}
		})
	}
}
