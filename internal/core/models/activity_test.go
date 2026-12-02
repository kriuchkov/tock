package models_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kriuchkov/tock/internal/core/models"
)

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		name string
		d    time.Duration
		want string
	}{
		{name: "zero", d: 0, want: "00:00:00"},
		{name: "under an hour", d: 45 * time.Minute, want: "00:45:00"},
		{name: "over a day", d: 25*time.Hour + 5*time.Minute, want: "25:05:00"},
		{name: "rounds sub-second remainder", d: 90*time.Second + 700*time.Millisecond, want: "00:01:31"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, models.FormatDuration(tt.d))
		})
	}
}

func TestReportEntry_MarshalJSONAddsKey(t *testing.T) {
	start := time.Date(2026, time.March, 14, 9, 0, 0, 0, time.UTC)
	end := start.Add(90 * time.Minute)
	entry := models.ReportEntry{
		Key: "2026-03-14-02",
		Activity: models.Activity{
			Description: "review",
			Project:     "tock",
			StartTime:   start,
			EndTime:     &end,
			Notes:       "[[Daily]]",
			Tags:        []string{"api"},
			UID:         "hidden",
		},
	}

	data, err := json.Marshal(entry)
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"key": "2026-03-14-02",
		"description": "review",
		"project": "tock",
		"start_time": "2026-03-14T09:00:00Z",
		"end_time": "2026-03-14T10:30:00Z",
		"notes": "[[Daily]]",
		"tags": ["api"],
		"duration": "01:30:00"
	}`, string(data))
}
