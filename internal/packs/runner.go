package packs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"aether/internal/platform"
)

// CLIName is the helper that owns applying packs to the live desktop.
const CLIName = "omarchy-wallpaper-pack"

// Available reports whether pack management is usable on this machine. Aether
// runs standalone on desktops that have no Omarchy shell, so every pack feature
// is gated on this rather than assumed.
func Available() bool {
	return platform.CommandExists(CLIName)
}

// Outputs returns the connected display output names (e.g. DP-2, HDMI-A-2).
// It asks the CLI rather than shelling out to hyprctl directly so that both
// tools always agree on what an "output" is.
func Outputs() ([]string, error) {
	if !Available() {
		return nil, fmt.Errorf("%s not found in PATH", CLIName)
	}
	out, err := platform.RunSync(CLIName, "outputs")
	if err != nil {
		return nil, fmt.Errorf("%s outputs: %w", CLIName, err)
	}

	var names []string
	for _, line := range strings.Split(out, "\n") {
		if name := strings.TrimSpace(line); name != "" {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("%s reported no outputs", CLIName)
	}
	return names, nil
}

// Active reports the pack and scene currently applied to the desktop. Both are
// empty when no pack is active, which is a normal state rather than an error.
func Active() (pack string, scene string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", ""
	}
	stateDir := filepath.Join(home, ".local", "state", "omarchy", "current")

	if target, err := os.Readlink(filepath.Join(stateDir, "pack")); err == nil {
		pack = filepath.Base(filepath.Clean(target))
	}
	if data, err := os.ReadFile(filepath.Join(stateDir, "pack.scene")); err == nil {
		scene = strings.TrimSpace(string(data))
	}
	return pack, scene
}

// Apply activates a pack, optionally at a specific scene.
//
// This delegates to the CLI on purpose. The CLI applies the pack's blueprint
// before its scene (a blueprint also sets a wallpaper, so the other order wipes
// the per-output images) and waits out the background-plugin's asynchronous
// clear of pack state before writing new symlinks. Reimplementing either of
// those here would mean maintaining that ordering in two places.
func Apply(pack, scene string, withTheme bool) error {
	if !Available() {
		return fmt.Errorf("%s not found in PATH", CLIName)
	}
	if err := validName(pack); err != nil {
		return err
	}

	args := []string{"use", pack}
	if scene != "" {
		args = append(args, scene)
	}
	if !withTheme {
		args = append(args, "--no-theme")
	}

	if out, err := platform.RunSync(CLIName, args...); err != nil {
		msg := strings.TrimSpace(out)
		if msg == "" {
			return fmt.Errorf("%s %s: %w", CLIName, strings.Join(args, " "), err)
		}
		return fmt.Errorf("%s: %s", CLIName, msg)
	}
	return nil
}
