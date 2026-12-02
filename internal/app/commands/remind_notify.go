package commands

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/go-faster/errors"

	"github.com/kriuchkov/tock/internal/app/localization"
	"github.com/kriuchkov/tock/internal/core/models"
	"github.com/kriuchkov/tock/internal/core/ports"
	"github.com/kriuchkov/tock/internal/timeutil"
)

const (
	// reminderNotifyGrace is how late a notification still goes out, e.g. after the Mac wakes up;
	// older ones are left to the overdue badge and lists.
	reminderNotifyGrace = 15 * time.Minute
	// trayReminderDays is how many days ahead the tray loads, enough for notify lead times up to a week.
	trayReminderDays = 8
)

// reminderNotification is one banner.
type reminderNotification struct {
	Title    string
	Subtitle string
	Body     string
}

// reminderNotifier decides which notifications are due. It remembers what it sent while the
// moment is within the grace window, so each one goes out once.
type reminderNotifier struct {
	loc  *localization.Localizer
	tf   *timeutil.Formatter
	sent map[string]time.Time
}

func newReminderNotifier(loc *localization.Localizer, tf *timeutil.Formatter) *reminderNotifier {
	return &reminderNotifier{loc: loc, tf: tf, sent: make(map[string]time.Time)}
}

// notifyMoment is when a banner for an occurrence goes out; snooze marks the one a snooze adds.
type notifyMoment struct {
	at     time.Time
	snooze bool
}

// notifyMoments are the banners of an occurrence in time order: the lead time before a timed one
// and its due time, the morning for an all-day one, plus the end of a snooze.
func notifyMoments(occurrence models.ReminderOccurrence) []notifyMoment {
	var moments []notifyMoment
	switch {
	case occurrence.Reminder.AllDay:
		moments = []notifyMoment{{at: occurrence.NotifyAt()}}
	case occurrence.Reminder.Notify > 0:
		moments = []notifyMoment{{at: occurrence.NotifyAt()}, {at: occurrence.Due}}
	default:
		moments = []notifyMoment{{at: occurrence.Due}}
	}
	if until := occurrence.State.SnoozedUntil; until != nil {
		moments = append(moments, notifyMoment{at: *until, snooze: true})
		sort.SliceStable(moments, func(i, j int) bool { return moments[i].at.Before(moments[j].at) })
	}
	return moments
}

// reminderAlert is a notification due now: the moment of an occurrence it goes out for.
type reminderAlert struct {
	occurrence models.ReminderOccurrence
	moment     notifyMoment
}

// key names the alert by reminder ID, occurrence day and moment, so it is sent once.
func (a reminderAlert) key() string {
	return fmt.Sprintf("%d@%s@%d", a.occurrence.Reminder.ID, a.occurrence.Key(), a.moment.at.Unix())
}

// dueAlerts returns the alerts due at now: for each occurrence the latest of its moments that came
// due within reminderNotifyGrace, so when several are due at once only the latest goes out. A done
// occurrence has none, and a missed one only when it was snoozed.
func dueAlerts(occurrences []models.ReminderOccurrence, now time.Time) []reminderAlert {
	var alerts []reminderAlert
	for _, occurrence := range occurrences {
		if occurrence.State.DoneAt != nil || (occurrence.Missed && occurrence.State.SnoozedUntil == nil) {
			continue
		}

		var latest notifyMoment
		found := false
		for _, moment := range notifyMoments(occurrence) {
			if !moment.at.After(now) && now.Sub(moment.at) < reminderNotifyGrace {
				latest, found = moment, true
			}
		}
		if found {
			alerts = append(alerts, reminderAlert{occurrence: occurrence, moment: latest})
		}
	}
	return alerts
}

// alertOccurrences loads the occurrences whose alerts can be due at now, as the tray does: the
// loaded window plus the overdue ones, which reach occurrences snoozed from older days.
func alertOccurrences(ctx context.Context, svc ports.ReminderResolver, now time.Time) ([]models.ReminderOccurrence, error) {
	from, to := reminderLoadWindow(now)
	occurrences, err := svc.Occurrences(ctx, from, to, now)
	if err != nil {
		return nil, errors.Wrap(err, "list reminders")
	}
	overdue, err := svc.Overdue(ctx, now)
	if err != nil {
		return nil, errors.Wrap(err, "list overdue reminders")
	}
	return models.MergeOccurrences(overdue, occurrences), nil
}

// reminderLoadWindow is the span the tray loads occurrences from: yesterday to trayReminderDays ahead.
func reminderLoadWindow(now time.Time) (time.Time, time.Time) {
	today, _ := timeutil.LocalDayBounds(now)
	return today.AddDate(0, 0, -1), today.AddDate(0, 0, trayReminderDays)
}

// due returns the alerts due by now that were not sent yet, and remembers them as sent.
func (n *reminderNotifier) due(occurrences []models.ReminderOccurrence, now time.Time) []reminderNotification {
	for key, at := range n.sent {
		if now.Sub(at) >= reminderNotifyGrace {
			delete(n.sent, key)
		}
	}

	var out []reminderNotification
	for _, alert := range dueAlerts(occurrences, now) {
		key := alert.key()
		if _, sent := n.sent[key]; sent {
			continue
		}
		n.sent[key] = alert.moment.at
		out = append(out, n.notification(alert.occurrence, alert.moment, now))
	}
	return out
}

// notification builds the banner: the title, when it is due, then time, project and repeat.
func (n *reminderNotifier) notification(occurrence models.ReminderOccurrence, moment notifyMoment, now time.Time) reminderNotification {
	reminder := occurrence.Reminder

	subtitle := n.loc.Text("remind.notify.due_now")
	switch {
	case reminder.AllDay && !moment.snooze:
		subtitle = n.loc.Text("remind.status.today")
	case !reminder.AllDay && moment.at.Before(occurrence.Due):
		subtitle = n.loc.Format("remind.status.in", formatSpan(occurrence.Due.Sub(now)))
	}

	parts := []string{formatReminderClock(n.loc, n.tf, occurrence.Due, reminder.AllDay)}
	if reminder.Project != "" {
		parts = append(parts, reminder.Project)
	}
	if repeat := formatRepeat(n.loc, reminder); repeat != "" {
		parts = append(parts, n.loc.Format("remind.repeats", repeat))
	}
	return reminderNotification{Title: reminder.Title, Subtitle: subtitle, Body: strings.Join(parts, " · ")}
}
