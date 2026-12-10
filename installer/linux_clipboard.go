package installer

import "os"

type LinuxClipboardCapability struct {
	Wayland bool
	X11     bool
	Tmux    bool
}

func DiscoverLinuxClipboardCapability() LinuxClipboardCapability {
	return LinuxClipboardCapability{Wayland: os.Getenv("WAYLAND_DISPLAY") != "", X11: os.Getenv("DISPLAY") != "", Tmux: os.Getenv("TMUX") != ""}
}

func (c LinuxClipboardCapability) Disclosures() []string {
	switch {
	case c.Wayland:
		return []string{"Wayland clipboard round-trip in the runtime session (not exercised by installer checks)"}
	case c.X11:
		return []string{"X11 clipboard round-trip in the runtime session (not exercised by installer checks)"}
	case c.Tmux:
		return []string{"headless tmux/terminal clipboard transport (no graphical display advertised; verify OSC 52 in the actual terminal)"}
	default:
		return []string{"headless terminal clipboard transport (no graphical display advertised; verify OSC 52 or a runtime bridge in the actual terminal)"}
	}
}
