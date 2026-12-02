package commands

import (
	"context"
	"encoding/json"
	"io"

	"github.com/go-faster/errors"

	"github.com/kriuchkov/tock/internal/core/models"
	"github.com/kriuchkov/tock/internal/core/ports"
)

func writeJSONTo(w io.Writer, value any) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return errors.Wrap(err, "encode json")
	}
	return nil
}

// keyedEntries pairs activities with the DATE-INDEX keys that edit, note, tag and remove take.
func keyedEntries(ctx context.Context, svc ports.ActivityResolver, activities []models.Activity) ([]models.ReportEntry, error) {
	keys, err := svc.Keys(ctx, activities)
	if err != nil {
		return nil, errors.Wrap(err, "number activities")
	}
	report := models.Report{Activities: activities, Keys: keys}
	return report.Entries(), nil
}

// writeKeyedJSONTo writes activities as a JSON array, each with its key.
func writeKeyedJSONTo(ctx context.Context, w io.Writer, svc ports.ActivityResolver, activities []models.Activity) error {
	entries, err := keyedEntries(ctx, svc, activities)
	if err != nil {
		return err
	}
	return writeJSONTo(w, entries)
}

// writeKeyedActivityJSONTo writes one activity as JSON with its key.
func writeKeyedActivityJSONTo(ctx context.Context, w io.Writer, svc ports.ActivityResolver, activity models.Activity) error {
	entries, err := keyedEntries(ctx, svc, []models.Activity{activity})
	if err != nil {
		return err
	}
	return writeJSONTo(w, entries[0])
}
