package hooks

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lgmr-dev/dotfiles/installer/targets"
)

const (
	gitAttributionOffChoice = "sentinel-no-attribution"
	gitPrivacyGuardChoice   = "git-privacy-guard"
)

type gitSlot struct{ targets.Block }

func gitValidEncoding(data []byte) error {
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return errors.New("Git configuration must be UTF-8; preserve it for explicit conversion")
	}
	return nil
}

func (s gitSlot) Extract(data []byte, d targets.Desired) ([]byte, bool, error) {
	if err := gitValidEncoding(data); err != nil {
		return nil, false, err
	}
	return s.Block.Extract(data, d)
}

func (s gitSlot) Replace(data []byte, d targets.Desired, value []byte, present bool) ([]byte, error) {
	if err := gitValidEncoding(data); err != nil {
		return nil, err
	}
	return s.Block.Replace(data, d, value, present)
}

func gitCanonicalPath(value string) bool {
	return utf8.ValidString(value) && filepath.IsAbs(value) && filepath.Clean(value) == value && !strings.ContainsFunc(value, unicode.IsControl)
}

func gitIncludeScript(source string, attributionOff, privacyGuard bool) string {
	quote := strings.NewReplacer("\\", "\\\\", "\"", "\\\"").Replace
	script := "[include]\n\tpath = \"" + quote(filepath.ToSlash(source)) + "\"\n"
	if attributionOff {
		script += "[sentinel]\n\tattribution = off\n"
	}
	if privacyGuard {
		hooks := filepath.ToSlash(filepath.Join(filepath.Dir(source), "hooks"))
		script += "[user]\n\tuseConfigOnly = true\n[core]\n\thooksPath = \"" + quote(hooks) + "\"\n"
	}
	return script
}

func (p *Profiles) gitPrivacyGuardIssue(source string) string {
	for _, name := range []string{"guard", "pre-commit", "pre-push"} {
		info, err := os.Stat(filepath.Join(filepath.Dir(source), "hooks", name))
		switch {
		case err != nil:
		case !info.Mode().IsRegular():
			err = errors.New(name + " is not a regular file")
		case p.Context.OS != "windows" && info.Mode().Perm()&0o111 == 0:
			err = errors.New(name + " is not executable")
		}
		if err != nil {
			return "Git privacy guard hooks are unavailable; restore the matching checkout: " + err.Error()
		}
	}
	return ""
}

func (p *Profiles) gitConfigPath() string {
	if p.Folders.GitConfig != "" {
		return p.Folders.GitConfig
	}
	root := p.Folders.Config
	if root == "" {
		root = filepath.Join(p.Folders.Home, ".config")
	}
	return filepath.Join(root, "git", "config")
}

func gitCheckoutOverlap(checkout, target string) string {
	if relative, err := filepath.Rel(checkout, target); err == nil && (relative == "." || filepath.IsLocal(relative)) {
		return "Git's writable global configuration resolves inside the dotfiles checkout. Choose a personal Git configuration directory outside the checkout before enabling defaults."
	}
	return ""
}

func gitDefaultsIssue(source string) string {
	info, err := os.Lstat(source)
	if err == nil && !info.Mode().IsRegular() {
		err = errors.New("profile is not a regular file; preserve its redirect and use explicit migration")
	}
	if err == nil {
		var data []byte
		if data, err = profileRead(source); err == nil {
			err = gitValidEncoding(data)
		}
	}
	if err != nil {
		return "Git defaults source is unavailable; restore the matching checkout: " + err.Error()
	}
	return ""
}

func (p *Profiles) gitUnits(selected []string) ([]targets.Desired, string, error) {
	source, path := filepath.Join(p.Checkout, "git", "config"), p.gitConfigPath()
	if !gitCanonicalPath(source) || !gitCanonicalPath(path) {
		message := "Git settings require explicit canonical paths without control characters"
		if p.Folders.GitIssue != "" {
			message += ": " + p.Folders.GitIssue
		}
		return nil, "", errors.New(message)
	}
	guard := slices.Contains(selected, gitPrivacyGuardChoice)
	script := gitIncludeScript(source, slices.Contains(selected, gitAttributionOffChoice), guard)
	issues := []string{gitDefaultsIssue(source), p.Folders.GitIssue}
	if guard {
		issues = slices.Insert(issues, 1, p.gitPrivacyGuardIssue(source))
	}
	blocked := strings.TrimSpace(strings.Join(slices.DeleteFunc(issues, func(issue string) bool { return issue == "" }), " "))
	return []targets.Desired{{Kind: "block", Path: path, Slot: profileGit, Content: []byte(script)}}, blocked, nil
}
