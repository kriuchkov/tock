package insights_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kriuchkov/tock/internal/app/insights"
	"github.com/kriuchkov/tock/internal/core/models"
)

func TestRunningSnapshotAcrossWeekAndYear(t *testing.T) {
	start := time.Date(2023, time.December, 31, 23, 30, 0, 0, time.Local)
	now := time.Date(2024, time.January, 1, 0, 45, 0, 0, time.Local)
	finishedStart := time.Date(2023, time.December, 31, 21, 0, 0, 0, time.Local)
	finishedEnd := finishedStart.Add(30 * time.Minute)
	invalidEnd := start.Add(-time.Minute)
	activities := []models.Activity{
		{Project: "running", StartTime: start},
		{Project: "finished", StartTime: finishedStart, EndTime: &finishedEnd},
		{Project: "future", StartTime: now.Add(time.Minute)},
		{Project: "invalid", StartTime: start, EndTime: &invalidEnd},
	}

	daily := insights.BuildDailyReports(activities, now)
	require.Len(t, daily, 2)
	require.Contains(t, daily, "2023-12-31")
	require.Contains(t, daily, "2024-01-01")
	assert.Equal(t, time.Hour, daily["2023-12-31"].TotalDuration)
	assert.Equal(t, 30*time.Minute, daily["2023-12-31"].ByProject["running"].Duration)
	assert.Equal(t, 30*time.Minute, daily["2023-12-31"].ByProject["finished"].Duration)
	assert.NotContains(t, daily["2023-12-31"].ByProject, "invalid")
	assert.Equal(t, 45*time.Minute, daily["2024-01-01"].TotalDuration)
	assert.Equal(t, 45*time.Minute, daily["2024-01-01"].ByProject["running"].Duration)
	assert.NotContains(t, daily["2024-01-01"].ByProject, "future")
	require.Len(t, daily["2024-01-01"].Activities, 1)
	assert.Nil(t, daily["2024-01-01"].Activities[0].EndTime)
	assert.Nil(t, activities[0].EndTime)

	weekly := insights.BuildWeeklyActivityData(daily, now)
	assert.Equal(t, time.Hour, weekly.PreviousWeekDurations[6])
	assert.Equal(t, 45*time.Minute, weekly.CurrentWeekDurations[0])
	assert.Equal(t, 45*time.Minute, weekly.CurrentWeekTotal)

	previousYear := insights.BuildMonthlyReports(activities, 2023, now)
	currentYear := insights.BuildMonthlyReports(activities, 2024, now)
	require.Contains(t, previousYear, time.December)
	require.Contains(t, currentYear, time.January)
	assert.Equal(t, time.Hour, previousYear[time.December].TotalDuration)
	assert.Equal(t, 45*time.Minute, currentYear[time.January].TotalDuration)
	assert.Equal(t, 45*time.Minute, currentYear[time.January].ByProject["running"].Duration)
}

func TestRunningSnapshotBoundaryAndDistantDates(t *testing.T) {
	start := time.Date(2045, time.January, 1, 23, 0, 0, 0, time.Local)
	midnight := time.Date(2045, time.January, 2, 0, 0, 0, 0, time.Local)
	activity := models.Activity{Project: "running", StartTime: start}

	atBoundary := insights.BuildDailyReports([]models.Activity{activity}, midnight)
	require.Len(t, atBoundary, 1)
	require.Contains(t, atBoundary, "2045-01-01")
	assert.Equal(t, midnight.Sub(start), atBoundary["2045-01-01"].TotalDuration)
	assert.NotContains(t, atBoundary, "2045-01-02")

	now := time.Date(2045, time.January, 4, 1, 15, 0, 0, time.Local)
	daily := insights.BuildDailyReports([]models.Activity{activity}, now)
	require.Len(t, daily, 4)
	for _, key := range []string{"2045-01-01", "2045-01-02", "2045-01-03", "2045-01-04"} {
		require.Contains(t, daily, key)
	}
	jan3, jan4 := midnight.AddDate(0, 0, 1), midnight.AddDate(0, 0, 2)
	assert.Equal(t, midnight.Sub(start), daily["2045-01-01"].TotalDuration)
	assert.Equal(t, jan3.Sub(midnight), daily["2045-01-02"].TotalDuration)
	assert.Equal(t, jan4.Sub(jan3), daily["2045-01-03"].TotalDuration)
	assert.Equal(t, now.Sub(jan4), daily["2045-01-04"].TotalDuration)
	assert.Equal(t, now.Sub(jan4), daily["2045-01-04"].ByProject["running"].Duration)
	assert.Empty(t, insights.BuildDailyReports([]models.Activity{activity}, start))
	assert.Empty(t, insights.BuildDailyReports([]models.Activity{activity}, start.Add(-time.Minute)))
}
