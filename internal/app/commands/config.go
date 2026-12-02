package commands

import (
	"fmt"
	"text/tabwriter"

	"github.com/go-faster/errors"
	"github.com/spf13/cobra"
)

type configOutput struct {
	Version       string `json:"version"`
	Backend       string `json:"backend"`
	ConfigFile    string `json:"config_file"`
	DataPath      string `json:"data_path"`
	NotesPath     string `json:"notes_path"`
	RemindersPath string `json:"reminders_path"`
}

func NewConfigCmd() *cobra.Command {
	var jsonOutput bool

	cmd := &cobra.Command{
		Use:   cmdConfig,
		Short: defaultText("config.short"),
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runConfigCmd(cmd, jsonOutput)
		},
	}

	cmd.Flags().BoolVar(&jsonOutput, "json", false, defaultText("config.flag.json"))
	return cmd
}

func runConfigCmd(cmd *cobra.Command, jsonOutput bool) error {
	rt := getRuntime(cmd)
	out := configOutput{
		Version:       version,
		Backend:       rt.Backend,
		ConfigFile:    rt.ConfigFile,
		DataPath:      rt.DataPath,
		NotesPath:     rt.NotesPath,
		RemindersPath: rt.RemindersPath,
	}

	if jsonOutput {
		return writeJSONTo(cmd.OutOrStdout(), out)
	}

	rows := []struct {
		key   string
		value string
	}{
		{"config.label.version", out.Version},
		{"config.label.backend", out.Backend},
		{"config.label.config_file", out.ConfigFile},
		{"config.label.data_path", out.DataPath},
		{"config.label.notes_path", out.NotesPath},
		{"config.label.reminders_path", out.RemindersPath},
	}

	w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 1, ' ', 0)
	for _, row := range rows {
		value := row.value
		if value == "" {
			value = text(cmd, "config.value.none")
		}
		_, _ = fmt.Fprintf(w, "%s:\t%s\n", text(cmd, row.key), value)
	}

	if err := w.Flush(); err != nil {
		return errors.Wrap(err, "flush config table")
	}
	return nil
}
