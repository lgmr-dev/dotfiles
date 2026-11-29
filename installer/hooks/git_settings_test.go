package hooks_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lgmr-dev/dotfiles/installer/engine"
)

const gitID = "integration.git"

func gitEnv(t *testing.T, system string) (e *profileEnv, source, target string) {
	t.Helper()
	e = newProfileEnv(t, system)
	checkout := filepath.Join(filepath.Dir(e.home), "checkout with space ü")
	source = filepath.Join(checkout, "git", "config")
	profileWrite(t, source, profileReadFile(t, filepath.Join(e.p.Checkout, "git", "config")))
	e.p.Checkout = checkout
	return e, source, filepath.Join(e.home, ".config", "git", "config")
}

func gitRun(t *testing.T, home string, args ...string) string {
	t.Helper()
	return gitRunIn(t, home, home, args...)
}

func gitRunIn(t *testing.T, home, directory string, args ...string) string {
	t.Helper()
	output, err := gitRunAs(home, directory, "fixture@example.invalid", args...)
	if err != nil {
		t.Fatalf("git %v: %s: %v", args, output, err)
	}
	return output
}

func gitRunAs(home, directory, address string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = directory
	for _, variable := range os.Environ() {
		key, _, _ := strings.Cut(variable, "=")
		if key = strings.ToUpper(key); !strings.HasPrefix(key, "GIT_") && key != "HOME" && key != "USERPROFILE" && key != "XDG_CONFIG_HOME" {
			cmd.Env = append(cmd.Env, variable)
		}
	}
	cmd.Env = append(cmd.Env, "HOME="+home, "USERPROFILE="+home, "XDG_CONFIG_HOME="+filepath.Join(home, ".config"), "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "GIT_AUTHOR_NAME=Fixture", "GIT_AUTHOR_EMAIL="+address, "GIT_COMMITTER_NAME=Fixture", "GIT_COMMITTER_EMAIL="+address)
	output, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(output)), err
}

func gitGuardHooks(t *testing.T, folder string) {
	t.Helper()
	source := filepath.Join("..", "..", "git", "hooks")
	hooks, err := os.ReadDir(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, hook := range hooks {
		path := filepath.Join(folder, "hooks", hook.Name())
		profileWrite(t, path, profileReadFile(t, filepath.Join(source, hook.Name())))
		if err := os.Chmod(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
}

func TestGitDefaultsApplyAndPersonalSettingsKeepPrecedence(t *testing.T) {
	e, source, _ := gitEnv(t, "linux")
	e.mustApply(gitID, false)
	for _, key := range []string{"pull.rebase", "fetch.prune"} {
		if got := gitRun(t, e.home, "config", "--bool", "--get", key); got != "true" {
			t.Fatal("missing Git default", key, got)
		}
	}
	gitRun(t, e.home, "config", "--global", "user.email", "fixture@example.invalid")
	if finding := e.inspect(gitID, true); finding.Status != engine.Satisfied {
		t.Fatalf("a personal Git setting outside the block changed the ownership: %+v", finding)
	}
	if data := profileReadFile(t, source); strings.Contains(data, "fixture@example.invalid") {
		t.Fatal("a global Git write changed the checkout")
	}
	for _, location := range []string{"xdg", "home"} {
		t.Run(location, func(t *testing.T) {
			e, _, target := gitEnv(t, "linux")
			personal := target
			if location == "home" {
				personal = filepath.Join(e.home, ".gitconfig")
			}
			original := "[pull]\n\trebase = false\n[fetch]\n\tprune = false\n"
			profileWrite(t, personal, original)
			e.mustApply(gitID, false)
			for _, key := range []string{"pull.rebase", "fetch.prune"} {
				if got := gitRun(t, e.home, "config", "--bool", "--get", key); got != "false" {
					t.Fatal("managed defaults overrode personal Git settings", key, got)
				}
			}
			e.mustRemove(gitID, false)
			if got := profileReadFile(t, personal); got != original {
				t.Fatalf("Git removal changed the original personal configuration: %q", got)
			}
		})
	}
}

func TestGitSentinelAttributionFollowsTheSelection(t *testing.T) {
	e, _, _ := gitEnv(t, "linux")
	attribution := func() string {
		return gitRun(t, e.home, "config", "--default", "unset", "--get", "sentinel.attribution")
	}
	e.selected = []string{"tool.git", "sentinel-no-attribution"}
	e.mustApply(gitID, false)
	if got := attribution(); got != "off" {
		t.Fatal("the selection did not turn Sentinel attribution off", got)
	}
	e.selected = []string{"tool.git"}
	if finding := e.inspect(gitID, true); finding.Status != engine.Unhealthy {
		t.Fatalf("a deselected attribution choice needs a repair: %+v", finding)
	}
	e.mustApply(gitID, false)
	if got := attribution(); got != "unset" {
		t.Fatal("the deselected choice left the attribution setting", got)
	}
}

func TestGitIncludeGoesAfterTheBOMAndRemovalRestoresTheFile(t *testing.T) {
	e, _, target := gitEnv(t, "linux")
	original := "\xef\xbb\xbf# personal\r\n"
	profileWrite(t, target, original)
	e.mustApply(gitID, false)
	if got := profileReadFile(t, target); !strings.HasPrefix(got, "\xef\xbb\xbf\r\n# >>> dotfiles:integration.git >>>\r\n[include]\r\n") || !strings.HasSuffix(got, "# <<< dotfiles:integration.git <<<\r\n# personal\r\n") {
		t.Fatalf("the include block is not at the start, after the byte order mark: %q", got)
	}
	gitRun(t, e.home, "config", "--global", "pull.rebase", "false")
	if got := gitRun(t, e.home, "config", "--bool", "pull.rebase"); got != "false" {
		t.Fatal("personal override did not win", got)
	}
	gitRun(t, e.home, "config", "--global", "--unset", "pull.rebase")
	if got := gitRun(t, e.home, "config", "--bool", "pull.rebase"); got != "true" {
		t.Fatal("unsetting personal override did not reveal the default", got)
	}
	e.mustRemove(gitID, false)
	if got := profileReadFile(t, target); !strings.HasPrefix(got, original) || strings.Contains(got, "dotfiles:") {
		t.Fatalf("Git integration lost the original BOM or comments: %q", got)
	}
}

func TestGitRejectsUTF16WithoutChangingTheFile(t *testing.T) {
	e, _, target := gitEnv(t, "linux")
	original := string([]byte{0xff, 0xfe, '[', 0, 'x', 0, ']', 0, '\n', 0})
	profileWrite(t, target, original)
	finding := e.inspect(gitID, true)
	if finding.Status != engine.Unknown || !strings.Contains(finding.Reason, "UTF-8") {
		t.Fatalf("UTF-16 Git configuration was not blocked: %+v", finding)
	}
	if err := e.apply(gitID, true); err == nil {
		t.Fatal("setup wrote a UTF-16 Git configuration")
	}
	if got := profileReadFile(t, target); got != original {
		t.Fatal("invalid Git configuration changed")
	}
}

func TestGitNewWindowsConfigurationDoesNotSeedABOM(t *testing.T) {
	e, _, target := gitEnv(t, "windows")
	e.mustApply(gitID, false)
	if data := profileReadFile(t, target); strings.HasPrefix(data, "\xef\xbb\xbf") || !strings.HasPrefix(data, "\n# >>> dotfiles:integration.git >>>\n") {
		t.Fatalf("new Git configuration inherited the PowerShell-only BOM: %q", data)
	}
}

func TestGitPublicationRespectsNativeApplicationLock(t *testing.T) {
	e, _, target := gitEnv(t, "linux")
	profileWrite(t, target+".lock", "owned by Git")
	if err := e.apply(gitID, false); err == nil || !strings.Contains(err.Error(), "busy") {
		t.Fatal("installer ignored Git's application lock", err)
	}
	if got := profileReadFile(t, target+".lock"); got != "owned by Git" {
		t.Fatal("installer changed the native Git lock")
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatal("installer published while Git held its lock", err)
	}
	if err := os.Remove(target + ".lock"); err != nil {
		t.Fatal(err)
	}
	e.mustApply(gitID, false)
	entries, err := os.ReadDir(filepath.Dir(target))
	if err != nil || len(entries) != 1 {
		t.Fatal("the settings lock of setup stayed beside the Git configuration", entries, err)
	}
}

func TestGitRemovalWorksWhenDefaultsSourceIsMissing(t *testing.T) {
	e, source, _ := gitEnv(t, "linux")
	e.mustApply(gitID, false)
	gitRun(t, e.home, "config", "--global", "user.email", "fixture@example.invalid")
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	if finding := e.inspect(gitID, true); finding.Status != engine.Blocked || !strings.Contains(finding.Reason, "Git defaults source is unavailable") {
		t.Fatalf("a missing defaults source did not block the publication: %+v", finding)
	}
	e.mustRemove(gitID, false)
	if got := gitRun(t, e.home, "config", "--global", "user.email"); got != "fixture@example.invalid" {
		t.Fatal(got)
	}
}

func TestGitRemovalStaysAtApprovedPathAfterEnvironmentChanges(t *testing.T) {
	e, _, original := gitEnv(t, "linux")
	e.mustApply(gitID, false)
	gitRun(t, e.home, "config", "--global", "user.email", "fixture@example.invalid")
	moved := filepath.Join(e.home, "different-xdg", "git", "config")
	e.p.Folders.GitConfig = moved
	finding := e.inspect(gitID, true)
	if finding.Status != engine.Blocked || !strings.Contains(finding.Reason, "path changed") {
		t.Fatalf("changed discovery path was not explained: %+v", finding)
	}
	if err := e.apply(gitID, false); err == nil {
		t.Fatal("setup published at a new Git path while it owns the earlier one")
	}
	e.mustRemove(gitID, false)
	data := profileReadFile(t, original)
	if strings.Contains(data, "dotfiles:integration.git") || !strings.Contains(data, "fixture@example.invalid") {
		t.Fatal("removal failed to preserve personal data at its original target", data)
	}
	if _, err := os.Lstat(moved); !os.IsNotExist(err) {
		t.Fatal("removal wrote a new discovery path", err)
	}
	e.mustApply(gitID, false)
	if !strings.Contains(profileReadFile(t, moved), "dotfiles:integration.git") {
		t.Fatal("explicit removal did not permit a fresh Git target")
	}
	e.mustRemove(gitID, false)
	if _, err := os.Lstat(filepath.Join(e.home, "different-xdg")); !os.IsNotExist(err) {
		t.Fatal("new target did not retain its independent absent baseline", err)
	}
}

func TestGitConfigurationInsideTheCheckoutIsBlocked(t *testing.T) {
	e, source, _ := gitEnv(t, "linux")
	before := profileReadFile(t, source)
	for _, path := range []string{source, filepath.Join(e.p.Checkout, "personal", "config")} {
		e.p.Folders.GitConfig = path
		finding := e.inspect(gitID, true)
		if finding.Status != engine.Blocked || !strings.Contains(finding.Reason, "inside the dotfiles checkout") {
			t.Fatalf("a Git configuration inside the checkout was accepted: %+v", finding)
		}
		if err := e.apply(gitID, true); err == nil {
			t.Fatal("setup published into the checkout")
		}
	}
	e.p.Folders.GitConfig, e.p.Folders.GitIssue = "", "Git cannot report its global configuration."
	if finding := e.inspect(gitID, true); finding.Status != engine.Blocked || finding.Reason != "Git cannot report its global configuration." {
		t.Fatalf("the Git discovery issue did not block the publication: %+v", finding)
	}
	if after := profileReadFile(t, source); after != before {
		t.Fatal("the checkout source changed")
	}
}

func TestGitIncludeEditsRequireReviewAndRemainPreserved(t *testing.T) {
	e, source, target := gitEnv(t, "linux")
	e.mustApply(gitID, false)
	personal := filepath.Join(e.home, "extra.gitconfig")
	profileWrite(t, personal, "[user]\n\temail = include@example.invalid\n")
	gitRun(t, e.home, "config", "--global", "--add", "include.path", personal)
	edited := profileReadFile(t, target)
	for _, present := range []bool{true, false} {
		finding := e.inspect(gitID, present)
		if finding.Status != engine.Changed || len(finding.Preserved) != 1 {
			t.Fatalf("edited managed include was not detected: %+v", finding)
		}
	}
	if err := e.apply(gitID, false); err == nil {
		t.Fatal("setup replaced an edited include without approval")
	}
	if got := profileReadFile(t, target); got != edited {
		t.Fatal("an unapproved write changed the edited include")
	}
	if bytes.Contains([]byte(profileReadFile(t, source)), []byte("include@example.invalid")) {
		t.Fatal("include edit wrote into the checkout")
	}
	e.mustApply(gitID, true)
	saved, err := filepath.Glob(filepath.Join(e.p.StateDir, "baselines", "replaced-*"))
	if err != nil || len(saved) != 1 || !strings.Contains(profileReadFile(t, saved[0]), "extra.gitconfig") {
		t.Fatal("the approved replacement did not save the edited block", saved, err)
	}
	e.mustRemove(gitID, false)
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatal("removal did not restore the absent baseline", err)
	}
}

func TestGitPrivacyGuardStopsPersonalAddressesAndRunsOwnHooks(t *testing.T) {
	e, source, _ := gitEnv(t, runtime.GOOS)
	gitGuardHooks(t, filepath.Dir(source))
	setting := func(key string) string {
		return gitRunIn(t, e.home, e.home, "config", "--global", "--default", "unset", "--get", key)
	}
	ready := func() bool { return e.inspect(gitID, true).Status == engine.Satisfied }
	ownHook := func(path, script string) {
		profileWrite(t, path, "#!/bin/sh\n"+script+"\n")
		if err := os.Chmod(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	const personal = "alice@mail.example-isp.net"
	e.selected = []string{"tool.git", "git-privacy-guard"}
	e.mustApply(gitID, false)
	if setting("user.useConfigOnly") != "true" || setting("core.hooksPath") == "unset" || !ready() {
		t.Fatal("the selection did not set a ready identity rule and hooks path")
	}
	for _, name := range []string{"guard", "pre-commit", "pre-push"} {
		hook := filepath.Join(filepath.Dir(source), "hooks", name)
		if err := os.Rename(hook, hook+".moved"); err != nil {
			t.Fatal(err)
		}
		if ready() {
			t.Fatal("check accepted a guard without its hook", name)
		}
		if err := os.Mkdir(hook, 0o700); err != nil {
			t.Fatal(err)
		}
		if ready() {
			t.Fatal("check accepted a folder in place of the hook", name)
		}
		if err := os.Remove(hook); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(hook+".moved", hook); err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" {
			if err := os.Chmod(hook, 0o600); err != nil {
				t.Fatal(err)
			}
			if ready() {
				t.Fatal("check accepted a hook that is not executable", name)
			}
			if err := os.Chmod(hook, 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	remote, clone := filepath.Join(e.home, "remote.git"), filepath.Join(e.home, "clone")
	gitRunIn(t, e.home, e.home, "init", "--bare", "--initial-branch=main", remote)
	gitRunIn(t, e.home, e.home, "clone", remote, clone)
	marker, pushed := filepath.Join(e.home, "own-hook-ran"), filepath.Join(e.home, "own-pre-push-input")
	ownHook(filepath.Join(clone, ".git", "hooks", "pre-commit"), "echo ran > '"+filepath.ToSlash(marker)+"'")
	ownHook(filepath.Join(clone, ".git", "hooks", "pre-push"), "cat > '"+filepath.ToSlash(pushed)+"'")
	if output, err := gitRunAs(e.home, clone, personal, "commit", "--allow-empty", "-m", "personal"); err == nil || !strings.Contains(output, "Git privacy guard") {
		t.Fatal("the guard accepted a commit with a personal address", output)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the own hook ran after the guard refused the commit")
	}
	gitRunIn(t, e.home, clone, "commit", "--allow-empty", "-m", "public\n\nCo-Authored-By: Bot <noreply@anthropic.com>")
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("the guard did not run the own hook of the repository", err)
	}
	gitRunIn(t, e.home, clone, "push", "origin", "main")
	if input, err := os.ReadFile(pushed); err != nil || !strings.Contains(string(input), "refs/heads/main") {
		t.Fatal("the own pre-push hook did not get the pushed refs", string(input), err)
	}
	for _, step := range []struct {
		name, address string
		args          []string
	}{
		{"personal author", personal, []string{"-c", "core.hooksPath=.git/hooks", "commit", "--allow-empty", "-m", "personal"}},
		{"personal trailer", "fixture@example.invalid", []string{"commit", "--allow-empty", "-m", "public\n\nSigned-off-by: A <" + personal + ">"}},
		{"bare upper-case trailer", "fixture@example.invalid", []string{"commit", "--allow-empty", "-m", "public\n\nSIGNED-OFF-BY: " + personal}},
		{"trailer with two addresses", "fixture@example.invalid", []string{"commit", "--allow-empty", "-m", "public\n\nSigned-off-by: A <" + personal + "> <noreply@anthropic.com>"}},
		{"personal author name", "fixture@example.invalid", []string{"-c", "core.hooksPath=.git/hooks", "commit", "--allow-empty", "--author", "A " + personal + " <fixture@example.invalid>", "-m", "public"}},
		{"personal Cc trailer", "fixture@example.invalid", []string{"commit", "--allow-empty", "-m", "public\n\nCc: A <" + personal + ">"}},
		{"personal address in the body", "fixture@example.invalid", []string{"commit", "--allow-empty", "-m", "public\n\nAsk " + personal + " for details."}},
		{"Unicode local part in the body", "fixture@example.invalid", []string{"commit", "--allow-empty", "-m", "public\n\nAsk jos\u00e9@personal-isp.de for details."}},
	} {
		if output, err := gitRunAs(e.home, clone, step.address, step.args...); err != nil {
			t.Fatal("a commit before the push failed", step.name, output, err)
		}
		if output, err := gitRunAs(e.home, clone, "fixture@example.invalid", "push", "origin", "main"); err == nil || !strings.Contains(output, "Git privacy guard") {
			t.Fatal("the guard pushed a commit with a", step.name, output)
		}
		gitRunIn(t, e.home, clone, "reset", "--hard", "origin/main")
	}
	refused := func(name string, args ...string) {
		t.Helper()
		if output, err := gitRunAs(e.home, clone, "fixture@example.invalid", args...); err == nil || !strings.Contains(output, "Git privacy guard") {
			t.Fatal("the guard pushed", name, output)
		}
	}
	refused("a personal ref name", "push", "origin", "HEAD:refs/heads/"+personal)
	gitRunIn(t, e.home, clone, "tag", "-a", "noted", "-m", "Ask "+personal)
	refused("a personal tag message", "push", "origin", "noted")
	gitRunIn(t, e.home, clone, "tag", "-a", personal, "-m", "release")
	gitRunIn(t, e.home, clone, "tag", "renamed", personal)
	refused("a renamed tag with a personal name", "push", "origin", "renamed")
	if keygen, err := exec.LookPath("ssh-keygen"); err == nil {
		key := filepath.Join(e.home, "signing-key")
		if output, err := exec.Command(keygen, "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
			t.Fatal(string(output), err)
		}
		for _, side := range []struct{ name, tagger string }{{"first", "fixture@example.invalid"}, {"second", personal}} {
			gitRunIn(t, e.home, clone, "checkout", "-q", "-b", side.name, "main")
			gitRunIn(t, e.home, clone, "commit", "--allow-empty", "-m", side.name)
			if output, err := gitRunAs(e.home, clone, side.tagger, "-c", "gpg.format=ssh", "-c", "user.signingkey="+key, "tag", "-s", side.name+"-tag", "-m", side.name); err != nil {
				t.Fatal(output, err)
			}
		}
		gitRunIn(t, e.home, clone, "checkout", "-q", "main")
		gitRunIn(t, e.home, clone, "merge", "-q", "--no-ff", "--no-edit", "first-tag", "second-tag")
		refused("a second merged signed tag with a personal tagger", "-c", "log.showSignature=true", "push", "origin", "HEAD:refs/heads/merged")
		gitRunIn(t, e.home, clone, "reset", "--hard", "origin/main")
	}
	certificate := base64.StdEncoding.EncodeToString([]byte("\x00subject emailAddress\x16" + personal + "\x00"))
	now := fmt.Sprintf("%d +0000", time.Now().Unix())
	parent := gitRunIn(t, e.home, clone, "rev-parse", "HEAD")
	for name, header := range map[string][]string{
		"an S/MIME signature":         {"gpgsig -----BEGIN SIGNED MESSAGE-----", " " + certificate, " -----END SIGNED MESSAGE-----"},
		"a PGP signature":             {"gpgsig -----BEGIN PGP SIGNATURE-----", " ", " " + certificate, " =AbCd", " -----END PGP SIGNATURE-----"},
		"a signature of a merged tag": {"mergetag object " + parent, " type commit", " tag v1", " tagger Fixture <fixture@example.invalid> " + now, " ", " release", " -----BEGIN SIGNED MESSAGE-----", " " + certificate, " -----END SIGNED MESSAGE-----"},
	} {
		lines := append([]string{
			"tree " + gitRunIn(t, e.home, clone, "rev-parse", "HEAD^{tree}"),
			"parent " + parent,
			"author Fixture <fixture@example.invalid> " + now,
			"committer Fixture <fixture@example.invalid> " + now,
		}, header...)
		object := filepath.Join(e.home, "signed-commit")
		profileWrite(t, object, strings.Join(append(lines, "", "signed", ""), "\n"))
		commit := gitRunIn(t, e.home, clone, "hash-object", "-t", "commit", "-w", object)
		refused(name+" with a personal address", "push", "origin", commit+":refs/heads/signed")
	}
	gitRunIn(t, e.home, clone, "tag", "tree", "HEAD^{tree}")
	refused("a tag of a tree", "push", "origin", "tree")
	if output, err := gitRunAs(e.home, clone, personal, "-c", "core.hooksPath=.git/hooks", "commit", "--allow-empty", "-m", "replaced"); err != nil {
		t.Fatal(output, err)
	}
	clean := gitRunIn(t, e.home, clone, "commit-tree", "HEAD^{tree}", "-p", "HEAD~1", "-m", "replaced")
	gitRunIn(t, e.home, clone, "replace", "HEAD", clean)
	refused("a commit behind a replacement object", "push", "origin", "HEAD:refs/heads/replaced")
	gitRunIn(t, e.home, clone, "replace", "-d", "HEAD")
	gitRunIn(t, e.home, clone, "reset", "--hard", "origin/main")
	if output, err := gitRunAs(e.home, clone, personal, "tag", "-a", "inner", "-m", "inner"); err != nil {
		t.Fatal(output, err)
	}
	gitRunIn(t, e.home, clone, "tag", "-a", "outer", "inner", "-m", "outer")
	if output, err := gitRunAs(e.home, clone, "fixture@example.invalid", "push", "origin", "outer"); err == nil || !strings.Contains(output, "Git privacy guard") {
		t.Fatal("the guard pushed a tag of a tag", output)
	}
	gitRunIn(t, e.home, clone, "checkout", "-q", "main")
	if output, err := gitRunAs(e.home, clone, personal, "-c", "core.hooksPath=.git/hooks", "commit", "--allow-empty", "-m", "published personal"); err != nil {
		t.Fatal(output, err)
	}
	gitRunIn(t, e.home, clone, "-c", "core.hooksPath=.git/hooks", "push", "origin", "main")
	other := filepath.Join(e.home, "other")
	gitRunIn(t, e.home, e.home, "clone", remote, other)
	gitRunIn(t, e.home, other, "commit", "--allow-empty", "-m", "moved")
	gitRunIn(t, e.home, other, "push", "origin", "main")
	gitRunIn(t, e.home, clone, "checkout", "-q", "-b", "stale", "main")
	gitRunIn(t, e.home, clone, "commit", "--allow-empty", "-m", "stale")
	gitRunIn(t, e.home, clone, "push", "origin", "HEAD:refs/heads/stale")
	gitRunIn(t, e.home, clone, "checkout", "-q", "-b", "topic")
	if output, err := gitRunAs(e.home, clone, personal, "-c", "core.hooksPath=.git/hooks", "commit", "--allow-empty", "-m", "published topic"); err != nil {
		t.Fatal(output, err)
	}
	gitRunIn(t, e.home, clone, "-c", "core.hooksPath=.git/hooks", "push", "origin", "topic")
	gitRunIn(t, e.home, other, "fetch", "origin")
	gitRunIn(t, e.home, other, "checkout", "-q", "-b", "topic", "origin/topic")
	gitRunIn(t, e.home, other, "commit", "--allow-empty", "-m", "topic moved")
	gitRunIn(t, e.home, other, "tag", "-a", "v9", "-m", "release")
	gitRunIn(t, e.home, other, "push", "origin", "topic", "v9")
	gitRunIn(t, e.home, clone, "commit", "--allow-empty", "-m", "topic child")
	gitRunIn(t, e.home, clone, "push", "origin", "HEAD:refs/heads/topic-child")
	gitRunIn(t, e.home, remote, "config", "uploadpack.allowFilter", "true")
	url := filepath.ToSlash(remote)
	if !strings.HasPrefix(url, "/") {
		url = "/" + url
	}
	partial := filepath.Join(e.home, "partial")
	gitRunIn(t, e.home, e.home, "clone", "--filter=blob:none", "file://"+url, partial)
	for _, branch := range []string{"one", "two", "three"} {
		gitRunIn(t, e.home, other, "push", "origin", "HEAD:refs/heads/"+branch)
		gitRunIn(t, e.home, other, "commit", "--allow-empty", "-m", branch)
	}
	gitRunIn(t, e.home, other, "push", "origin", "HEAD:refs/heads/four")
	objects := func() string {
		return gitRunIn(t, e.home, partial, "count-objects", "-v")
	}
	gitRunIn(t, e.home, partial, "commit", "--allow-empty", "-m", "partial")
	before := objects()
	gitRunIn(t, e.home, partial, "push", "origin", "HEAD:refs/heads/partial")
	if after := objects(); after != before {
		t.Fatal("a push from a partial clone downloaded objects", before, after)
	}
	gitRunIn(t, e.home, other, "checkout", "-q", "-b", "solo")
	if output, err := gitRunAs(e.home, other, personal, "-c", "core.hooksPath=.git/hooks", "commit", "--allow-empty", "-m", "published solo"); err != nil {
		t.Fatal(output, err)
	}
	gitRunIn(t, e.home, other, "-c", "core.hooksPath=.git/hooks", "push", "origin", "solo")
	single := filepath.Join(e.home, "single")
	gitRunIn(t, e.home, e.home, "clone", "--filter=blob:none", "--single-branch", "--branch", "solo", "file://"+url, single)
	gitRunIn(t, e.home, single, "commit", "--allow-empty", "-m", "solo child")
	profileWrite(t, filepath.Join(other, "large.bin"), strings.Repeat("x", 1<<20))
	gitRunIn(t, e.home, other, "add", "large.bin")
	gitRunIn(t, e.home, other, "commit", "-m", "large")
	gitRunIn(t, e.home, other, "push", "origin", "solo")
	large := gitRunIn(t, e.home, other, "rev-parse", "HEAD:large.bin")
	gitRunIn(t, e.home, single, "push", "origin", "HEAD:refs/heads/solo-child")
	if strings.Contains(gitRunIn(t, e.home, single, "cat-file", "--batch-all-objects", "--batch-check=%(objectname)"), large) {
		t.Fatal("the retry of the guard downloaded file contents into a partial clone")
	}
	sha256Remote, sha256Clone := filepath.Join(e.home, "sha256.git"), filepath.Join(e.home, "sha256")
	gitRunIn(t, e.home, e.home, "init", "--bare", "--object-format=sha256", "--initial-branch=main", sha256Remote)
	gitRunIn(t, e.home, e.home, "clone", sha256Remote, sha256Clone)
	gitRunIn(t, e.home, sha256Clone, "commit", "--allow-empty", "-m", "sha256")
	gitRunIn(t, e.home, sha256Clone, "push", "origin", "HEAD:refs/heads/main", "HEAD:refs/heads/gone")
	gitRunIn(t, e.home, sha256Clone, "push", "origin", "--delete", "gone")
	scratch := filepath.Join(e.home, "scratch")
	gitRunIn(t, e.home, e.home, "init", scratch)
	if output, err := gitRunAs(e.home, scratch, personal, "commit", "--allow-empty", "-m", "local"); err != nil {
		t.Fatal("the guard stopped a commit in a clone without a remote", output, err)
	}
	e.selected = []string{"tool.git"}
	e.mustApply(gitID, false)
	if setting("user.useConfigOnly") != "unset" || setting("core.hooksPath") != "unset" {
		t.Fatal("unticking kept the privacy guard")
	}
}

func TestGitPathErrorNamesTheCauseThatDiscoveryFound(t *testing.T) {
	e, _, _ := gitEnv(t, "windows")
	e.p.Folders.GitConfig, e.p.Folders.GitIssue = filepath.Join(".config", "git", "config"), "Git HOME must resolve to an absolute path."
	if _, err := e.p.Desired(gitID, e); err == nil || !strings.Contains(err.Error(), "canonical paths") || !strings.Contains(err.Error(), "Git HOME must resolve to an absolute path.") {
		t.Fatal("the path error does not name the cause that discovery found", err)
	}
}
