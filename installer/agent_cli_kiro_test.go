package installer

import (
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestKiroCLIIsAPinnedMacAndLinuxSelection(t *testing.T) {
	catalog, err := DefaultCatalog()
	if err != nil {
		t.Fatal(err)
	}
	version := ""
	for _, target := range []Context{{OS: "darwin", Arch: "arm64"}, linux, {OS: "linux", Arch: "arm64"}, {OS: "windows", Arch: "amd64"}} {
		t.Run(target.OS+"/"+target.Arch, func(t *testing.T) {
			offered := slices.ContainsFunc(catalog.Capabilities(target), func(r Resource) bool { return r.ID == "kiro-cli" })
			pins, err := DefaultArchivePins(NativePlatform{Context: target, Libc: "glibc"})
			if err != nil {
				t.Fatal(err)
			}
			pin, pinned := pins["tool.kiro"]
			if target.OS == "windows" {
				if offered || pinned {
					t.Fatal("Kiro CLI is offered on Windows", offered, pinned)
				}
				return
			}
			if !offered || !pinned {
				t.Fatal("Kiro CLI is missing from a supported target", offered, pinned)
			}
			closure, err := catalog.Closure([]string{"kiro-cli"}, target)
			if err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{"tool.kiro", kiroSettingsResource, "tool.git", "integration.shells"} {
				if !slices.Contains(closure, id) {
					t.Fatal("Kiro CLI lacks its pinned command, update switch or prerequisite", closure, id)
				}
			}
			for _, id := range closure {
				resource, _ := catalog.Resource(id)
				if resource.Capability && id != "kiro-cli" || slices.Contains([]string{"tool.node", "tool.fd", "tool.rg"}, id) {
					t.Fatal("Kiro CLI selected an unrelated capability or runtime", closure, id)
				}
			}
			if setting, _ := catalog.Resource(kiroSettingsResource); setting.Action != "profile" || !slices.Equal(setting.Requires, []string{"tool.kiro"}) || setting.Shared || setting.Scope != "user" {
				t.Fatal("the update switch must be a user-scoped field owned only with Kiro CLI", setting)
			}
			if version != "" && pin.Version != version {
				t.Fatal("Kiro CLI targets disagree on the reviewed release", version, pin.Version)
			}
			version = pin.Version
			u, err := url.Parse(pin.URL)
			if err != nil || u.Host != "prod.download.cli.kiro.dev" || !strings.HasPrefix(u.Path, "/stable/"+version+"/") {
				t.Fatal("Kiro CLI must use the vendor's fixed-version stable download", pin.URL, err)
			}
			if !maps.Equal(pin.Commands, map[string]string{"kiro-cli": "bin/kiro-cli"}) || !slices.Equal(pin.BinDirs, []string{"bin"}) ||
				pin.StripComponents != 1 || !slices.Contains(pin.RequiredFiles, "BUILD-INFO") {
				t.Fatal("Kiro CLI must expose only its single vendor command", pin)
			}
			if target.OS == "darwin" {
				if pin.Format != "tar.gz" || pin.AppBundle != "" || path.Base(u.Path) != "kirocli-universal-darwin.tar.gz" {
					t.Fatal("macOS Kiro CLI must use the universal standalone archive", pin)
				}
				return
			}
			arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[target.Arch]
			if pin.Format != "zip" || pin.Libc != "glibc" || path.Base(u.Path) != "kirocli-"+arch+"-linux.zip" {
				t.Fatal("Linux Kiro CLI must use the glibc archive", pin)
			}
		})
	}
	for _, libc := range []string{"", "musl"} {
		pins, err := DefaultArchivePins(NativePlatform{Context: linux, Libc: libc})
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := pins["tool.kiro"]; ok {
			t.Fatal("Kiro CLI glibc archive selected without observed glibc", libc)
		}
	}
}

func TestKiroCLIBindsSettingsToKiroHome(t *testing.T) {
	platform := nativePlatform(t)
	if platform.OS == "windows" {
		t.Skip("Kiro CLI is offered on macOS and Linux")
	}
	repository, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	home, err := resolveConfigPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(home, "profiles", "work kiro")
	platform.Sentinel = SentinelLocations{KiroHome: work}
	folders := ConfigFolders{Home: home, Config: filepath.Join(home, ".config"), Zsh: home}
	c, err := NewNativeController(repository, "kiro-home", filepath.Join(home, "state"), platform, folders)
	if err != nil {
		t.Fatal(err)
	}
	closure, err := c.Catalog.Closure([]string{"kiro-cli"}, platform.Context)
	if err != nil {
		t.Fatal(err)
	}
	bound, err := c.Driver.(*NativeDriver).ForSelection(closure, State{})
	if err != nil {
		t.Fatal(err)
	}
	driver := bound.(*NativeDriver)
	if settings := driver.Profiles.Targets[kiroSettingsResource]; len(settings) != 1 || settings[0].Path != filepath.Join(work, "settings", "cli.json") {
		t.Fatal("Kiro CLI settings ignore KIRO_HOME", settings)
	}
	if _, err := os.Lstat(work); !os.IsNotExist(err) {
		t.Fatal("binding created KIRO_HOME", err)
	}
}
