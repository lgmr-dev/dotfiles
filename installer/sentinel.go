package installer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	sentinelRepository = "https://github.com/lgmr-dev/sentinel.git"
	sentinelReleases   = "https://api.github.com/repos/lgmr-dev/sentinel/releases/latest"
	sentinelResource   = "integration.sentinel-installer"
)

const (
	sentinelFloorTag = "v0.4.0"
	sentinelCommit   = "c7dde3742b8772997b6746f7190871b410ec84b1"
)

var sentinelFixedRelease = false

var sentinelTag = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

type sentinelRelease struct{ Tag, Commit string }

func sentinelOlder(a, b string) bool {
	x, y := sentinelTag.FindStringSubmatch(a), sentinelTag.FindStringSubmatch(b)
	for i := 1; i < 4 && x != nil && y != nil; i++ {
		p, _ := strconv.Atoi(x[i])
		q, _ := strconv.Atoi(y[i])
		if p != q {
			return p < q
		}
	}
	return false
}

var sentinelHosts = []string{"codex", "claude", "copilot", "kiro", "opencode"}

var sentinelCLIs = map[string]string{"codex": "cli.codex", "claude": "cli.claude-code", "copilot": "cli.copilot", "kiro": "tool.kiro", "opencode": "cli.opencode"}

type SentinelLocations struct {
	CodexHome, ConfigHome, ClaudeConfigDir, KiroHome, CopilotHome string
	Installed                                                     []string
}

func kiroHome(home, value string) string {
	fallback := filepath.Join(home, ".kiro")
	if value == "" || !filepath.IsAbs(value) || strings.ContainsAny(value, "\x00\r\n") {
		return fallback
	}
	value = filepath.Clean(value)
	if filepath.Dir(value) == value {
		return fallback
	}
	if relative, err := filepath.Rel(value, home); err == nil && (relative == "." || filepath.IsLocal(relative)) {
		return fallback
	}
	return value
}

func DiscoverSentinelAgents(target Context, home string) []string {
	found := []string{}
	for _, agent := range []struct {
		name     string
		commands []string
	}{{"codex", []string{"codex"}}, {"claude", []string{"claude"}}, {"copilot", []string{"copilot"}}, {"kiro", []string{"kiro", "kiro-cli"}}, {"opencode", []string{"opencode"}}} {
		installed := false
		for _, command := range agent.commands {
			_, err := exec.LookPath(command)
			installed = installed || err == nil
		}
		if agent.name == "kiro" && target.OS == "darwin" {
			for _, name := range []string{"Kiro.app", "Kiro CLI.app"} {
				for _, app := range []string{filepath.Join("/Applications", name), filepath.Join(home, "Applications", name)} {
					info, err := os.Stat(app)
					installed = installed || err == nil && info.IsDir()
				}
			}
		}
		if installed {
			found = append(found, agent.name)
		}
	}
	return found
}

type sentinelHomes struct {
	CodexHome   string `json:"CODEX_HOME"`
	ClaudeHome  string `json:"CLAUDE_CONFIG_DIR"`
	CopilotHome string `json:"COPILOT_HOME"`
	ConfigHome  string `json:"XDG_CONFIG_HOME"`
	KiroHome    string `json:"KIRO_HOME"`
}

type sentinelRecord struct {
	Schema    int           `json:"schema"`
	Operation string        `json:"operation"`
	Action    string        `json:"action"`
	Commit    string        `json:"commit"`
	Tag       string        `json:"tag,omitempty"`
	Hosts     []string      `json:"hosts"`
	Homes     sentinelHomes `json:"homes"`
	Complete  bool          `json:"complete"`
}

type SentinelDriver struct {
	Target               Context
	Home                 string
	Locations            SentinelLocations
	State                string
	Repository, Releases string
	Floor                sentinelRelease
	Latest               func(context.Context) (sentinelRelease, error)
	Client               *http.Client
	Token                string
	Git, Shell           string
	Run, Query           func(context.Context, nativeCommand) ([]byte, error)
	Selected             []string

	looked        bool
	latest        sentinelRelease
	latestFailure error
}

func (d *SentinelDriver) directory() string { return filepath.Join(d.State, "sentinel") }
func (d *SentinelDriver) checkout() string  { return filepath.Join(d.directory(), "checkout") }
func (d *SentinelDriver) record() string    { return filepath.Join(d.directory(), "record.json") }

func (d *SentinelDriver) readRecord() (*sentinelRecord, error) {
	data, err := readDocument(d.record())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	var record sentinelRecord
	if err == nil {
		err = Decode(data, &record)
	}
	if err == nil && (record.Schema != 1 || !operationID.MatchString(record.Operation) || !gitCommit(record.Commit) || record.Tag != "" && !sentinelTag.MatchString(record.Tag) ||
		!slices.Contains([]string{"install", "update", "repair", "remove"}, record.Action)) {
		err = errors.New("invalid identity")
	}
	for _, host := range record.Hosts {
		if !slices.Contains(sentinelHosts, host) {
			err = errors.Join(err, fmt.Errorf("unknown host %q", host))
		}
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read the Sentinel record %s: %w", d.record(), err)
	}
	return &record, nil
}

func (d *SentinelDriver) homes(record *sentinelRecord) sentinelHomes {
	if record != nil {
		return record.Homes
	}
	return sentinelHomes{d.Locations.CodexHome, d.Locations.ClaudeConfigDir, d.Locations.CopilotHome, d.Locations.ConfigHome, d.Locations.KiroHome}
}

func (d *SentinelDriver) hosts(homes sentinelHomes) ([]string, error) {
	folder := func(value string, parts ...string) string {
		if value != "" {
			return value
		}
		return filepath.Join(append([]string{d.Home}, parts...)...)
	}
	roots := map[string][]string{
		"codex":    {folder(homes.CodexHome, ".codex")},
		"claude":   {folder(homes.ClaudeHome, ".claude")},
		"copilot":  {folder(homes.CopilotHome, ".copilot")},
		"kiro":     {kiroHome(d.Home, homes.KiroHome)},
		"opencode": {filepath.Join(folder(homes.ConfigHome, ".config"), "opencode")},
	}
	found := []string{}
	for _, host := range sentinelHosts {
		present := slices.Contains(d.Locations.Installed, host) || slices.Contains(d.Selected, sentinelCLIs[host])
		for _, root := range roots[host] {
			_, err := os.Lstat(root)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("cannot check for %s at %s: %w", host, root, err)
			}
			present = present || err == nil
		}
		if present {
			found = append(found, host)
		}
	}
	return found, nil
}

func sentinelUnion(lists ...[]string) []string {
	result := []string{}
	for _, host := range sentinelHosts {
		if slices.ContainsFunc(lists, func(list []string) bool { return slices.Contains(list, host) }) {
			result = append(result, host)
		}
	}
	return result
}

func (d *SentinelDriver) git(directory string, arguments ...string) nativeCommand {
	values := []string{"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "credential.helper=", "-c", "init.defaultBranch=main",
		"-c", "advice.detachedHead=false", "-c", "core.autocrlf=false", "-c", "core.eol=lf", "-C", directory}
	return nativeCommand{Program: d.Git, Arguments: append(values, arguments...), Environment: []string{
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "GIT_NO_REPLACE_OBJECTS=1", "LC_ALL=C",
		"GIT_DIR=" + filepath.Join(directory, ".git"), "GIT_WORK_TREE=" + directory, "GIT_INDEX_FILE=" + filepath.Join(directory, ".git", "index")}}
}

func (d *SentinelDriver) resolve(ctx context.Context) (sentinelRelease, error) {
	if !d.looked {
		d.looked = true
		switch {
		case d.Latest != nil:
			d.latest, d.latestFailure = d.Latest(ctx)
		case sentinelFixedRelease:
			d.latest = d.Floor
		default:
			d.latest, d.latestFailure = d.githubRelease(ctx)
		}
		if d.latestFailure == nil && (!sentinelTag.MatchString(d.latest.Tag) || !gitCommit(d.latest.Commit)) {
			d.latestFailure = fmt.Errorf("GitHub gave the Sentinel release %q with the commit %q", d.latest.Tag, d.latest.Commit)
		}
		if d.latestFailure == nil && sentinelOlder(d.latest.Tag, d.Floor.Tag) {
			d.latestFailure = fmt.Errorf("the latest Sentinel release %s is older than %s, the oldest release that setup installs", d.latest.Tag, d.Floor.Tag)
		}
	}
	return d.latest, d.latestFailure
}

func (d *SentinelDriver) githubRelease(ctx context.Context) (sentinelRelease, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var client http.Client
	if d.Client != nil {
		client = *d.Client
	}
	client.Transport = githubAuthorization{d.Token, transportOrDefault(client.Transport)}
	get := func(url, accept string) ([]byte, error) {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		request.Header.Set("Accept", accept)
		request.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		request.Header.Set("User-Agent", "dotfiles-installer")
		response, err := client.Do(request)
		if err != nil {
			return nil, err
		}
		defer response.Body.Close()
		body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		if err == nil && response.StatusCode != http.StatusOK {
			err = fmt.Errorf("%s answered %s", url, response.Status)
		}
		return body, err
	}
	var release struct {
		Tag                          string `json:"tag_name"`
		Draft, Prerelease, Immutable bool
	}
	data, err := get(d.Releases, "application/vnd.github+json")
	if err == nil {
		err = json.Unmarshal(data, &release)
	}
	if err == nil && (release.Draft || release.Prerelease || !release.Immutable || !sentinelTag.MatchString(release.Tag)) {
		err = fmt.Errorf("the latest Sentinel release %q is not a published and immutable vX.Y.Z release", release.Tag)
	}
	if err != nil {
		return sentinelRelease{}, err
	}
	data, err = get(strings.TrimSuffix(d.Releases, "/releases/latest")+"/commits/refs/tags/"+release.Tag, "application/vnd.github.sha")
	return sentinelRelease{release.Tag, strings.TrimSpace(string(data))}, err
}

type githubAuthorization struct {
	token string
	next  http.RoundTripper
}

func (a githubAuthorization) RoundTrip(request *http.Request) (*http.Response, error) {
	if a.token != "" && request.URL.Scheme == "https" && request.URL.Host == "api.github.com" {
		request = request.Clone(request.Context())
		request.Header.Set("Authorization", "Bearer "+a.token)
	}
	return a.next.RoundTrip(request)
}

func (d *SentinelDriver) installed(record *sentinelRecord) sentinelRelease {
	if record.Tag == "" && record.Commit == d.Floor.Commit {
		return d.Floor
	}
	return sentinelRelease{record.Tag, record.Commit}
}

func (d *SentinelDriver) belowFloor(record *sentinelRecord) bool {
	installed := d.installed(record)
	return installed.Tag == "" || sentinelOlder(installed.Tag, d.Floor.Tag)
}

func sentinelName(release sentinelRelease) string {
	if release.Tag != "" {
		return release.Tag
	}
	return "commit " + release.Commit
}

func (d *SentinelDriver) target(ctx context.Context, record *sentinelRecord) (sentinelRelease, string, string) {
	latest, err := d.resolve(ctx)
	if record == nil {
		if err != nil {
			return sentinelRelease{}, "", "Setup cannot find the latest Sentinel release: " + err.Error() + ". Check the network, the proxy settings (HTTPS_PROXY) and GITHUB_TOKEN, then apply again."
		}
		return latest, "", ""
	}
	installed := d.installed(record)
	if d.belowFloor(record) {
		if err != nil {
			return d.Floor, "Setup could not check for a newer Sentinel release: " + err.Error() + ". It installs " + d.Floor.Tag + ".", ""
		}
		return latest, "", ""
	}
	switch {
	case err != nil:
	case installed.Tag != "" && latest.Tag == installed.Tag && latest.Commit != installed.Commit:
		err = fmt.Errorf("the tag %s now names the commit %s, and setup installed %s; setup refuses it", latest.Tag, latest.Commit, installed.Commit)
	case installed.Tag != "" && sentinelOlder(latest.Tag, installed.Tag):
		err = fmt.Errorf("the latest release %s is older than the installed release %s; setup refuses a downgrade", latest.Tag, installed.Tag)
	case latest.Commit != installed.Commit:
		return latest, "Sentinel " + latest.Tag + " is available, and " + sentinelName(installed) + " is installed. Update tools installs it.", ""
	default:
		return latest, "", ""
	}
	return installed, "Setup could not check for a newer Sentinel release: " + err.Error() + ". It keeps " + sentinelName(installed) + ".", ""
}

func (d *SentinelDriver) verify(ctx context.Context, run func(context.Context, nativeCommand) ([]byte, error), directory string) (string, error) {
	info, err := os.Lstat(directory)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("%s is not a plain directory", directory)
	}
	head, err := run(ctx, d.git(directory, "rev-parse", "--verify", "HEAD^{commit}"))
	commit := strings.TrimSpace(string(head))
	if err != nil || !gitCommit(commit) {
		return "", errors.Join(fmt.Errorf("cannot read the commit of %s", directory), err)
	}
	changed := func(err error) (string, error) {
		return commit, errors.Join(fmt.Errorf("%s differs from commit %s; setup fetches the commit again", directory, commit), err)
	}
	if _, err := run(ctx, d.git(directory, "fsck", "--full", "--no-dangling", "--no-progress")); err != nil {
		return changed(err)
	}
	listing, err := run(ctx, d.git(directory, "ls-tree", "-r", "-z", "--full-tree", commit))
	if err != nil {
		return changed(err)
	}
	type entry struct{ mode, object string }
	expected := map[string]entry{}
	for _, line := range strings.Split(strings.TrimSuffix(string(listing), "\x00"), "\x00") {
		meta, path, ok := strings.Cut(line, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 || fields[1] != "blob" || fields[0] != "100644" && fields[0] != "100755" || strings.Contains(path, "\n") {
			return changed(fmt.Errorf("unexpected tree entry %q", line))
		}
		expected[path] = entry{fields[0], fields[2]}
	}
	paths := []string{}
	err = filepath.WalkDir(directory, func(path string, entry os.DirEntry, err error) error {
		if err != nil || path == directory {
			return err
		}
		relative, err := filepath.Rel(directory, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if relative == ".git" && entry.IsDir() {
			return filepath.SkipDir
		}
		if entry.IsDir() {
			return nil
		}
		want, ok := expected[relative]
		if !ok || !entry.Type().IsRegular() {
			return fmt.Errorf("%s is not a file of the commit", relative)
		}
		if runtime.GOOS != "windows" {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			if (info.Mode().Perm()&0111 != 0) != (want.mode == "100755") {
				return fmt.Errorf("%s has another executable bit", relative)
			}
		}
		paths = append(paths, relative)
		return nil
	})
	if err != nil {
		return changed(err)
	}
	if len(paths) != len(expected) {
		return changed(errors.New("a file of the commit is missing"))
	}
	command := d.git(directory, "hash-object", "--no-filters", "--stdin-paths")
	command.Input = []byte(strings.Join(paths, "\n") + "\n")
	hashes, err := run(ctx, command)
	objects := strings.Fields(string(hashes))
	if err != nil || len(objects) != len(paths) {
		return changed(err)
	}
	for i, path := range paths {
		if objects[i] != expected[path].object {
			return changed(fmt.Errorf("%s has other content", path))
		}
	}
	return commit, nil
}

func gitCommit(value string) bool {
	return len(value) == 40 && strings.Trim(value, "0123456789abcdef") == ""
}

func (d *SentinelDriver) prepare(ctx context.Context, want string) (_ string, err error) {
	if commit, err := d.verify(ctx, d.Run, d.checkout()); err == nil && commit == want {
		return d.checkout(), nil
	}
	if err := os.MkdirAll(d.directory(), 0700); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(d.directory(), ".fetch-")
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(stage))
		}
	}()
	for _, arguments := range [][]string{
		{"init", "--quiet"},
		{"fetch", "--quiet", "--depth", "1", "--no-tags", d.Repository, want},
		{"checkout", "--quiet", "--detach", "FETCH_HEAD"},
	} {
		if _, err := d.Run(ctx, d.git(stage, arguments...)); err != nil {
			return "", fmt.Errorf("cannot fetch Sentinel %s from %s. Check the network and the proxy settings (git uses HTTPS_PROXY), then try again: %w", want, d.Repository, err)
		}
	}
	commit, err := d.verify(ctx, d.Run, stage)
	if err != nil {
		return "", err
	}
	if commit != want {
		return "", fmt.Errorf("the fetched Sentinel commit %s is not the expected commit %s; setup refuses it", commit, want)
	}
	if err := os.RemoveAll(d.checkout()); err != nil {
		return "", err
	}
	if err := os.Rename(stage, d.checkout()); err != nil {
		return "", err
	}
	return d.checkout(), nil
}

func (d *SentinelDriver) installer(checkout string, hosts []string, homes sentinelHomes, mode string) (nativeCommand, error) {
	environment := []string{"HOME=" + d.Home, "CODEX_HOME=" + homes.CodexHome, "CLAUDE_CONFIG_DIR=" + homes.ClaudeHome,
		"COPILOT_HOME=" + homes.CopilotHome, "XDG_CONFIG_HOME=" + homes.ConfigHome, "KIRO_HOME=" + homes.KiroHome}
	if d.Target.OS == "windows" {
		if d.Shell == "" {
			return nativeCommand{}, errors.New("Sentinel needs Windows PowerShell, which setup did not find")
		}
		arguments := []string{"-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", filepath.Join(checkout, "tools", "install.ps1"),
			"-Global", "-Hosts", strings.Join(hosts, ","), "-Skills", "core,ui,formal,ops"}
		if mode != "" {
			arguments = append(arguments, "-"+strings.ToUpper(mode[:1])+mode[1:])
		}
		return nativeCommand{Program: d.Shell, Arguments: arguments, Environment: environment}, nil
	}
	arguments := []string{filepath.Join(checkout, "tools", "install"), "--global", "--hosts", strings.Join(hosts, ","), "--skills", "core,ui,formal,ops"}
	if mode != "" {
		arguments = append(arguments, "--"+mode)
	}
	return nativeCommand{Program: d.Shell, Arguments: arguments, Environment: environment}, nil
}

func querySentinel(ctx context.Context, command nativeCommand) ([]byte, error) {
	if err := command.validate(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	process := exec.CommandContext(ctx, command.Program, command.Arguments...)
	process.Env = append(os.Environ(), command.Environment...)
	process.Stdin = bytes.NewReader(command.Input)
	output := boundedCommandOutput{limit: 1 << 20}
	process.Stdout, process.Stderr = &output, &output
	err := process.Run()
	if err == nil {
		return output.data.Bytes(), nil
	}
	code := -1
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	}
	return output.data.Bytes(), &nativeCommandError{Message: fmt.Sprintf("%s failed: %v%s", filepath.Base(command.Program), errors.Join(err, ctx.Err()), nativeDiagnostic(output.data.Bytes())), ExitCode: &code}
}

func (d *SentinelDriver) Observe(ctx context.Context, r Resource, receipt Receipt) (Observation, error) {
	if r.ID != sentinelResource {
		return d.observeEarlier(r, receipt)
	}
	o := Observation{Provider: "sentinel", Identity: d.record(), Scope: "user"}
	record, err := d.readRecord()
	if err != nil {
		return Observation{Unknown: true, Provider: "sentinel", Scope: "user", Pending: err.Error()}, nil
	}
	release, note, blocked := d.target(ctx, record)
	o.Desired, o.ApplyBlocked = release.Commit, blocked
	if note != "" {
		o.Notes = append(o.Notes, note)
	}
	homes := d.homes(record)
	hosts, err := d.hosts(homes)
	if err != nil {
		return o, err
	}
	if len(hosts) == 0 {
		o.ApplyBlocked = strings.TrimSpace(o.ApplyBlocked + " Sentinel found no coding agent. Install Codex, Claude Code, Copilot CLI, Kiro or OpenCode, then apply again.")
	}
	if _, err := d.installer(d.checkout(), hosts, homes, ""); err != nil {
		o.ApplyBlocked = strings.TrimSpace(o.ApplyBlocked + " " + err.Error() + ".")
	}
	if current := d.homes(nil); current != homes {
		o.Notes = append(o.Notes, "A Sentinel folder variable changed after the install. Setup keeps the recorded values "+sentinelHomesText(homes)+". To move Sentinel, untick it and apply, then select it again.")
	}
	if err := sentinelKiroHome(d.Home, homes, hosts); err != nil {
		o.ApplyBlocked = strings.TrimSpace(o.ApplyBlocked + " " + err.Error())
	}
	if record == nil {
		return o, nil
	}
	if o.Fingerprint, err = digest("sentinel-installation"); err != nil {
		return o, err
	}
	if !record.Complete {
		switch {
		case receipt.Status == "in-progress" && receipt.OperationID == record.Operation:
			token, err := digest(record)
			o.Present, o.Pending = true, "the Sentinel "+record.Action+" was interrupted; resume runs the Sentinel installer again"
			o.ResourceResume = &ResourceResume{Operation: record.Operation, Token: token}
			return o, err
		case record.Action != "remove" && receipt.Ownership != "created":
			return Observation{Provider: "sentinel", Identity: d.record(), Desired: o.Desired, Scope: "user", ApplyBlocked: o.ApplyBlocked, Notes: o.Notes}, nil
		}
		o.Present, o.HealthIssue = true, "an earlier Sentinel "+record.Action+" did not finish; apply runs the Sentinel installer again"
		return o, nil
	}
	o.Present, o.CompletedOperation = true, record.Operation
	if d.belowFloor(record) {
		o.HealthIssue = "Sentinel " + sentinelName(d.installed(record)) + " is older than " + d.Floor.Tag + ", the oldest release that setup supports; repair installs " + o.Desired
		return o, nil
	}
	if receipt.OperationID == record.Operation && receipt.Status != "ready" && receipt.After.CompletedOperation != record.Operation {
		o.Desired = record.Commit
	}
	commit, err := d.verify(ctx, d.Query, d.checkout())
	switch {
	case err != nil:
		o.HealthIssue = err.Error()
		return o, nil
	case commit == "":
		o.HealthIssue = "the Sentinel checkout is missing; repair fetches the installed commit again"
		return o, nil
	case commit != record.Commit:
		o.HealthIssue = "the Sentinel checkout holds " + commit + ", and setup installed " + record.Commit + "; repair fetches the installed commit again"
		return o, nil
	case len(hosts) == 0:
		o.HealthIssue = "no coding agent to check"
		return o, nil
	}
	command, err := d.installer(d.checkout(), hosts, homes, "check")
	if err != nil {
		o.HealthIssue = err.Error()
		return o, nil
	}
	output, err := d.Query(ctx, command)
	for _, line := range strings.Split(string(output), "\n") {
		if strings.HasPrefix(line, "warning: ") {
			o.Notes = append(o.Notes, "Sentinel "+strings.TrimSpace(line))
		}
	}
	if err == nil {
		o.Healthy = true
		return o, nil
	}
	if code, ok := commandExitCode(err); ok && code == 1 {
		o.HealthIssue = sentinelFindings(output)
		return o, nil
	}
	return o, fmt.Errorf("Sentinel check failed: %w", err)
}

func sentinelKiroHome(home string, homes sentinelHomes, hosts []string) error {
	if !slices.Contains(hosts, "kiro") || homes.KiroHome == "" || kiroHome(home, homes.KiroHome) == filepath.Clean(homes.KiroHome) {
		return nil
	}
	return fmt.Errorf("Kiro ignores KIRO_HOME=%s and reads %s. Unset KIRO_HOME or set it to an absolute folder outside your home folder path, then apply again.", homes.KiroHome, kiroHome(home, homes.KiroHome))
}

func sentinelHomesText(homes sentinelHomes) string {
	values := []string{}
	for _, item := range []struct{ name, value string }{{"CODEX_HOME", homes.CodexHome}, {"CLAUDE_CONFIG_DIR", homes.ClaudeHome},
		{"COPILOT_HOME", homes.CopilotHome}, {"XDG_CONFIG_HOME", homes.ConfigHome}, {"KIRO_HOME", homes.KiroHome}} {
		if item.value == "" {
			item.value = "(not set)"
		}
		values = append(values, item.name+"="+item.value)
	}
	return strings.Join(values, ", ")
}

func sentinelFindings(output []byte) string {
	findings := []string{}
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "ok:") && !strings.HasPrefix(line, "warning: ") && len(findings) < 12 {
			findings = append(findings, line)
		}
	}
	if len(findings) == 0 {
		return "Sentinel check found differences"
	}
	return "Sentinel check: " + strings.Join(findings, "; ")
}

func (d *SentinelDriver) Apply(ctx context.Context, r Resource, op Operation, receipt Receipt) (Observation, error) {
	if r.ID != sentinelResource {
		return Observation{}, fmt.Errorf("%s only hands over earlier files; it cannot be installed", r.Name)
	}
	record, err := d.readRecord()
	if err != nil {
		return Observation{}, err
	}
	homes := d.homes(record)
	hosts, err := d.hosts(homes)
	if err != nil {
		return Observation{}, err
	}
	if len(hosts) == 0 {
		return Observation{}, errors.New("Sentinel found no coding agent")
	}
	if err := sentinelKiroHome(d.Home, homes, hosts); err != nil {
		return Observation{}, err
	}
	action := op.Action
	if action == "adopt" || action == "" {
		action = "install"
	}
	var release sentinelRelease
	switch {
	case (op.Action != "repair" || record != nil && d.belowFloor(record)) && op.Observed.Desired != "":
		release.Commit = op.Observed.Desired
		if latest, err := d.resolve(ctx); err == nil && latest.Commit == release.Commit {
			release = latest
		} else if record != nil && record.Commit == release.Commit {
			release = d.installed(record)
		} else if release.Commit == d.Floor.Commit {
			release = d.Floor
		}
	case record != nil:
		release = d.installed(record)
	default:
		return Observation{}, errors.New("Sentinel has no approved release to install")
	}
	if !gitCommit(release.Commit) {
		return Observation{}, fmt.Errorf("the approved Sentinel commit %q is not a commit", release.Commit)
	}
	intent := sentinelRecord{Schema: 1, Operation: receipt.OperationID, Action: action, Commit: release.Commit, Tag: release.Tag, Hosts: hosts, Homes: homes}
	if record != nil {
		intent.Hosts = sentinelUnion(record.Hosts, hosts)
	}
	if err := saveDocument(d.record(), intent); err != nil {
		return Observation{}, err
	}
	checkout, err := d.prepare(ctx, release.Commit)
	if err != nil {
		return Observation{}, err
	}
	command, err := d.installer(checkout, hosts, homes, "")
	if err != nil {
		return Observation{}, err
	}
	if _, err := d.Run(ctx, command); err != nil {
		return Observation{}, fmt.Errorf("the Sentinel installer failed: %w", err)
	}
	intent.Complete = true
	if err := saveDocument(d.record(), intent); err != nil {
		return Observation{}, err
	}
	o, err := d.Observe(ctx, r, receipt)
	o.Desired = release.Commit
	return o, err
}

func (d *SentinelDriver) Remove(ctx context.Context, r Resource, receipt Receipt) (Observation, error) {
	if r.ID != sentinelResource {
		return Observation{}, fmt.Errorf("%s has nothing to remove", r.Name)
	}
	record, err := d.readRecord()
	if err != nil {
		return Observation{}, err
	}
	homes := d.homes(record)
	current, err := d.hosts(homes)
	if err != nil {
		return Observation{}, err
	}
	release := d.Floor
	if record != nil && !d.belowFloor(record) {
		release = d.installed(record)
	}
	intent := sentinelRecord{Schema: 1, Operation: receipt.OperationID, Action: "remove", Commit: release.Commit, Tag: release.Tag, Hosts: current, Homes: homes}
	if record != nil {
		intent.Hosts = sentinelUnion(record.Hosts, current)
	}
	if err := saveDocument(d.record(), intent); err != nil {
		return Observation{}, err
	}
	if len(intent.Hosts) != 0 {
		checkout, err := d.prepare(ctx, release.Commit)
		if err != nil {
			return Observation{}, err
		}
		command, err := d.installer(checkout, intent.Hosts, homes, "remove")
		if err != nil {
			return Observation{}, err
		}
		if _, err := d.Run(ctx, command); err != nil {
			return Observation{}, fmt.Errorf("the Sentinel installer could not remove its files: %w", err)
		}
	}
	if err := os.RemoveAll(d.directory()); err != nil {
		return Observation{}, err
	}
	return d.Observe(ctx, r, receipt)
}

func (d *SentinelDriver) ResumeResource(ctx context.Context, r Resource, op Operation, receipt Receipt) (Observation, error) {
	record, err := d.readRecord()
	if err != nil {
		return Observation{}, err
	}
	if record == nil || record.Complete || record.Operation != receipt.OperationID {
		return Observation{}, errors.New("the saved Sentinel operation differs from the approved recovery")
	}
	if record.Action == "remove" {
		return d.Remove(ctx, r, receipt)
	}
	return d.Apply(ctx, r, Operation{Action: record.Action}, receipt)
}

func sentinelGit(platform NativePlatform, archives *ArchiveDriver) (string, error) {
	switch platform.OS {
	case "windows":
		return archives.CommandPath("tool.git", "git")
	case "darwin":
		if platform.Homebrew != nil {
			return filepath.Join(platform.Homebrew.Prefix, "bin", "git"), nil
		}
		return "/opt/homebrew/bin/git", nil
	}
	return "/usr/bin/git", nil
}
