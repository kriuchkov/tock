package activity_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/kriuchkov/tock/internal/core/models"
	"github.com/kriuchkov/tock/internal/core/ports"
	portsmocks "github.com/kriuchkov/tock/internal/core/ports/mocks"
	"github.com/kriuchkov/tock/internal/services/activity"
)

// keyedDay is a day with an entry that started the evening before and one still running.
func keyedDay(t *testing.T) (ports.ActivityResolver, time.Time, []models.Activity) {
	t.Helper()
	repo := portsmocks.NewMockActivityRepository(t)

	day := time.Date(2026, time.March, 14, 0, 0, 0, 0, time.Local)
	overnight := day.Add(-time.Hour)
	morning := day.Add(9 * time.Hour)
	stored := []models.Activity{
		{Project: "overnight", StartTime: overnight, EndTime: endedAt(overnight, 2*time.Hour)},
		{Project: "morning", StartTime: morning, EndTime: endedAt(morning, time.Hour)},
		{Project: "running", StartTime: day.Add(11 * time.Hour)},
	}
	// Every range gets everything: keys must number by start day whatever else a range returns.
	repo.EXPECT().Find(mock.Anything, mock.Anything).Return(stored, nil)

	return activity.NewService(repo, nil), day, stored
}

func TestService_Keys_ResolveThroughGetByKey(t *testing.T) {
	svc, day, stored := keyedDay(t)
	ctx := context.Background()

	targets := []models.Activity{stored[2], stored[0], stored[1]}
	keys, err := svc.Keys(ctx, targets)
	require.NoError(t, err)
	assert.Equal(t, []string{"2026-03-14-02", "2026-03-13-01", "2026-03-14-01"}, keys)

	for i, key := range keys {
		got, getErr := svc.GetByKey(ctx, key)
		require.NoError(t, getErr)
		assert.Equal(t, targets[i].Project, got.Project)
		assert.True(t, got.StartTime.Equal(targets[i].StartTime))
	}

	unknown, err := svc.Keys(ctx, []models.Activity{{Project: "never saved", StartTime: day.Add(15 * time.Hour)}})
	require.NoError(t, err)
	assert.Equal(t, []string{""}, unknown)

	none, err := svc.Keys(ctx, nil)
	require.NoError(t, err)
	assert.Empty(t, none)
}

func TestService_GetReport_ClippedKeysResolveThroughGetByKey(t *testing.T) {
	svc, day, stored := keyedDay(t)
	ctx := context.Background()

	to := day.AddDate(0, 0, 1)
	report, err := svc.GetReport(ctx, models.ActivityFilter{FromDate: &day, ToDate: &to})
	require.NoError(t, err)
	require.Len(t, report.Activities, len(stored))
	require.Len(t, report.Keys, len(stored))
	assert.True(t, report.Activities[0].StartTime.Equal(day), "the overnight entry is clipped to the day")
	assert.Equal(t, "2026-03-13-01", report.Keys[0], "but keyed by the day it started")

	for i, key := range report.Keys {
		got, getErr := svc.GetByKey(ctx, key)
		require.NoError(t, getErr)
		assert.Equal(t, stored[i].Project, got.Project)
		assert.True(t, got.StartTime.Equal(stored[i].StartTime))
	}
}
