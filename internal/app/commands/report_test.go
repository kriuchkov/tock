package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kriuchkov/tock/internal/core/models"
)

func TestRunReportCmdBuildsFilterAndWritesToCommandOutput(t *testing.T) {
	service := &stubActivityResolver{
		getReportFn: func(_ context.Context, filter models.ActivityFilter) (*models.Report, error) {
			require.NotNil(t, filter.FromDate)
			require.NotNil(t, filter.ToDate)
			require.NotNil(t, filter.Project)
			require.NotNil(t, filter.Description)

			expectedStart := time.Date(2026, time.March, 14, 0, 0, 0, 0, time.Local)
			assert.Equal(t, expectedStart, *filter.FromDate)
			assert.Equal(t, expectedStart.AddDate(0, 0, 1), *filter.ToDate)
			assert.Equal(t, "tock", *filter.Project)
			assert.Equal(t, "cleanup", *filter.Description)

			return &models.Report{TotalDuration: 90 * time.Minute}, nil
		},
	}

	cmd := newTestCLICommand(service)
	var out bytes.Buffer
	cmd.SetOut(&out)

	err := runReportCmd(cmd, &reportOptions{
		dateFilterFlags: dateFilterFlags{Date: "2026-03-14"},
		Project:         "tock",
		Description:     "cleanup",
		TotalOnly:       true,
	})
	require.NoError(t, err)
	assert.Equal(t, "1h 30m\n", out.String())
}

func TestRunReportCmdPrintsReportKeys(t *testing.T) {
	start := time.Date(2026, time.November, 7, 9, 0, 0, 0, time.Local)
	alphaEnd := start.Add(time.Hour)
	betaEnd := start.Add(30 * time.Minute)
	alpha := models.Activity{Project: "Day", Description: "alpha", StartTime: start, EndTime: &alphaEnd}
	beta := models.Activity{Project: "Day", Description: "beta", StartTime: start, EndTime: &betaEnd}

	service := &stubActivityResolver{
		getReportFn: func(context.Context, models.ActivityFilter) (*models.Report, error) {
			return &models.Report{
				Activities: []models.Activity{alpha, beta},
				Keys:       []string{"2026-11-07-02", "2026-11-07-03"},
				ByProject: map[string]models.ProjectReport{
					"Day": {ProjectName: "Day", Activities: []models.Activity{alpha, beta}},
				},
			}, nil
		},
	}

	cmd := newTestCLICommand(service)
	var out bytes.Buffer
	cmd.SetOut(&out)

	require.NoError(t, runReportCmd(cmd, &reportOptions{}))
	assert.Contains(t, out.String(), "[2026-11-07-02] 09:00 - 10:00 (1h 0m) | alpha")
	assert.Contains(t, out.String(), "[2026-11-07-03] 09:00 - 09:30 (0h 30m) | beta")
}

func TestRunReportCmdJSONUsesCommandWriter(t *testing.T) {
	end := time.Date(2026, time.March, 14, 11, 0, 0, 0, time.Local)
	service := &stubActivityResolver{
		getReportFn: func(context.Context, models.ActivityFilter) (*models.Report, error) {
			return &models.Report{Activities: []models.Activity{{
				Project:     "tock",
				Description: "refactor",
				StartTime:   time.Date(2026, time.March, 14, 10, 0, 0, 0, time.Local),
				EndTime:     &end,
			}}}, nil
		},
	}

	cmd := newTestCLICommand(service)
	var out bytes.Buffer
	cmd.SetOut(&out)

	err := runReportCmd(cmd, &reportOptions{JSONOutput: true})
	require.NoError(t, err)
	assert.Contains(t, out.String(), "\"project\": \"tock\"")
	assert.Contains(t, out.String(), "\"description\": \"refactor\"")
}

func TestRunReportCmdJSONAddsKeys(t *testing.T) {
	// An entry that started the evening before is clipped to the day but keeps its own key.
	dayStart := time.Date(2026, time.March, 14, 0, 0, 0, 0, time.Local)
	overnightEnd := dayStart.Add(time.Hour)
	reviewEnd := dayStart.Add(10 * time.Hour)
	service := &stubActivityResolver{
		getReportFn: func(context.Context, models.ActivityFilter) (*models.Report, error) {
			return &models.Report{
				Activities: []models.Activity{
					{Project: "tock", Description: "overnight", StartTime: dayStart, EndTime: &overnightEnd},
					{
						Project: "tock", Description: "review", StartTime: dayStart.Add(9 * time.Hour), EndTime: &reviewEnd,
						Notes: "[[Daily]]", Tags: []string{"api"},
					},
				},
				Keys: []string{"2026-03-13-01", "2026-03-14-01"},
			}, nil
		},
	}

	cmd := newTestCLICommand(service)
	var out bytes.Buffer
	cmd.SetOut(&out)

	require.NoError(t, runReportCmd(cmd, &reportOptions{JSONOutput: true}))

	var entries []map[string]any
	require.NoError(t, json.Unmarshal(out.Bytes(), &entries))
	require.Len(t, entries, 2)
	assert.Equal(t, "2026-03-13-01", entries[0]["key"])
	assert.Equal(t, "2026-03-14-01", entries[1]["key"])
	for _, field := range []string{"description", "project", "start_time", "end_time", "notes", "tags", "duration"} {
		assert.Contains(t, entries[1], field)
	}
	assert.Equal(t, "01:00:00", entries[1]["duration"])
}

func TestRunReportCmdJSONEmptyIsArray(t *testing.T) {
	service := &stubActivityResolver{
		getReportFn: func(context.Context, models.ActivityFilter) (*models.Report, error) {
			return &models.Report{}, nil
		},
	}

	cmd := newTestCLICommand(service)
	var out bytes.Buffer
	cmd.SetOut(&out)

	require.NoError(t, runReportCmd(cmd, &reportOptions{JSONOutput: true}))
	assert.JSONEq(t, `[]`, out.String())
}

func TestRunReportCmdJSONSummaryGroupsByProjectSortedAndFormatted(t *testing.T) {
	service := &stubActivityResolver{
		getReportFn: func(context.Context, models.ActivityFilter) (*models.Report, error) {
			return &models.Report{
				TotalDuration: 26*time.Hour + 30*time.Minute + 30*time.Second,
				ByProject: map[string]models.ProjectReport{
					"tock":    {ProjectName: "tock", Duration: 90*time.Minute + 30*time.Second},
					"billing": {ProjectName: "billing", Duration: 25 * time.Hour},
				},
			}, nil
		},
	}

	cmd := newTestCLICommand(service)
	var out bytes.Buffer
	cmd.SetOut(&out)

	err := runReportCmd(cmd, &reportOptions{JSONOutput: true, Summary: true})
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"projects": [
			{"project": "billing", "duration": "25:00:00"},
			{"project": "tock", "duration": "01:30:30"}
		],
		"total": "26:30:30"
	}`, out.String())
}

func TestRunReportCmdBuildsInclusiveDateRange(t *testing.T) {
	service := &stubActivityResolver{
		getReportFn: func(_ context.Context, filter models.ActivityFilter) (*models.Report, error) {
			require.NotNil(t, filter.FromDate)
			require.NotNil(t, filter.ToDate)
			assert.Equal(t, time.Date(2026, time.April, 1, 0, 0, 0, 0, time.Local), *filter.FromDate)
			assert.Equal(t, time.Date(2026, time.April, 16, 0, 0, 0, 0, time.Local), *filter.ToDate)

			return &models.Report{TotalDuration: 8 * time.Hour}, nil
		},
	}

	cmd := newTestCLICommand(service)
	var out bytes.Buffer
	cmd.SetOut(&out)

	err := runReportCmd(cmd, &reportOptions{
		dateFilterFlags: dateFilterFlags{From: "2026-04-01", To: "2026-04-15"},
		TotalOnly:       true,
	})
	require.NoError(t, err)
	assert.Equal(t, "8h 0m\n", out.String())
}
