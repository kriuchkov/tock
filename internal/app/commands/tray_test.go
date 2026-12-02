package commands

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunTrayCmd_DisabledByDefault(t *testing.T) {
	cmd := newTestCLICommand(&stubActivityResolver{})

	var out bytes.Buffer
	cmd.SetOut(&out)

	// With the default (empty) config, tray.enabled is false, so the command
	// must not attempt to launch the menu bar loop and just prints a hint.
	err := runTrayCmd(cmd)
	require.NoError(t, err)
	assert.Contains(t, out.String(), "disabled")
}

func TestRunTrayStatus(t *testing.T) {
	// The tray lock lives in HOME; a fresh one has no tray holding it.
	t.Setenv("HOME", t.TempDir())

	cmd := newTestCLICommand(&stubActivityResolver{})
	var out bytes.Buffer
	cmd.SetOut(&out)

	require.NoError(t, runTrayStatus(cmd, true))
	assert.JSONEq(t, `{"enabled": false, "running": false}`, out.String())

	getRuntime(cmd).Config.Tray.Enabled = true
	out.Reset()
	require.NoError(t, runTrayStatus(cmd, true))
	assert.JSONEq(t, `{"enabled": true, "running": false}`, out.String())

	out.Reset()
	require.NoError(t, runTrayStatus(cmd, false))
	assert.Equal(t, "Menu bar icon: enabled, not running\n", out.String())
}
