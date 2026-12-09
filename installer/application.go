package installer

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// NewNativeController is side-effect free. Folder discovery is separate so
// native lifecycle tests can exercise the real application in a disposable home.
func NewNativeController(repository, source, stateDirectory string, platform NativePlatform, folders ConfigFolders) (Controller, error) {
	target := platform.Context
	var controller Controller
	var err error
	if err := target.Validate(); err != nil {
		return controller, err
	}
	if !filepath.IsAbs(repository) || !filepath.IsAbs(stateDirectory) {
		return controller, errors.New("checkout and state directory must be absolute")
	}
	repository, err = resolveConfigPath(repository)
	if err != nil {
		return controller, err
	}
	bound, err := bindConfigDestination(filepath.Join(stateDirectory, "state.json"))
	if err != nil {
		return controller, err
	}
	stateDirectory = filepath.Dir(bound)
	catalog, err := DefaultCatalog()
	if err != nil {
		return controller, err
	}
	manifest, err := DefaultConfigManifest(catalog)
	if err != nil {
		return controller, err
	}
	pins, err := DefaultArchivePins(platform)
	if err != nil {
		return controller, err
	}
	archives := &ArchiveDriver{Directory: filepath.Join(stateDirectory, "packages"), Pins: pins, SelfUpdating: map[string]bool{}}
	for _, resource := range catalog.Resources {
		if resource.Bindings[target.OS].SelfUpdating {
			archives.SelfUpdating[resource.ID] = true
		}
	}
	archives.DpkgDeb = platform.DpkgDeb
	archives.WindowsRustLauncher = platform.WindowsRustLauncher
	configurations := &ConfigDriver{Catalog: catalog, Manifest: manifest, Target: target, Folders: folders, Repository: repository, Directory: stateDirectory}
	profiles := &ProfileDriver{Directory: stateDirectory, Windows: target.OS == "windows", Targets: map[string][]ProfileTarget{}}
	configTargets, err := manifest.Resolve(catalog, target, folders, repository, "config.starship")
	if err != nil {
		return controller, err
	}
	if len(configTargets) != 1 {
		return controller, errors.New("Starship requires exactly one configuration file")
	}
	var capabilities, released []string
	for _, capability := range catalog.Capabilities(target) {
		capabilities = append(capabilities, capability.ID)
	}
	reachable, err := catalog.Closure(capabilities, target)
	if err != nil {
		return controller, err
	}
	for id := range archives.Pins {
		if !slices.Contains(reachable, id) {
			released = append(released, id)
		}
	}
	err = configureShellProfiles(profiles, target, folders, archives, configTargets[0].Destination, nil, released, "")
	if err != nil {
		return controller, err
	}
	if err := configureTmuxProfiles(profiles, target, folders, repository, archives); err != nil {
		return controller, err
	}
	configureVSCodeSettings(profiles, target, folders)
	configureKiroSettings(profiles, target, folders, platform.Sentinel)
	configureT3Settings(profiles, folders, repository)
	profiles.recordIssue(gitSettingsResource, configureGitSettings(profiles, folders, repository, nil))
	windowsPowerShell := ""
	if target.OS == "windows" {
		windowsPowerShell, err = archives.CommandPath("tool.powershell", "pwsh")
		if err != nil {
			return controller, err
		}
	}
	if err := configureWindowsTerminal(profiles, target, folders, repository, windowsPowerShell); err != nil {
		return controller, err
	}
	statePath := filepath.Join(stateDirectory, "state.json")
	driver := &NativeDriver{Catalog: catalog, Context: target, Archives: archives, Configurations: configurations, Profiles: profiles, HomebrewIssue: platform.HomebrewIssue, APTIssue: platform.APTIssue,
		StatePath: statePath, session: newNativeSession(filepath.Join(stateDirectory, "native", "worker"))}
	driver.LinuxClipboard = platform.LinuxClipboard
	git, err := sentinelGit(platform, archives)
	if err != nil {
		return controller, err
	}
	shell := "/bin/bash"
	if target.OS == "windows" {
		shell = platform.WindowsPowerShell
	}
	driver.Sentinel = &SentinelDriver{Target: target, Home: folders.Home, Locations: platform.Sentinel, State: stateDirectory, Repository: sentinelRepository,
		Releases: sentinelReleases, Token: platform.GitHubToken, Floor: sentinelRelease{sentinelFloorTag, sentinelCommit},
		Git: git, Shell: shell, Run: driver.session.run, Query: querySentinel}
	archives.Run, archives.Query, archives.T3Home = driver.session.run, querySentinel, filepath.Join(folders.Home, ".t3")
	driver.Desktop = &DesktopDriver{Target: target, Folders: folders, Directory: stateDirectory, Archives: archives, PowerShell: platform.WindowsPowerShell, Run: driver.session.run}
	driver.Fonts = &FontDriver{Target: target, Folders: folders, Directory: stateDirectory, Archives: archives, PowerShell: platform.WindowsPowerShell, Run: driver.session.run, FontMatch: "/usr/bin/fc-match", FontCache: "/usr/bin/fc-cache"}
	node, err := archives.CommandPath("tool.node", "node")
	if err != nil {
		return controller, err
	}
	driver.NPM = configureNpm(catalog, target, stateDirectory, node, platform.SystemCommandDirectories, driver.session.run)
	pythonCommand := "python3"
	if target.OS == "windows" {
		pythonCommand = "python"
	}
	archives.Python, err = archives.CommandPath("tool.python", pythonCommand)
	if err != nil {
		return controller, err
	}
	driver.Brew, err = configureHomebrew(platform, folders.Home, catalog, driver.session)
	if err != nil {
		return controller, err
	}
	driver.Homebrew, err = configureHomebrewBootstrap(platform, folders, driver.session)
	if err != nil {
		return controller, err
	}
	driver.ApplePrerequisites, err = configureMacOSPrerequisites(platform)
	if err != nil {
		return controller, err
	}
	driver.AppleCLT, err = configureAppleCLT(platform, folders, driver.session)
	if err != nil {
		return controller, err
	}
	if target.OS == "linux" {
		driver.APT, err = configureLinuxAPT(platform.APT, catalog, driver.session, target.Arch)
		if err != nil {
			return controller, err
		}
		driver.KeyboardAccess = configureKeyboardAccess(platform.APT, platform.APTIssue, stateDirectory, driver.session)
	}
	driver.WindowsVendor, err = configureWindowsVendor(platform, driver.session)
	if err != nil {
		return controller, err
	}
	driver.WindowsVendorIssue = platform.WindowsVendorIssue
	driver.WindowsApps, err = configureWindowsApps(platform, folders, driver.session)
	if err != nil {
		return controller, err
	}
	driver.BuildTools, err = configureWindowsBuildTools(platform, driver.session)
	if err != nil {
		return controller, err
	}
	driver.NvimSync, err = configureNvimSync(repository, stateDirectory, platform, folders, catalog, archives, driver.session)
	if err != nil {
		return controller, err
	}
	if driver.BuildTools != nil {
		driver.NvimSync.Run = withCompilerEnvironment(driver.BuildTools.CompilerEnvironment, driver.session.run)
	}
	driver.shellSelection = func(selected []string, receipt Receipt) (*ProfileDriver, error) {
		bound := &ProfileDriver{Directory: profiles.Directory, Windows: profiles.Windows, Targets: map[string][]ProfileTarget{}}
		npmDirectories := npmCommandDirectories(catalog, target, driver.NPM, selected)
		npmPrefix := ""
		if len(npmDirectories) > 0 {
			npmPrefix = driver.NPM.Prefix
		}
		err := configureShellProfiles(bound, target, folders, archives, configTargets[0].Destination, selected, released, npmPrefix, append(homebrewCommandDirectories(platform, catalog, selected), npmDirectories...)...)
		if err == nil && target.OS != "windows" {
			bound.recordIssue("integration.shells", retainBashLoginTarget(bound, folders.Home, receipt))
		}
		if err == nil {
			err = configureTmuxProfiles(bound, target, folders, repository, archives)
		}
		configureVSCodeSettings(bound, target, folders)
		configureKiroSettings(bound, target, folders, platform.Sentinel)
		configureT3Settings(bound, folders, repository)
		if err == nil {
			bound.recordIssue(gitSettingsResource, configureGitSettings(bound, folders, repository, selected))
		}
		if err == nil {
			err = configureWindowsTerminal(bound, target, folders, repository, windowsPowerShell)
		}
		return bound, err
	}
	return Controller{Catalog: catalog, Context: target, Source: source, Home: folders.Home, StatePath: statePath, Driver: driver}, nil
}

func shellLiteral(s string) string      { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
func powershellLiteral(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func DiscoverStateDirectory(target Context, folders ConfigFolders) (string, error) {
	root := os.Getenv("XDG_STATE_HOME")
	if target.OS == "windows" {
		root = folders.LocalAppData
	} else if root == "" {
		root = filepath.Join(folders.Home, ".local", "state")
	}
	if !filepath.IsAbs(root) || filepath.Clean(root) != root || strings.ContainsAny(root, "\x00\r\n") {
		return "", errors.New("installer state folder must be an absolute canonical path")
	}
	return filepath.Join(root, "dotfiles"), nil
}
