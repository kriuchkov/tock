package activity_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	coreErrors "github.com/kriuchkov/tock/internal/core/errors"
	"github.com/kriuchkov/tock/internal/core/models"
	portsmocks "github.com/kriuchkov/tock/internal/core/ports/mocks"
	"github.com/kriuchkov/tock/internal/services/activity"
	"github.com/kriuchkov/tock/internal/timeutil"
)

func TestService_Stop(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name      string
		setup     func(repo *portsmocks.MockActivityRepository, notesRepo *portsmocks.MockNotesRepository)
		req       models.StopActivityRequest
		assert    func(t *testing.T, act *models.Activity)
		assertErr func(t *testing.T, err error)
	}{
		{
			name: "stop running activity",
			setup: func(repo *portsmocks.MockActivityRepository, _ *portsmocks.MockNotesRepository) {
				runningAct := models.Activity{
					Project:     "test",
					Description: "running",
					StartTime:   now.Add(-1 * time.Hour),
					EndTime:     nil,
				}
				repo.EXPECT().Find(mock.Anything, mock.MatchedBy(func(f models.ActivityFilter) bool {
					return f.IsRunning != nil && *f.IsRunning
				})).Return([]models.Activity{runningAct}, nil)

				repo.EXPECT().Save(mock.Anything, mock.MatchedBy(func(a models.Activity) bool {
					return a.Project == runningAct.Project && a.EndTime != nil
				})).Return(nil)
			},
			req: models.StopActivityRequest{EndTime: now},
			assert: func(t *testing.T, act *models.Activity) {
				assert.NotNil(t, act.EndTime)
			},
			assertErr: func(t *testing.T, err error) {
				require.NoError(t, err)
			},
		},
		{
			name: "stop with multiple running activities (should pick latest)",
			setup: func(repo *portsmocks.MockActivityRepository, _ *portsmocks.MockNotesRepository) {
				act1 := models.Activity{
					Project:   "old",
					StartTime: now.Add(-5 * time.Hour),
					EndTime:   nil,
				}
				act2 := models.Activity{
					Project:   "new",
					StartTime: now.Add(-1 * time.Hour),
					EndTime:   nil,
				}
				repo.EXPECT().Find(mock.Anything, mock.MatchedBy(func(f models.ActivityFilter) bool {
					return f.IsRunning != nil && *f.IsRunning
				})).Return([]models.Activity{act1, act2}, nil)

				repo.EXPECT().Save(mock.Anything, mock.MatchedBy(func(a models.Activity) bool {
					return a.Project == "new" && a.EndTime != nil
				})).Return(nil)
			},
			req: models.StopActivityRequest{EndTime: now},
			assert: func(t *testing.T, act *models.Activity) {
				assert.Equal(t, "new", act.Project)
			},
			assertErr: func(t *testing.T, err error) {
				require.NoError(t, err)
			},
		},
		{
			name: "no running activity",
			setup: func(repo *portsmocks.MockActivityRepository, _ *portsmocks.MockNotesRepository) {
				repo.EXPECT().Find(mock.Anything, mock.MatchedBy(func(f models.ActivityFilter) bool {
					return f.IsRunning != nil && *f.IsRunning
				})).Return([]models.Activity{}, nil)
			},
			req:    models.StopActivityRequest{EndTime: now},
			assert: func(_ *testing.T, _ *models.Activity) {},
			assertErr: func(t *testing.T, err error) {
				assert.ErrorIs(t, err, coreErrors.ErrNoActiveActivity)
			},
		},
		{
			name: "stop with notes and tags updates activity",
			setup: func(repo *portsmocks.MockActivityRepository, notesRepo *portsmocks.MockNotesRepository) {
				runningAct := models.Activity{
					Project:     "test",
					Description: "running",
					StartTime:   now.Add(-1 * time.Hour),
				}
				repo.EXPECT().Find(mock.Anything, mock.MatchedBy(func(f models.ActivityFilter) bool {
					return f.IsRunning != nil && *f.IsRunning
				})).Return([]models.Activity{runningAct}, nil)

				repo.EXPECT().Save(mock.Anything, mock.MatchedBy(func(a models.Activity) bool {
					return a.Project == "test" &&
						a.EndTime != nil &&
						a.Notes == "closing note" &&
						len(a.Tags) == 2 && a.Tags[0] == "done"
				})).Return(nil)

				notesRepo.On("Save", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("time.Time"), "closing note", []string{"done", "success"}).
					Return(nil)
			},
			req: models.StopActivityRequest{
				EndTime: now,
				Notes:   "closing note",
				Tags:    []string{"done", "success"},
			},
			assert: func(t *testing.T, act *models.Activity) {
				assert.Equal(t, "closing note", act.Notes)
				assert.Equal(t, []string{"done", "success"}, act.Tags)
			},
			assertErr: func(t *testing.T, err error) {
				require.NoError(t, err)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := portsmocks.NewMockActivityRepository(t)
			notesRepo := new(portsmocks.MockNotesRepository)
			tt.setup(repo, notesRepo)

			svc := activity.NewService(repo, notesRepo)
			got, err := svc.Stop(context.Background(), tt.req)
			tt.assertErr(t, err)
			tt.assert(t, got)
		})
	}
}

func TestService_Start(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name      string
		setup     func(repo *portsmocks.MockActivityRepository, notesRepo *portsmocks.MockNotesRepository)
		req       models.StartActivityRequest
		assert    func(t *testing.T, act *models.Activity)
		assertErr func(t *testing.T, err error)
	}{
		{
			name: "start stops currently running",
			setup: func(repo *portsmocks.MockActivityRepository, _ *portsmocks.MockNotesRepository) {
				runningAct := models.Activity{
					Project:   "prev",
					StartTime: now.Add(-1 * time.Hour),
				}
				repo.EXPECT().Find(mock.Anything, mock.MatchedBy(func(f models.ActivityFilter) bool {
					return f.IsRunning != nil && *f.IsRunning
				})).Return([]models.Activity{runningAct}, nil)

				repo.EXPECT().Save(mock.Anything, mock.MatchedBy(func(a models.Activity) bool {
					return a.Project == "prev" && a.EndTime != nil
				})).Return(nil)

				repo.EXPECT().Save(mock.Anything, mock.MatchedBy(func(a models.Activity) bool {
					return a.Project == "new" && a.EndTime == nil
				})).Return(nil)
			},
			req: models.StartActivityRequest{Project: "new", Description: "task"},
			assert: func(t *testing.T, act *models.Activity) {
				assert.Equal(t, "new", act.Project)
			},
			assertErr: func(t *testing.T, err error) {
				require.NoError(t, err)
			},
		},
		{
			name: "start with specific time stops running activity at that time",
			setup: func(repo *portsmocks.MockActivityRepository, _ *portsmocks.MockNotesRepository) {
				newStartTime := now.Add(-10 * time.Minute)
				runningAct := models.Activity{
					Project:   "prev",
					StartTime: now.Add(-1 * time.Hour),
				}
				repo.EXPECT().Find(mock.Anything, mock.MatchedBy(func(f models.ActivityFilter) bool {
					return f.IsRunning != nil && *f.IsRunning
				})).Return([]models.Activity{runningAct}, nil)

				repo.EXPECT().Save(mock.Anything, mock.MatchedBy(func(a models.Activity) bool {
					if a.Project != "prev" {
						return false
					}
					if a.EndTime == nil {
						return false
					}
					return a.EndTime.Equal(newStartTime)
				})).Return(nil)

				repo.EXPECT().Save(mock.Anything, mock.MatchedBy(func(a models.Activity) bool {
					return a.Project == "new" && a.StartTime.Equal(newStartTime)
				})).Return(nil)
			},
			req: models.StartActivityRequest{
				Project:     "new",
				Description: "task",
				StartTime:   now.Add(-10 * time.Minute),
			},
			assert: func(t *testing.T, act *models.Activity) {
				assert.Equal(t, "new", act.Project)
				assert.Equal(t, now.Add(-10*time.Minute), act.StartTime)
			},
			assertErr: func(t *testing.T, err error) {
				require.NoError(t, err)
			},
		},
		{
			name: "start time before running start time falls back to now",
			setup: func(repo *portsmocks.MockActivityRepository, _ *portsmocks.MockNotesRepository) {
				newStartTime := now.Add(-2 * time.Hour)
				runningAct := models.Activity{
					Project:   "prev",
					StartTime: now.Add(-1 * time.Hour), // Started 1 hour ago
				}
				repo.EXPECT().Find(mock.Anything, mock.MatchedBy(func(f models.ActivityFilter) bool {
					return f.IsRunning != nil && *f.IsRunning
				})).Return([]models.Activity{runningAct}, nil)

				repo.EXPECT().Save(mock.Anything, mock.MatchedBy(func(a models.Activity) bool {
					if a.Project != "prev" {
						return false
					}
					if a.EndTime == nil {
						return false
					}
					return a.EndTime.After(runningAct.StartTime)
				})).Return(nil)

				repo.EXPECT().Save(mock.Anything, mock.MatchedBy(func(a models.Activity) bool {
					return a.Project == "new" && a.StartTime.Equal(newStartTime)
				})).Return(nil)
			},
			req: models.StartActivityRequest{
				Project:     "new",
				Description: "task",
				StartTime:   now.Add(-2 * time.Hour),
			},
			assert: func(t *testing.T, act *models.Activity) {
				assert.Equal(t, "new", act.Project)
			},
			assertErr: func(t *testing.T, err error) {
				require.NoError(t, err)
			},
		},
		{
			name: "start with notes and tags",
			setup: func(repo *portsmocks.MockActivityRepository, notesRepo *portsmocks.MockNotesRepository) {
				repo.EXPECT().Find(mock.Anything, mock.MatchedBy(func(f models.ActivityFilter) bool {
					return f.IsRunning != nil && *f.IsRunning
				})).Return([]models.Activity{}, nil)

				repo.EXPECT().Save(mock.Anything, mock.MatchedBy(func(a models.Activity) bool {
					return a.Project == "project" && a.Notes == "note" && len(a.Tags) == 2
				})).Return(nil)

				notesRepo.On("Save", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("time.Time"), "note", []string{"tag1", "tag2"}).
					Return(nil)
			},
			req: models.StartActivityRequest{
				Project:     "project",
				Description: "desc",
				StartTime:   now,
				Notes:       "note",
				Tags:        []string{"tag1", "tag2"},
			},
			assert: func(t *testing.T, act *models.Activity) {
				assert.Equal(t, "note", act.Notes)
				assert.Equal(t, []string{"tag1", "tag2"}, act.Tags)
			},
			assertErr: func(t *testing.T, err error) {
				require.NoError(t, err)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := portsmocks.NewMockActivityRepository(t)
			notesRepo := new(portsmocks.MockNotesRepository)
			tt.setup(repo, notesRepo)

			svc := activity.NewService(repo, notesRepo)
			got, err := svc.Start(context.Background(), tt.req)
			tt.assertErr(t, err)
			tt.assert(t, got)
		})
	}
}

func TestService_Add_RejectsStartTimeCollision(t *testing.T) {
	start := time.Date(2026, time.March, 14, 9, 0, 0, 0, time.Local)
	repo := portsmocks.NewMockActivityRepository(t)
	repo.EXPECT().Find(mock.Anything, mock.Anything).Return([]models.Activity{{Project: "other", StartTime: start}}, nil)

	svc := activity.NewService(repo, nil)

	_, err := svc.Add(context.Background(), models.AddActivityRequest{
		Project: "tock", Description: "task", StartTime: start, EndTime: start.Add(time.Hour),
	})
	require.ErrorIs(t, err, coreErrors.ErrStartTimeConflict)
	repo.AssertNotCalled(t, "Save", mock.Anything, mock.Anything)
}

func TestService_Add_KeepsActivityStartedSecondsEarlier(t *testing.T) {
	start := time.Date(2026, time.March, 14, 9, 0, 0, 0, time.Local)
	repo := portsmocks.NewMockActivityRepository(t)
	repo.EXPECT().Find(mock.Anything, mock.Anything).Return([]models.Activity{
		{Project: "other", StartTime: start.Add(20 * time.Second)},
	}, nil)
	repo.EXPECT().Save(mock.Anything, mock.Anything).Return(nil)

	svc := activity.NewService(repo, nil)

	_, err := svc.Add(context.Background(), models.AddActivityRequest{
		Project: "tock", Description: "task", StartTime: start, EndTime: start.Add(time.Hour),
	})
	require.NoError(t, err)
}

func TestService_GetReport_ClipsCrossDayActivityAtDayEnd(t *testing.T) {
	repo := portsmocks.NewMockActivityRepository(t)
	svc := activity.NewService(repo, nil)

	start := time.Date(2026, 3, 4, 22, 25, 0, 0, time.Local)
	end := time.Date(2026, 3, 5, 1, 21, 0, 0, time.Local)
	from := time.Date(2026, 3, 4, 0, 0, 0, 0, time.Local)
	_, to := timeutil.LocalDayBounds(from)

	repo.EXPECT().Find(mock.Anything, mock.MatchedBy(func(f models.ActivityFilter) bool {
		return f.FromDate != nil && f.ToDate != nil &&
			f.FromDate.Equal(from) && f.ToDate.Equal(to)
	})).Return([]models.Activity{
		{
			Project:     "ProjectA",
			Description: "Design Database",
			StartTime:   start,
			EndTime:     &end,
		},
	}, nil)

	report, err := svc.GetReport(context.Background(), models.ActivityFilter{
		FromDate: &from,
		ToDate:   &to,
	})
	require.NoError(t, err)
	require.Len(t, report.Activities, 1)

	got := report.Activities[0]
	assert.True(t, got.StartTime.Equal(start))
	require.NotNil(t, got.EndTime)
	assert.True(t, got.EndTime.Equal(to))
	assert.Equal(t, 95*time.Minute, report.TotalDuration)

	projectReport, ok := report.ByProject["ProjectA"]
	require.True(t, ok)
	assert.Equal(t, 95*time.Minute, projectReport.Duration)
}

func TestService_GetReport_ClipsCrossDayActivityAtDayStart(t *testing.T) {
	repo := portsmocks.NewMockActivityRepository(t)
	svc := activity.NewService(repo, nil)

	start := time.Date(2026, 3, 4, 22, 25, 0, 0, time.Local)
	end := time.Date(2026, 3, 5, 1, 21, 0, 0, time.Local)
	from := time.Date(2026, 3, 5, 0, 0, 0, 0, time.Local)
	_, to := timeutil.LocalDayBounds(from)

	overnight := models.Activity{
		Project:     "ProjectA",
		Description: "Design Database",
		StartTime:   start,
		EndTime:     &end,
	}
	repo.EXPECT().Find(mock.Anything, mock.MatchedBy(func(f models.ActivityFilter) bool {
		return f.FromDate != nil && f.ToDate != nil &&
			f.FromDate.Equal(from) && f.ToDate.Equal(to)
	})).Return([]models.Activity{overnight}, nil)
	// The key comes from the day the entry started, which the range doesn't cover.
	prevDay := from.AddDate(0, 0, -1)
	repo.EXPECT().Find(mock.Anything, mock.MatchedBy(func(f models.ActivityFilter) bool {
		return f.FromDate != nil && f.ToDate != nil &&
			f.FromDate.Equal(prevDay) && f.ToDate.Equal(from)
	})).Return([]models.Activity{overnight}, nil)

	report, err := svc.GetReport(context.Background(), models.ActivityFilter{
		FromDate: &from,
		ToDate:   &to,
	})
	require.NoError(t, err)
	require.Len(t, report.Activities, 1)
	assert.Equal(t, []string{"2026-03-04-01"}, report.Keys)

	got := report.Activities[0]
	assert.True(t, got.StartTime.Equal(from))
	require.NotNil(t, got.EndTime)
	assert.True(t, got.EndTime.Equal(end))
	assert.Equal(t, 81*time.Minute, report.TotalDuration)

	projectReport, ok := report.ByProject["ProjectA"]
	require.True(t, ok)
	assert.Equal(t, 81*time.Minute, projectReport.Duration)
}

func TestService_GetReport_WithoutDateRangeKeepsFullDuration(t *testing.T) {
	repo := portsmocks.NewMockActivityRepository(t)
	svc := activity.NewService(repo, nil)

	start := time.Date(2026, 3, 4, 22, 25, 0, 0, time.Local)
	end := time.Date(2026, 3, 5, 1, 21, 0, 0, time.Local)

	repo.EXPECT().Find(mock.Anything, mock.MatchedBy(func(f models.ActivityFilter) bool {
		return f.FromDate == nil && f.ToDate == nil
	})).Return([]models.Activity{
		{
			Project:     "ProjectA",
			Description: "Design Database",
			StartTime:   start,
			EndTime:     &end,
		},
	}, nil)

	report, err := svc.GetReport(context.Background(), models.ActivityFilter{})
	require.NoError(t, err)
	require.Len(t, report.Activities, 1)

	got := report.Activities[0]
	assert.True(t, got.StartTime.Equal(start))
	require.NotNil(t, got.EndTime)
	assert.True(t, got.EndTime.Equal(end))
	assert.Equal(t, end.Sub(start), report.TotalDuration)
}

func TestService_GetReport_KeysCountWholeDayDespiteFilter(t *testing.T) {
	repo := portsmocks.NewMockActivityRepository(t)
	svc := activity.NewService(repo, nil)

	from := time.Date(2026, 11, 7, 0, 0, 0, 0, time.Local)
	_, to := timeutil.LocalDayBounds(from)
	at := func(hour, minute int) *time.Time {
		ts := from.Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
		return &ts
	}
	blip := models.Activity{Project: "p", Description: "blip", StartTime: *at(8, 0), EndTime: at(8, 0)}
	standup := models.Activity{Project: "p", Description: "standup", StartTime: *at(9, 0), EndTime: at(9, 30)}
	review := models.Activity{Project: "p", Description: "review", StartTime: *at(11, 0), EndTime: at(12, 0)}

	description := "review"
	repo.EXPECT().Find(mock.Anything, mock.MatchedBy(func(f models.ActivityFilter) bool {
		return f.Description != nil
	})).Return([]models.Activity{review}, nil)
	repo.EXPECT().Find(mock.Anything, mock.MatchedBy(func(f models.ActivityFilter) bool {
		return f.Description == nil && f.FromDate != nil && f.FromDate.Equal(from) && f.ToDate != nil && f.ToDate.Equal(to)
	})).Return([]models.Activity{blip, standup, review}, nil)

	report, err := svc.GetReport(context.Background(), models.ActivityFilter{
		FromDate:    &from,
		ToDate:      &to,
		Description: &description,
	})
	require.NoError(t, err)
	require.Len(t, report.Activities, 1)
	assert.Equal(t, []string{"2026-11-07-03"}, report.Keys)
}

func TestService_GetReport_KeysSkipDroppedZeroLengthEntries(t *testing.T) {
	repo := portsmocks.NewMockActivityRepository(t)
	svc := activity.NewService(repo, nil)

	from := time.Date(2026, 11, 7, 0, 0, 0, 0, time.Local)
	_, to := timeutil.LocalDayBounds(from)
	blipAt := from.Add(8 * time.Hour)
	standupEnd := from.Add(9*time.Hour + 30*time.Minute)
	blip := models.Activity{Project: "p", Description: "blip", StartTime: blipAt, EndTime: &blipAt}
	standup := models.Activity{Project: "p", Description: "standup", StartTime: from.Add(9 * time.Hour), EndTime: &standupEnd}

	// The day is fully inside the range and unfiltered, so the first Find is reused.
	repo.EXPECT().Find(mock.Anything, mock.Anything).Return([]models.Activity{blip, standup}, nil).Once()

	report, err := svc.GetReport(context.Background(), models.ActivityFilter{FromDate: &from, ToDate: &to})
	require.NoError(t, err)
	require.Len(t, report.Activities, 1)
	assert.Equal(t, "standup", report.Activities[0].Description)
	assert.Equal(t, []string{"2026-11-07-02"}, report.Keys)
}

func TestService_Remove(t *testing.T) {
	start := time.Date(2026, 3, 16, 9, 0, 0, 0, time.Local)

	tests := []struct {
		name      string
		activity  models.Activity
		setup     func(repo *portsmocks.MockActivityRepository, notesRepo *portsmocks.MockNotesRepository)
		assertErr func(t *testing.T, err error)
	}{
		{
			name:     "success removes stored notes and tags",
			activity: models.Activity{Project: "A", Description: "Task A", StartTime: start},
			setup: func(repo *portsmocks.MockActivityRepository, notesRepo *portsmocks.MockNotesRepository) {
				repo.EXPECT().Remove(mock.Anything, mock.MatchedBy(func(a models.Activity) bool {
					return a.Project == "A"
				})).Return(nil)
				notesRepo.EXPECT().Delete(mock.Anything, start.Format("150405"), start).Return(nil)
			},
			assertErr: func(t *testing.T, err error) {
				require.NoError(t, err)
			},
		},
		{
			name:     "failure",
			activity: models.Activity{Project: "NonExistent"},
			setup: func(repo *portsmocks.MockActivityRepository, _ *portsmocks.MockNotesRepository) {
				repo.EXPECT().Remove(mock.Anything, mock.Anything).Return(errors.New("not found"))
			},
			assertErr: func(t *testing.T, err error) {
				assert.Error(t, err)
			},
		},
		{
			name:     "notes delete failure",
			activity: models.Activity{Project: "A", StartTime: start},
			setup: func(repo *portsmocks.MockActivityRepository, notesRepo *portsmocks.MockNotesRepository) {
				repo.EXPECT().Remove(mock.Anything, mock.Anything).Return(nil)
				notesRepo.EXPECT().Delete(mock.Anything, mock.Anything, mock.Anything).Return(errors.New("io error"))
			},
			assertErr: func(t *testing.T, err error) {
				assert.Error(t, err)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := portsmocks.NewMockActivityRepository(t)
			notesRepo := portsmocks.NewMockNotesRepository(t)
			tt.setup(repo, notesRepo)

			svc := activity.NewService(repo, notesRepo)
			err := svc.Remove(context.Background(), tt.activity)
			if tt.assertErr != nil {
				tt.assertErr(t, err)
			}
		})
	}
}

func TestService_Remove_NilNotesRepo(t *testing.T) {
	repo := portsmocks.NewMockActivityRepository(t)
	repo.EXPECT().Remove(mock.Anything, mock.Anything).Return(nil)

	svc := activity.NewService(repo, nil)
	require.NoError(t, svc.Remove(context.Background(), models.Activity{Project: "A"}))
}

func TestService_List_PreservesExistingTagsWhenNotesRepoHasNoData(t *testing.T) {
	repo := portsmocks.NewMockActivityRepository(t)
	notesRepo := new(portsmocks.MockNotesRepository)
	svc := activity.NewService(repo, notesRepo)

	start := time.Date(2026, 3, 16, 10, 15, 0, 0, time.Local)
	repo.EXPECT().Find(mock.Anything, mock.Anything).Return([]models.Activity{
		{
			Project:     "Work",
			Description: "Review PR",
			StartTime:   start,
			Tags:        []string{"github"},
		},
	}, nil)

	notesRepo.On("Get", mock.Anything, mock.AnythingOfType("string"), start).Return("", []string(nil), nil)

	activities, err := svc.List(context.Background(), models.ActivityFilter{})
	require.NoError(t, err)
	require.Len(t, activities, 1)
	assert.Equal(t, []string{"github"}, activities[0].Tags)
	assert.Equal(t, "Review PR", activities[0].Description)
}

func TestService_List_OverridesWithNotesRepositoryDataWhenPresent(t *testing.T) {
	repo := portsmocks.NewMockActivityRepository(t)
	notesRepo := new(portsmocks.MockNotesRepository)
	svc := activity.NewService(repo, notesRepo)

	start := time.Date(2026, 3, 16, 10, 15, 0, 0, time.Local)
	repo.EXPECT().Find(mock.Anything, mock.Anything).Return([]models.Activity{
		{
			Project:     "Work",
			Description: "Review PR",
			StartTime:   start,
			Tags:        []string{"github"},
		},
	}, nil)

	notesRepo.On("Get", mock.Anything, mock.AnythingOfType("string"), start).Return("note from repo", []string{"desk", "focus"}, nil)

	activities, err := svc.List(context.Background(), models.ActivityFilter{})
	require.NoError(t, err)
	require.Len(t, activities, 1)
	assert.Equal(t, "note from repo", activities[0].Notes)
	assert.Equal(t, []string{"desk", "focus"}, activities[0].Tags)
}

func TestService_AddNote_JoinsWithStoredNotesAndKeepsTags(t *testing.T) {
	repo := portsmocks.NewMockActivityRepository(t)
	notesRepo := new(portsmocks.MockNotesRepository)
	svc := activity.NewService(repo, notesRepo)

	start := time.Date(2026, 3, 16, 10, 15, 0, 0, time.Local)
	act := models.Activity{Project: "Work", Description: "Review PR", StartTime: start}

	notesRepo.On("Get", mock.Anything, mock.AnythingOfType("string"), start).
		Return("initial note", []string{"focus"}, nil)
	notesRepo.On("Save", mock.Anything, mock.AnythingOfType("string"), start, "initial note\n\nfollow up", []string{"focus"}).
		Return(nil)

	updated, err := svc.AddNote(context.Background(), act, "follow up")
	require.NoError(t, err)
	assert.Equal(t, "initial note\n\nfollow up", updated.Notes)
	assert.Equal(t, []string{"focus"}, updated.Tags)
	notesRepo.AssertExpectations(t)
}

func TestService_AddTags_MergesDedupsAndKeepsNotes(t *testing.T) {
	repo := portsmocks.NewMockActivityRepository(t)
	notesRepo := new(portsmocks.MockNotesRepository)
	svc := activity.NewService(repo, notesRepo)

	start := time.Date(2026, 3, 16, 10, 15, 0, 0, time.Local)
	act := models.Activity{Project: "Work", Description: "Review PR", StartTime: start}

	notesRepo.On("Get", mock.Anything, mock.AnythingOfType("string"), start).
		Return("existing note", []string{"desk"}, nil)
	notesRepo.On("Save", mock.Anything, mock.AnythingOfType("string"), start, "existing note", []string{"desk", "planning", "ship"}).
		Return(nil)

	updated, err := svc.AddTags(context.Background(), act, []string{"planning", "desk", "ship"})
	require.NoError(t, err)
	assert.Equal(t, "existing note", updated.Notes)
	assert.Equal(t, []string{"desk", "planning", "ship"}, updated.Tags)
	notesRepo.AssertExpectations(t)
}

func TestService_AddNote_ReturnsErrorWhenNotesRepoMissing(t *testing.T) {
	repo := portsmocks.NewMockActivityRepository(t)
	svc := activity.NewService(repo, nil)

	_, err := svc.AddNote(context.Background(), models.Activity{StartTime: time.Now()}, "note")
	require.ErrorIs(t, err, coreErrors.ErrNotesUnavailable)
}

func TestService_Update_InPlaceKeepsStartTime(t *testing.T) {
	start := time.Date(2026, time.March, 14, 9, 0, 0, 0, time.Local)
	end := start.Add(time.Hour)
	original := models.Activity{Project: "tock", Description: "typo", StartTime: start, EndTime: &end}

	repo := portsmocks.NewMockActivityRepository(t)
	notesRepo := portsmocks.NewMockNotesRepository(t)

	repo.EXPECT().Find(mock.Anything, mock.Anything).Return([]models.Activity{original}, nil)
	repo.EXPECT().Save(mock.Anything, mock.MatchedBy(func(a models.Activity) bool {
		return a.Description == "fixed" && a.StartTime.Equal(start) &&
			a.Notes == "keep me" && len(a.Tags) == 1 && a.Tags[0] == "alpha"
	})).Return(nil)
	notesRepo.EXPECT().Get(mock.Anything, original.ID(), start).Return("keep me", []string{"alpha"}, nil)

	svc := activity.NewService(repo, notesRepo)
	description := "fixed"

	updated, err := svc.Update(context.Background(), original, models.UpdateActivityRequest{Description: &description})
	require.NoError(t, err)
	assert.Equal(t, "fixed", updated.Description)
	assert.Equal(t, "tock", updated.Project)
	assert.Equal(t, "keep me", updated.Notes, "notes must survive an edit that does not mention them")
	assert.Equal(t, []string{"alpha"}, updated.Tags)
	repo.AssertNotCalled(t, "Remove", mock.Anything, mock.Anything)
	notesRepo.AssertNotCalled(t, "Save", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestService_Update_MovedStartTimeSavesBeforeRemovingOriginal(t *testing.T) {
	start := time.Date(2026, time.March, 14, 9, 0, 0, 0, time.Local)
	end := start.Add(time.Hour)
	newStart := start.Add(30 * time.Minute)
	original := models.Activity{Project: "tock", Description: "work", StartTime: start, EndTime: &end, Notes: "note"}

	repo := portsmocks.NewMockActivityRepository(t)
	notesRepo := portsmocks.NewMockNotesRepository(t)

	var calls []string
	repo.EXPECT().Find(mock.Anything, mock.Anything).Return([]models.Activity{original}, nil).Twice()
	repo.EXPECT().Save(mock.Anything, mock.MatchedBy(func(a models.Activity) bool {
		return a.StartTime.Equal(newStart)
	})).Run(func(context.Context, models.Activity) { calls = append(calls, "save") }).Return(nil)
	repo.EXPECT().Remove(mock.Anything, original).
		Run(func(context.Context, models.Activity) { calls = append(calls, "remove") }).Return(nil)

	notesRepo.EXPECT().Get(mock.Anything, original.ID(), start).Return("note", nil, nil)
	notesRepo.EXPECT().Save(mock.Anything, mock.Anything, newStart, "note", []string(nil)).Return(nil)
	notesRepo.EXPECT().Delete(mock.Anything, original.ID(), start).Return(nil)

	svc := activity.NewService(repo, notesRepo)

	updated, err := svc.Update(context.Background(), original, models.UpdateActivityRequest{StartTime: &newStart})
	require.NoError(t, err)
	assert.True(t, updated.StartTime.Equal(newStart))
	assert.Equal(t, []string{"save", "remove"}, calls)
}

func TestService_Update_RejectsEndBeforeStart(t *testing.T) {
	start := time.Date(2026, time.March, 14, 9, 0, 0, 0, time.Local)
	end := start.Add(time.Hour)
	original := models.Activity{Project: "tock", StartTime: start, EndTime: &end}
	earlier := start.Add(-time.Minute)

	svc := activity.NewService(portsmocks.NewMockActivityRepository(t), nil)

	_, err := svc.Update(context.Background(), original, models.UpdateActivityRequest{EndTime: &earlier})
	require.ErrorIs(t, err, coreErrors.ErrInvalidTimeRange)
}

func TestService_Update_RangeCheckUsesTheRestoredStartTime(t *testing.T) {
	start := time.Date(2026, time.March, 14, 9, 0, 20, 0, time.Local)
	end := start.Add(30 * time.Second)
	original := models.Activity{Project: "tock", StartTime: start, EndTime: &end}
	rounded := start.Truncate(time.Minute)

	svc := activity.NewService(portsmocks.NewMockActivityRepository(t), nil)

	// A sub-minute start change keeps 09:00:20, so an end at 09:00:00 is before it.
	_, err := svc.Update(context.Background(), original, models.UpdateActivityRequest{StartTime: &rounded, EndTime: &rounded})
	require.ErrorIs(t, err, coreErrors.ErrInvalidTimeRange)
}

func TestService_Update_RejectsStartTimeCollision(t *testing.T) {
	start := time.Date(2026, time.March, 14, 9, 0, 0, 0, time.Local)
	other := models.Activity{Project: "other", StartTime: start.Add(2 * time.Hour)}
	original := models.Activity{Project: "tock", StartTime: start}
	newStart := other.StartTime

	repo := portsmocks.NewMockActivityRepository(t)
	repo.EXPECT().Find(mock.Anything, mock.Anything).Return([]models.Activity{original, other}, nil)

	svc := activity.NewService(repo, nil)

	_, err := svc.Update(context.Background(), original, models.UpdateActivityRequest{StartTime: &newStart})
	require.ErrorIs(t, err, coreErrors.ErrStartTimeConflict)
	repo.AssertNotCalled(t, "Save", mock.Anything, mock.Anything)
}

func TestService_Update_ClearEndTimeMakesActivityRunning(t *testing.T) {
	start := time.Date(2026, time.March, 14, 9, 0, 0, 0, time.Local)
	end := start.Add(time.Hour)
	original := models.Activity{Project: "tock", StartTime: start, EndTime: &end}

	repo := portsmocks.NewMockActivityRepository(t)
	repo.EXPECT().Find(mock.Anything, mock.MatchedBy(func(f models.ActivityFilter) bool {
		return f.IsRunning == nil
	})).Return([]models.Activity{original}, nil)
	repo.EXPECT().Find(mock.Anything, mock.MatchedBy(func(f models.ActivityFilter) bool {
		return f.IsRunning != nil && *f.IsRunning
	})).Return(nil, nil)
	repo.EXPECT().Save(mock.Anything, mock.MatchedBy(func(a models.Activity) bool {
		return a.EndTime == nil
	})).Return(nil)

	svc := activity.NewService(repo, nil)

	updated, err := svc.Update(context.Background(), original, models.UpdateActivityRequest{ClearEndTime: true})
	require.NoError(t, err)
	assert.Nil(t, updated.EndTime)
}

func TestService_Update_ReplacesTagsAndNotes(t *testing.T) {
	start := time.Date(2026, time.March, 14, 9, 0, 0, 0, time.Local)
	original := models.Activity{Project: "tock", StartTime: start, Notes: "old", Tags: []string{"a"}}

	repo := portsmocks.NewMockActivityRepository(t)
	notesRepo := portsmocks.NewMockNotesRepository(t)
	repo.EXPECT().Find(mock.Anything, mock.Anything).Return([]models.Activity{original}, nil)
	repo.EXPECT().Save(mock.Anything, mock.Anything).Return(nil)
	notesRepo.EXPECT().Save(mock.Anything, original.ID(), start, "new", []string{"b"}).Return(nil)

	svc := activity.NewService(repo, notesRepo)
	notes := "new"
	tags := []string{"b"}

	updated, err := svc.Update(context.Background(), original, models.UpdateActivityRequest{Notes: &notes, Tags: &tags})
	require.NoError(t, err)
	assert.Equal(t, "new", updated.Notes)
	assert.Equal(t, []string{"b"}, updated.Tags)
}

func TestService_Update_EmptyRequestIsANoOp(t *testing.T) {
	original := models.Activity{Project: "tock", StartTime: time.Now()}
	svc := activity.NewService(portsmocks.NewMockActivityRepository(t), portsmocks.NewMockNotesRepository(t))

	updated, err := svc.Update(context.Background(), original, models.UpdateActivityRequest{})
	require.NoError(t, err)
	assert.Equal(t, original, *updated)
}

func TestService_Update_RejectsBlankedMandatoryFields(t *testing.T) {
	original := models.Activity{Project: "tock", Description: "work", StartTime: time.Now()}
	svc := activity.NewService(portsmocks.NewMockActivityRepository(t), nil)
	blank := "   "

	_, err := svc.Update(context.Background(), original, models.UpdateActivityRequest{Project: &blank})
	require.ErrorIs(t, err, coreErrors.ErrProjectRequired)

	_, err = svc.Update(context.Background(), original, models.UpdateActivityRequest{Description: &blank})
	require.ErrorIs(t, err, coreErrors.ErrDescriptionRequired)
}

func TestService_Update_SubMinuteStartChangeDoesNotReKeyTheEntry(t *testing.T) {
	start := time.Date(2026, time.March, 14, 9, 0, 47, 0, time.Local)
	original := models.Activity{Project: "tock", Description: "work", StartTime: start}
	rounded := start.Truncate(time.Minute)

	repo := portsmocks.NewMockActivityRepository(t)
	repo.EXPECT().Find(mock.Anything, mock.Anything).Return([]models.Activity{original}, nil)
	repo.EXPECT().Save(mock.Anything, mock.MatchedBy(func(a models.Activity) bool {
		return a.StartTime.Equal(start)
	})).Return(nil)

	svc := activity.NewService(repo, nil)

	updated, err := svc.Update(context.Background(), original, models.UpdateActivityRequest{StartTime: &rounded})
	require.NoError(t, err)
	assert.True(t, updated.StartTime.Equal(start))
	repo.AssertNotCalled(t, "Remove", mock.Anything, mock.Anything)
}

func TestService_Update_MovedEntryRewritesTheNotesSidecar(t *testing.T) {
	start := time.Date(2026, time.March, 14, 9, 0, 0, 0, time.Local)
	end := start.Add(2 * time.Hour)
	original := models.Activity{Project: "tock", StartTime: start, EndTime: &end}
	newStart := start.AddDate(0, 0, 2)
	newEnd := newStart.Add(2 * time.Hour)

	repo := portsmocks.NewMockActivityRepository(t)
	notesRepo := portsmocks.NewMockNotesRepository(t)
	repo.EXPECT().Find(mock.Anything, mock.Anything).Return([]models.Activity{original}, nil).Twice()
	repo.EXPECT().Save(mock.Anything, mock.Anything).Return(nil)
	repo.EXPECT().Remove(mock.Anything, original).Return(nil)

	var calls []string
	notesRepo.EXPECT().Get(mock.Anything, original.ID(), start).Return("note", []string{"alpha"}, nil)
	notesRepo.EXPECT().Save(mock.Anything, mock.Anything, newStart, "note", []string{"alpha"}).
		Run(func(context.Context, string, time.Time, string, []string) { calls = append(calls, "save") }).Return(nil)
	notesRepo.EXPECT().Delete(mock.Anything, original.ID(), start).
		Run(func(context.Context, string, time.Time) { calls = append(calls, "delete") }).Return(nil)

	svc := activity.NewService(repo, notesRepo)

	updated, err := svc.Update(
		context.Background(), original, models.UpdateActivityRequest{StartTime: &newStart, EndTime: &newEnd},
	)
	require.NoError(t, err)
	assert.Equal(t, "note", updated.Notes)
	assert.Equal(t, []string{"save", "delete"}, calls, "the old sidecar is deleted only after the new one is written")
}

func TestService_Update_ClearEndRejectedWhileAnotherActivityRuns(t *testing.T) {
	start := time.Date(2026, time.March, 14, 9, 0, 0, 0, time.Local)
	end := start.Add(time.Hour)
	original := models.Activity{Project: "tock", StartTime: start, EndTime: &end}
	runningNow := models.Activity{Project: "other", StartTime: start.AddDate(0, 0, 3)}

	repo := portsmocks.NewMockActivityRepository(t)
	repo.EXPECT().Find(mock.Anything, mock.MatchedBy(func(f models.ActivityFilter) bool {
		return f.IsRunning == nil
	})).Return([]models.Activity{original}, nil)
	repo.EXPECT().Find(mock.Anything, mock.MatchedBy(func(f models.ActivityFilter) bool {
		return f.IsRunning != nil && *f.IsRunning
	})).Return([]models.Activity{runningNow}, nil)

	svc := activity.NewService(repo, nil)

	_, err := svc.Update(context.Background(), original, models.UpdateActivityRequest{ClearEndTime: true})
	require.ErrorIs(t, err, coreErrors.ErrActivityAlreadyStarted)
	repo.AssertNotCalled(t, "Save", mock.Anything, mock.Anything)
}

func TestService_Update_EditingARunningActivitySkipsTheRunningScan(t *testing.T) {
	start := time.Date(2026, time.March, 14, 9, 0, 0, 0, time.Local)
	original := models.Activity{Project: "tock", Description: "work", StartTime: start}
	description := "work harder"

	repo := portsmocks.NewMockActivityRepository(t)
	repo.EXPECT().Find(mock.Anything, mock.Anything).Return([]models.Activity{original}, nil).Once()
	repo.EXPECT().Save(mock.Anything, mock.MatchedBy(func(a models.Activity) bool {
		return a.Description == description && a.EndTime == nil
	})).Return(nil)

	svc := activity.NewService(repo, nil)

	updated, err := svc.Update(context.Background(), original, models.UpdateActivityRequest{Description: &description})
	require.NoError(t, err)
	assert.Nil(t, updated.EndTime)
	repo.AssertNumberOfCalls(t, "Find", 1) // only the addressability check, not the running scan
}

func TestService_Update_RefusesEntriesSharingAStartTime(t *testing.T) {
	start := time.Date(2026, time.March, 14, 9, 0, 0, 0, time.Local)
	end := start.Add(time.Hour)
	original := models.Activity{Project: "tock", Description: "first", StartTime: start, EndTime: &end}
	twin := models.Activity{Project: "tock", Description: "second", StartTime: start}
	description := "fixed"

	repo := portsmocks.NewMockActivityRepository(t)
	repo.EXPECT().Find(mock.Anything, mock.Anything).Return([]models.Activity{original, twin}, nil)

	svc := activity.NewService(repo, nil)

	_, err := svc.Update(context.Background(), original, models.UpdateActivityRequest{Description: &description})
	require.ErrorIs(t, err, coreErrors.ErrAmbiguousStartTime)
	repo.AssertNotCalled(t, "Save", mock.Anything, mock.Anything)
}

func TestService_Update_EditsEntriesStartingSecondsApart(t *testing.T) {
	start := time.Date(2026, time.March, 14, 9, 0, 30, 0, time.Local)
	original := models.Activity{Project: "tock", Description: "first", StartTime: start}
	sibling := models.Activity{Project: "tock", Description: "second", StartTime: start.Add(20 * time.Second)}
	description := "fixed"

	repo := portsmocks.NewMockActivityRepository(t)
	repo.EXPECT().Find(mock.Anything, mock.Anything).Return([]models.Activity{original, sibling}, nil)
	repo.EXPECT().Save(mock.Anything, mock.MatchedBy(func(a models.Activity) bool {
		return a.Description == description && a.StartTime.Equal(start)
	})).Return(nil)

	svc := activity.NewService(repo, nil)

	// Backends that keep seconds address each entry by its exact start.
	_, err := svc.Update(context.Background(), original, models.UpdateActivityRequest{Description: &description})
	require.NoError(t, err)
}
