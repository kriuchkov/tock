//go:build !darwin

package commands

import (
	"github.com/go-faster/errors"
	"github.com/spf13/cobra"
)

// runTray is unavailable on non-macOS platforms; the menu bar integration
// relies on the macOS status bar API.
func runTray(cmd *cobra.Command) error {
	return errors.New(text(cmd, "tray.unsupported"))
}

// ensureTrayRunning is a no-op on non-macOS platforms.
func ensureTrayRunning(*cobra.Command) {}

// trayAlreadyRunning is always false: no menu bar icon runs on non-macOS platforms.
func trayAlreadyRunning() bool { return false }

func installTrayAgent(cmd *cobra.Command) error {
	return errors.New(text(cmd, "tray.unsupported"))
}

func uninstallTrayAgent(cmd *cobra.Command) error {
	return errors.New(text(cmd, "tray.unsupported"))
}
