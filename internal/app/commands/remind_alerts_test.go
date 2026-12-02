package commands

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kriuchkov/tock/internal/core/models"
)

func TestDueAlerts(t *testing.T) {
	timed := models.Reminder{ID: 1, Title: "Team sync", Due: remindAt(16, 17, 30), Notify: 10 * time.Minute}
	allDay := models.Reminder{ID: 2, Title: "Renew", Due: remindAt(16, 0, 0), AllDay: true}
	call := models.Reminder{ID: 3, Title: "Call", Due: remindAt(16, 17, 0), Notify: 30 * time.Minute}
	old := models.Reminder{ID: 4, Title: "Old", Due: remindAt(14, 9, 0)}

	occurrence := func(reminder models.Reminder, state models.OccurrenceState, missed bool) models.ReminderOccurrence {
		return models.ReminderOccurrence{Reminder: reminder, Due: reminder.Due, State: state, Missed: missed}
	}
	at := func(day, hour, minute int) *time.Time {
		moment := remindAt(day, hour, minute)
		return &moment
	}
	pending := occurrence(timed, models.OccurrenceState{}, false)
	snoozed := occurrence(call, models.OccurrenceState{SnoozedUntil: at(16, 16, 40)}, false)
	missedSnoozed := occurrence(old, models.OccurrenceState{SnoozedUntil: at(16, 18, 0)}, true)

	tests := []struct {
		name       string
		occurrence models.ReminderOccurrence
		now        time.Time
		want       *time.Time // nil: no alert
	}{
		{"before the lead time", pending, remindAt(16, 17, 19), nil},
		{"lead time", pending, remindAt(16, 17, 20), at(16, 17, 20)},
		{"lead time within the grace", pending, remindAt(16, 17, 29), at(16, 17, 20)},
		{"due time takes over from the lead", pending, remindAt(16, 17, 30), at(16, 17, 30)},
		{"grace over", pending, remindAt(16, 17, 45), nil},
		{"all-day before the morning", occurrence(allDay, models.OccurrenceState{}, false), remindAt(16, 8, 59), nil},
		{"all-day in the morning", occurrence(allDay, models.OccurrenceState{}, false), remindAt(16, 9, 5), at(16, 9, 0)},
		{"lead before the snooze", snoozed, remindAt(16, 16, 35), at(16, 16, 30)},
		{"snooze moment", snoozed, remindAt(16, 16, 45), at(16, 16, 40)},
		{"done", occurrence(timed, models.OccurrenceState{DoneAt: at(16, 17, 0)}, false), remindAt(16, 17, 30), nil},
		{"missed", occurrence(old, models.OccurrenceState{}, true), remindAt(14, 9, 5), nil},
		{"missed but snoozed", missedSnoozed, remindAt(16, 18, 1), at(16, 18, 0)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			alerts := dueAlerts([]models.ReminderOccurrence{tt.occurrence}, tt.now)
			if tt.want == nil {
				assert.Empty(t, alerts)
				return
			}
			require.Len(t, alerts, 1)
			assert.True(t, alerts[0].moment.at.Equal(*tt.want), "moment %s", alerts[0].moment.at)
		})
	}
}

func TestDueAlertsKey(t *testing.T) {
	reminder := models.Reminder{ID: 7, Title: "Team sync", Due: remindAt(16, 17, 30)}
	alerts := dueAlerts([]models.ReminderOccurrence{{Reminder: reminder, Due: reminder.Due}}, remindAt(16, 17, 31))
	require.Len(t, alerts, 1)
	assert.Equal(t, fmt.Sprintf("7@2026-11-16@%d", remindAt(16, 17, 30).Unix()), alerts[0].key())
}

func TestRemindAlertsJSON(t *testing.T) {
	h := newRemindHarness(t)

	assert.Equal(t, "[]\n", h.mustRun("alerts", "--json"), "an empty list, never null")
	assert.Equal(t, "No reminder alerts.\n", h.mustRun("alerts"))

	// Due at 14:30 with a 10 minute lead: the lead banner went out at 14:20, five minutes ago.
	h.mustRun("add", "Team sync", "-p", "Work", "--at", "14:30", "--notify", "10m")
	lead := remindAt(16, 14, 20)
	assert.JSONEq(t, fmt.Sprintf(`[{
		"key": "1@2026-11-16@%d",
		"id": 1,
		"date": "2026-11-16",
		"at": %q,
		"title": "Team sync",
		"subtitle": "in 5m",
		"body": "14:30 · Work"
	}]`, lead.Unix(), lead.Format(time.RFC3339)), h.mustRun("alerts", "--json"))
	assert.Equal(t, "1  Team sync — in 5m · 14:30 · Work\n", h.mustRun("alerts"))

	h.mustRun("done", "1")
	assert.Equal(t, "[]\n", h.mustRun("alerts", "--json"))
}

func TestRemindAlertsNotificationsOff(t *testing.T) {
	h := newRemindHarness(t)
	h.mustRun("add", "Team sync", "--at", "14:20")
	require.NotEqual(t, "[]\n", h.mustRun("alerts", "--json"))

	h.rt.Config.Reminders.Notifications = false
	assert.Equal(t, "[]\n", h.mustRun("alerts", "--json"), "the tray would send nothing, so nothing is listed")
	assert.Equal(t, "No reminder alerts.\n", h.mustRun("alerts"))
}
