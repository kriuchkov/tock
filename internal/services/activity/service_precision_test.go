package activity_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	coreErrors "github.com/kriuchkov/tock/internal/core/errors"
	"github.com/kriuchkov/tock/internal/core/models"
	"github.com/kriuchkov/tock/internal/core/ports"
	"github.com/kriuchkov/tock/internal/services/activity"
)

// memoryRepo keeps activities exactly as saved, like sqlite. It matches entries by start time.
type memoryRepo struct {
	activities []models.Activity
}

func (r *memoryRepo) Save(_ context.Context, activity models.Activity) error {
	for i := range r.activities {
		if r.activities[i].StartTime.Equal(activity.StartTime) {
			r.activities[i] = activity
			return nil
		}
	}
	r.activities = append(r.activities, activity)
	return nil
}

func (r *memoryRepo) FindLast(_ context.Context) (*models.Activity, error) {
	if len(r.activities) == 0 {
		return nil, coreErrors.ErrActivityNotFound
	}
	return &r.activities[len(r.activities)-1], nil
}

// Find honours only IsRunning, which is all these tests filter by.
func (r *memoryRepo) Find(_ context.Context, filter models.ActivityFilter) ([]models.Activity, error) {
	var found []models.Activity
	for _, activity := range r.activities {
		if filter.IsRunning != nil && *filter.IsRunning != (activity.EndTime == nil) {
			continue
		}
		found = append(found, activity)
	}
	return found, nil
}

func (r *memoryRepo) Remove(_ context.Context, activity models.Activity) error {
	r.activities = slices.DeleteFunc(r.activities, func(a models.Activity) bool { return a.StartTime.Equal(activity.StartTime) })
	return nil
}

// minuteRepo keeps times to the minute and no notes or tags, like the Bartib file.
type minuteRepo struct {
	memoryRepo
}

func (r *minuteRepo) TimePrecision() time.Duration {
	return time.Minute
}

func (r *minuteRepo) Save(ctx context.Context, activity models.Activity) error {
	activity.Notes, activity.Tags = "", nil
	activity.StartTime = activity.StartTime.Truncate(time.Minute)
	if activity.EndTime != nil {
		end := activity.EndTime.Truncate(time.Minute)
		activity.EndTime = &end
	}
	return r.memoryRepo.Save(ctx, activity)
}

// memoryNotes keys notes like the sidecar store: by day and activity ID.
type memoryNotes map[string]memoryNote

type memoryNote struct {
	notes string
	tags  []string
}

func (n memoryNotes) key(activityID string, date time.Time) string {
	return date.Format(time.DateOnly) + "/" + activityID
}

func (n memoryNotes) Save(_ context.Context, activityID string, date time.Time, notes string, tags []string) error {
	n[n.key(activityID, date)] = memoryNote{notes: notes, tags: tags}
	return nil
}

func (n memoryNotes) Get(_ context.Context, activityID string, date time.Time) (string, []string, error) {
	note := n[n.key(activityID, date)]
	return note.notes, note.tags, nil
}

func (n memoryNotes) Delete(_ context.Context, activityID string, date time.Time) error {
	delete(n, n.key(activityID, date))
	return nil
}

func TestService_Start_KeysNotesByStoredStartTime(t *testing.T) {
	start := time.Date(2026, time.December, 2, 12, 42, 11, 0, time.Local)
	running := true

	tests := []struct {
		name      string
		repo      ports.ActivityRepository
		wantStart time.Time
	}{
		{name: "minute precision", repo: &minuteRepo{}, wantStart: start.Truncate(time.Minute)},
		{name: "exact times keep seconds", repo: &memoryRepo{}, wantStart: start},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := activity.NewService(tt.repo, memoryNotes{})

			started, err := svc.Start(context.Background(), models.StartActivityRequest{
				Project:     "p",
				Description: "d",
				StartTime:   start,
				Notes:       "[[Daily]]",
				Tags:        []string{"api"},
			})
			require.NoError(t, err)
			assert.True(t, started.StartTime.Equal(tt.wantStart), "start %s", started.StartTime)

			current, err := svc.List(context.Background(), models.ActivityFilter{IsRunning: &running})
			require.NoError(t, err)
			require.Len(t, current, 1)
			assert.True(t, current[0].StartTime.Equal(tt.wantStart))
			assert.Equal(t, "[[Daily]]", current[0].Notes)
			assert.Equal(t, []string{"api"}, current[0].Tags)
		})
	}
}

func TestService_AddAndUpdate_KeyNotesByStoredStartTime(t *testing.T) {
	ctx := context.Background()
	repo := &minuteRepo{}
	svc := activity.NewService(repo, memoryNotes{})

	start := time.Date(2026, time.December, 2, 9, 0, 30, 0, time.Local)
	added, err := svc.Add(ctx, models.AddActivityRequest{
		Project:     "p",
		Description: "d",
		StartTime:   start,
		EndTime:     start.Add(time.Hour),
		Notes:       "added",
	})
	require.NoError(t, err)
	assert.True(t, added.StartTime.Equal(start.Truncate(time.Minute)))

	all, err := svc.List(ctx, models.ActivityFilter{})
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, "added", all[0].Notes)

	movedStart := start.Add(2 * time.Hour)
	movedEnd := movedStart.Add(time.Hour)
	note := "moved"
	_, err = svc.Update(ctx, all[0], models.UpdateActivityRequest{StartTime: &movedStart, EndTime: &movedEnd, Notes: &note})
	require.NoError(t, err)

	all, err = svc.List(ctx, models.ActivityFilter{})
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.True(t, all[0].StartTime.Equal(movedStart.Truncate(time.Minute)))
	assert.Equal(t, "moved", all[0].Notes)
}
