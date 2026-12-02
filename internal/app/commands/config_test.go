package commands

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunConfigCmdJSONFileBackend(t *testing.T) {
	cmd := newTestCLICommand(&stubActivityResolver{})
	rt := getRuntime(cmd)
	rt.Backend = "file"
	rt.ConfigFile = "/home/me/.config/tock/tock.yaml"
	rt.DataPath = "/home/me/.tock.txt"
	rt.NotesPath = "/home/me/.tock/notes"
	rt.RemindersPath = "/home/me/.tock/reminders.yaml"

	var out bytes.Buffer
	cmd.SetOut(&out)
	require.NoError(t, runConfigCmd(cmd, true))

	var payload map[string]string
	require.NoError(t, json.Unmarshal(out.Bytes(), &payload))
	assert.Equal(t, map[string]string{
		"version":        version,
		"backend":        "file",
		"config_file":    "/home/me/.config/tock/tock.yaml",
		"data_path":      "/home/me/.tock.txt",
		"notes_path":     "/home/me/.tock/notes",
		"reminders_path": "/home/me/.tock/reminders.yaml",
	}, payload)
}

func TestRunConfigCmdJSONSqliteHasNoSidecarPaths(t *testing.T) {
	cmd := newTestCLICommand(&stubActivityResolver{})
	rt := getRuntime(cmd)
	rt.Backend = "sqlite"
	rt.ConfigFile = "/home/me/.config/tock/tock.yaml"
	rt.DataPath = "/home/me/.tock.db"

	var out bytes.Buffer
	cmd.SetOut(&out)
	require.NoError(t, runConfigCmd(cmd, true))

	var payload map[string]string
	require.NoError(t, json.Unmarshal(out.Bytes(), &payload))
	assert.Equal(t, map[string]string{
		"version":        version,
		"backend":        "sqlite",
		"config_file":    "/home/me/.config/tock/tock.yaml",
		"data_path":      "/home/me/.tock.db",
		"notes_path":     "",
		"reminders_path": "",
	}, payload)
}

func TestRunConfigCmdPrintsAlignedLines(t *testing.T) {
	cmd := newTestCLICommand(&stubActivityResolver{})
	rt := getRuntime(cmd)
	rt.Backend = "sqlite"
	rt.ConfigFile = "/home/me/.config/tock/tock.yaml"
	rt.DataPath = "/home/me/.tock.db"

	var out bytes.Buffer
	cmd.SetOut(&out)
	require.NoError(t, runConfigCmd(cmd, false))

	assert.Equal(t, "Version:        "+version+"\n"+
		"Backend:        sqlite\n"+
		"Config file:    /home/me/.config/tock/tock.yaml\n"+
		"Data path:      /home/me/.tock.db\n"+
		"Notes path:     (none)\n"+
		"Reminders path: (none)\n", out.String())
}
