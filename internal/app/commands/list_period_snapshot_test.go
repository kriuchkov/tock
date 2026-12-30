package commands

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kriuchkov/tock/internal/core/models"
)

func TestPeriodBucketsRunningAcrossWeekBoundary(t *testing.T) {
	start := time.Date(2023, time.December, 31, 23, 30, 0, 0, time.Local)
	now := time.Date(2024, time.January, 1, 0, 45, 0, 0, time.Local)
	activities := []models.Activity{{Project: "running", StartTime: start}}

	for _, tc := range []struct {
		name   string
		period listPeriod
		anchor time.Time
		want   time.Duration
	}{
		{"previous week", periodWeekly, start, 30 * time.Minute},
		{"current week", periodWeekly, now, 45 * time.Minute},
		{"previous month", periodMonthly, start, 30 * time.Minute},
		{"current month", periodMonthly, now, 45 * time.Minute},
		{"previous year", periodYearly, start, 30 * time.Minute},
		{"current year", periodYearly, now, 45 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			buckets, total := buildPeriodBuckets(tc.period, tc.anchor, activities, now)
			require.Len(t, buckets, 1)
			assert.Equal(t, tc.want, total)
			assert.Equal(t, tc.want, buckets[0].total)
			require.Len(t, buckets[0].projects, 1)
			assert.Equal(t, tc.want, buckets[0].projects[0].Duration)
		})
	}
}
