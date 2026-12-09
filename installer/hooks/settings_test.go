package hooks_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/lgmr-dev/dotfiles/installer/engine"
	"github.com/lgmr-dev/dotfiles/installer/targets"
)

const (
	vscodeID  = "integration.vscode-managed"
	kiroID    = "integration.kiro"
	t3ID      = "integration.t3-code"
	t3ThemeID = "integration.t3-code-theme"
)

func settingsJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	var values map[string]any
	if err := json.Unmarshal([]byte(profileReadFile(t, path)), &values); err != nil {
		t.Fatal(err)
	}
	return values
}

func settingsChanged(t *testing.T, e *profileEnv, id string) {
	t.Helper()
	if finding := e.inspect(id, true); finding.Status != engine.Changed || len(finding.Preserved) == 0 {
		t.Fatalf("a personal value did not need an approval: %+v", finding)
	}
	if err := e.apply(id, false); !errors.Is(err, targets.ErrChanged) {
		t.Fatal("setup replaced a personal value without approval", err)
	}
}

func TestVSCodeSettingsUseIndependentlyObservedFolders(t *testing.T) {
	for system, want := range map[string][]string{
		"darwin":  {"Library", "Application Support", "Code", "User", "settings.json"},
		"linux":   {".config", "Code", "User", "settings.json"},
		"windows": {"roaming", "Code", "User", "settings.json"},
	} {
		e := newProfileEnv(t, system)
		units := e.units(vscodeID)
		fields := []string{}
		for _, unit := range units {
			if unit.Path != filepath.Join(append([]string{e.home}, want...)...) || unit.Kind != "field" {
				t.Fatal(system, unit.Path, unit.Kind)
			}
			fields = append(fields, unit.Slot)
		}
		expected := []string{"workbench.colorTheme", "workbench.preferredDarkColorTheme", "workbench.preferredLightColorTheme", "window.autoDetectColorScheme", "editor.fontFamily", "terminal.integrated.fontFamily"}
		if !slices.Equal(fields, expected) {
			t.Fatal(system, "managed VS Code fields", fields)
		}
	}
}

func TestVSCodeJSONCSettingsLifecyclePreservesPersonalCommentsAndFields(t *testing.T) {
	for _, prior := range []string{"", `"workbench.colorTheme" : "personal", /* after theme */`} {
		t.Run(prior, func(t *testing.T) {
			e := newProfileEnv(t, "linux")
			path := e.units(vscodeID)[0].Path
			original := "\xef\xbb\xbf// personal header\r\n{\r\n" + prior + "\r\n" +
				`"url":"https://example.org/a/*b*/", // inline` + "\r\n" +
				`"nested":{"workbench.colorTheme":"keep",},"huge":9007199254740993,` + "\r\n}\r\n"
			profileWrite(t, path, original)
			if err := os.Chmod(path, 0640); err != nil {
				t.Fatal(err)
			}
			if prior != "" {
				settingsChanged(t, e, vscodeID)
			}
			e.mustApply(vscodeID, prior != "")
			data := profileReadFile(t, path)
			if !strings.Contains(data, `"workbench.colorTheme":"Rosé Pine"`) && !strings.Contains(data, `"workbench.colorTheme" : "Rosé Pine"`) {
				t.Fatal("desired settings missing", data)
			}
			profileWrite(t, path, strings.Replace(data, "9007199254740993", "9007199254740995", 1))
			if finding := e.inspect(vscodeID, true); finding.Status != engine.Satisfied {
				t.Fatalf("a personal edit outside the managed fields changed the ownership: %+v", finding)
			}
			e.mustRemove(vscodeID, false)
			want := strings.Replace(original, "9007199254740993", "9007199254740995", 1)
			if got := profileReadFile(t, path); got != want {
				t.Fatalf("personal JSONC changed: got %q, want %q", got, want)
			}
			if info, err := os.Lstat(path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0640 {
				t.Fatal("the mode of the settings file changed", info, err)
			}
		})
	}
}

func TestVSCodeJSONCRemovalPreservesAddedComment(t *testing.T) {
	for _, comment := range []string{"", "// personal note\n"} {
		e := newProfileEnv(t, "linux")
		path := e.units(vscodeID)[0].Path
		e.mustApply(vscodeID, false)
		profileWrite(t, path, comment+profileReadFile(t, path))
		e.mustRemove(vscodeID, false)
		data, err := os.ReadFile(path)
		if comment == "" && !os.IsNotExist(err) || comment != "" && (err != nil || !strings.Contains(string(data), comment)) {
			t.Fatal("removal lost comment or left a newly empty document", string(data), err)
		}
		if comment == "" {
			if _, err := os.Lstat(filepath.Join(e.home, ".config")); !os.IsNotExist(err) {
				t.Fatal("removal left the folders that setup created", err)
			}
		}
	}
}

func TestEarlierUpdateBlockersGoBackToThePersonalValue(t *testing.T) {
	for _, blocker := range []struct {
		id, path, slot, value string
	}{
		{vscodeID, filepath.Join(".config", "Code", "User", "settings.json"), "update.mode", `"none"`},
		{t3ID, filepath.Join(".t3", "userdata", "settings.json"), "enableProviderUpdateChecks", "false"},
		{kiroID, filepath.Join(".kiro", "settings", "cli.json"), "app.disableAutoupdates", "true"},
	} {
		for _, original := range []string{"", "{\"" + blocker.slot + "\":\"personal\",\"other\":1}\n"} {
			t.Run(blocker.slot+"/"+fmt.Sprint(original != ""), func(t *testing.T) {
				e := newProfileEnv(t, "linux")
				path := filepath.Join(e.home, blocker.path)
				if original != "" {
					profileWrite(t, path, original)
				}
				choice := targets.Preserve
				if original != "" {
					choice = targets.Replace
				}
				earlier := targets.Desired{Key: targets.Key(path, blocker.slot), Resource: blocker.id, Kind: "field", Path: path, Slot: blocker.slot, Content: []byte(blocker.value)}
				if err := e.p.Writer.Converge(t.Context(), earlier, e, choice); err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(profileReadFile(t, path), blocker.value) {
					t.Fatal("the fixture did not write the field of the earlier release")
				}
				if blocker.id == t3ID {
					e.mustApply(t3ThemeID, false)
				}
				e.mustApply(blocker.id, false)
				if _, recorded := e.State().Targets[earlier.Key]; recorded {
					t.Fatal("setup still owns the field", blocker.slot)
				}
				data, err := os.ReadFile(path)
				values := map[string]any{}
				if err == nil {
					values = settingsJSON(t, path)
				}
				value, has := values[blocker.slot]
				if original == "" && has || original != "" && value != "personal" {
					t.Fatal("the field did not go back to the personal value", string(data), err)
				}
				e.mustRemove(blocker.id, false)
				if blocker.id == t3ID {
					e.mustRemove(t3ThemeID, false)
				}
				data, err = os.ReadFile(path)
				if original == "" && !errors.Is(err, os.ErrNotExist) || original != "" && string(data) != original {
					t.Fatalf("removal did not restore the exact bytes: %q, want %q (%v)", data, original, err)
				}
			})
		}
	}
}

func TestT3SettingsOwnTheirFieldsAndWriteARealThemeFile(t *testing.T) {
	for name, original := range map[string]string{
		"absent":   "",
		"personal": "{\n  \"favorites\": [\n    {\n      \"provider\": \"codex\",\n      \"model\": \"personal\"\n    }\n  ],\n  \"projectSettingsFolded\": true\n}\n",
	} {
		t.Run(name, func(t *testing.T) {
			e := newProfileEnv(t, "linux")
			settings := filepath.Join(e.home, ".t3", "userdata", "settings.json")
			theme := filepath.Join(e.home, ".t3", "userdata", "themes", "rose-pine-moon.json")
			if original != "" {
				profileWrite(t, settings, original)
			}
			e.mustApply(t3ThemeID, false)
			e.mustApply(t3ID, false)
			values := settingsJSON(t, settings)
			if values["defaultTheme"] != "rose-pine-moon" || values["pullRequestMergeMethod"] != "squash" || !reflect.DeepEqual(values["storageCleanup"], map[string]any{"worktreeOnMerge": true, "worktreeOnDelete": true}) {
				t.Fatal("T3 settings were not applied", values)
			}
			if original != "" && values["projectSettingsFolded"] != true {
				t.Fatal("personal T3 settings changed", values)
			}
			if info, err := os.Lstat(theme); err != nil || !info.Mode().IsRegular() {
				t.Fatal("T3 ignores a theme that is not a regular file", info, err)
			}
			if got := settingsJSON(t, theme); got["name"] != "Rosé Pine Moon" || len(got) != 4 {
				t.Fatal("the T3 theme file is wrong", got)
			}
			profileWrite(t, settings, `{
	"storageCleanup": {
		"worktreeOnMerge": true,
		"worktreeOnDelete": true
	},
	"projectSettingsFolded": true,
	"sidebarAutoSettleAfterDays": null,
	"idleCompaction": "onReturn",
	"autoResumeLimitedThreads": true,
	"sidebarAutoSettleOnMerge": false,
	"defaultThreadEnvMode": "worktree",
	"branchNamingMode": "semantic",
	"removeAgentCreditsOnMerge": true,
	"pullRequestMergeMethod": "squash",
	"defaultTheme": "rose-pine-moon"
}`)
			if finding := e.inspect(t3ID, true); finding.Status != engine.Satisfied {
				t.Fatalf("a T3 rewrite of its settings invalidated ownership: %+v", finding)
			}
			e.mustRemove(t3ID, false)
			e.mustRemove(t3ThemeID, false)
			if _, err := os.Lstat(theme); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("removal left the T3 theme file", err)
			}
			if values := settingsJSON(t, settings); !reflect.DeepEqual(values, map[string]any{"projectSettingsFolded": true}) {
				t.Fatal("removal kept an owned field or lost a personal one", values)
			}
		})
	}
}

func TestT3SettingsRequireApprovalOfAPersonalChoice(t *testing.T) {
	e := newProfileEnv(t, "linux")
	settings := filepath.Join(e.home, ".t3", "userdata", "settings.json")
	original := "{\n  \"pullRequestMergeMethod\": \"merge\",\n  \"defaultThreadEnvMode\": \"local\"\n}\n"
	profileWrite(t, settings, original)
	e.mustApply(t3ThemeID, false)
	settingsChanged(t, e, t3ID)
	e.mustApply(t3ID, true)
	if values := settingsJSON(t, settings); values["pullRequestMergeMethod"] != "squash" || values["defaultThreadEnvMode"] != "worktree" {
		t.Fatal("approved T3 settings kept the personal choice", values)
	}
	e.mustRemove(t3ID, false)
	e.mustRemove(t3ThemeID, false)
	if got := profileReadFile(t, settings); got != original {
		t.Fatalf("removal did not restore the personal choice: %q", got)
	}
	if _, err := os.Lstat(filepath.Join(e.home, ".t3", "userdata", "themes")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("removal left the themes folder that setup created", err)
	}
}

func TestSettingsLockStopsAWriteWhileTheApplicationHoldsIt(t *testing.T) {
	e := newProfileEnv(t, "linux")
	path := e.units(t3ID)[0].Path
	original := "{\"chat.defaultModel\":\"personal\"}\n"
	profileWrite(t, path, original)
	if err := os.Mkdir(path+".lock", 0700); err != nil {
		t.Fatal(err)
	}
	for _, remove := range []bool{false, true} {
		var err error
		if remove {
			err = e.p.Remove(t.Context(), e.resource(t3ID), engine.Finding{}, e)
		} else {
			err = e.apply(t3ID, false)
		}
		if (err == nil) != remove {
			t.Fatal("the settings lock of the application did not stop the write", remove, err)
		}
	}
	if got := profileReadFile(t, path); got != original {
		t.Fatal("setup wrote while the application held its lock", got)
	}
	if err := os.Remove(path + ".lock"); err != nil {
		t.Fatal(err)
	}
	e.mustApply(t3ID, false)
	e.mustRemove(t3ID, false)
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 || profileReadFile(t, path) != original {
		t.Fatal("setup left a lock or changed the personal settings", entries, err)
	}
}

func TestSettingsLockKeepsAnEntryThatSetupDidNotMake(t *testing.T) {
	e := newProfileEnv(t, "linux")
	path := e.units(t3ID)[0].Path
	profileWrite(t, path, "{}\n")
	stage := path + ".dotfiles-lock"
	profileWrite(t, stage, "personal\n")
	err := e.apply(t3ID, false)
	if err == nil || !strings.Contains(err.Error(), stage) {
		t.Fatal("setup did not stop at an entry that it did not make", err)
	}
	if got := profileReadFile(t, stage); got != "personal\n" {
		t.Fatal("setup changed an entry that it did not make", got)
	}
}

func TestSettingsLockCleansItsOwnInterruptedLock(t *testing.T) {
	e := newProfileEnv(t, "linux")
	path := e.units(t3ID)[0].Path
	profileWrite(t, path, "{}\n")
	stage := path + ".dotfiles-lock"
	if err := os.Mkdir(stage, 0700); err != nil {
		t.Fatal(err)
	}
	marker, err := json.Marshal(struct{ Directory, Target string }{e.p.StateDir, path})
	if err != nil {
		t.Fatal(err)
	}
	profileWrite(t, filepath.Join(stage, ".dotfiles-owner.json"), string(marker))
	e.mustApply(t3ID, false)
	if _, err := os.Lstat(stage); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("setup did not clean its own interrupted lock", err)
	}
	if _, err := os.Lstat(path + ".lock"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("setup left its lock", err)
	}
}
