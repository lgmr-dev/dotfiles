package installer

import (
	"net/url"
	"regexp"
	"slices"
	"testing"
)

func TestCopilotCLIIsAPinnedStableSelectionOnEveryTarget(t *testing.T) {
	catalog, err := DefaultCatalog()
	if err != nil {
		t.Fatal(err)
	}
	stable := regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	version := ""
	for target, asset := range map[Context]string{
		{OS: "darwin", Arch: "arm64"}:  "copilot-darwin-arm64.tar.gz",
		linux:                          "copilot-linux-x64.tar.gz",
		{OS: "linux", Arch: "arm64"}:   "copilot-linux-arm64.tar.gz",
		{OS: "windows", Arch: "amd64"}: "copilot-win32-x64.zip",
	} {
		t.Run(target.OS+"/"+target.Arch, func(t *testing.T) {
			if !slices.ContainsFunc(catalog.Capabilities(target), func(r Resource) bool { return r.ID == "copilot-cli" }) {
				t.Fatal("Copilot CLI is missing from the checkboxes")
			}
			closure, err := catalog.Closure([]string{"copilot-cli"}, target)
			if err != nil {
				t.Fatal(err)
			}
			want := []string{"cli.copilot", "tool.git", "integration.shells"}
			if target.OS == "windows" {
				want = append(want, "tool.powershell")
			}
			for _, id := range want {
				if !slices.Contains(closure, id) {
					t.Fatal("Copilot CLI lacks a native prerequisite", closure, id)
				}
			}
			for _, id := range closure {
				resource, _ := catalog.Resource(id)
				if resource.Capability && id != "copilot-cli" || slices.Contains([]string{"tool.fd", "tool.rg"}, id) || id == "tool.node" && target.OS == "darwin" {
					t.Fatal("Copilot CLI selected an unrelated capability or runtime", closure, id)
				}
			}
			pins, err := DefaultArchivePins(NativePlatform{Context: target, Libc: "glibc"})
			if err != nil {
				t.Fatal(err)
			}
			pin, ok := pins["tool.copilot"]
			if !ok || !stable.MatchString(pin.Version) {
				t.Fatal("Copilot CLI needs a fixed stable release pin", pin.Version)
			}
			if version != "" && pin.Version != version {
				t.Fatal("Copilot CLI targets disagree on the reviewed release", version, pin.Version)
			}
			version = pin.Version
			u, err := url.Parse(pin.URL)
			if err != nil || u.Host != "github.com" || u.Path != "/github/copilot-cli/releases/download/v"+pin.Version+"/"+asset {
				t.Fatal("Copilot CLI must use its official standalone release asset", pin.URL, err)
			}
			command := "copilot"
			if target.OS == "windows" {
				command = "copilot.exe"
			}
			if pin.Commands["copilot"] != command || !slices.Equal(pin.BinDirs, []string{"."}) || pin.StripComponents != 0 {
				t.Fatal("Copilot CLI is one native executable at the payload root", pin)
			}
			if (pin.Libc == "glibc") != (target.OS == "linux") {
				t.Fatal("only the Linux builds require glibc", pin.Libc)
			}
		})
	}
	for _, libc := range []string{"", "musl"} {
		pins, err := DefaultArchivePins(NativePlatform{Context: linux, Libc: libc})
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := pins["tool.copilot"]; ok {
			t.Fatal("Copilot CLI glibc build selected without observed glibc", libc)
		}
	}
}
