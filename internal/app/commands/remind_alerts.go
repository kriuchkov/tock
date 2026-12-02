package commands

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"
)

type remindAlertsOptions struct {
	JSONOutput bool
}

func newRemindAlertsCmd() *cobra.Command {
	var opts remindAlertsOptions

	cmd := &cobra.Command{
		Use:   "alerts",
		Short: defaultText("remind.alerts.short"),
		Long:  defaultText("remind.alerts.long"),
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return runRemindAlerts(cmd, &opts) },
	}

	cmd.Flags().BoolVar(&opts.JSONOutput, "json", false, defaultText("remind.flag.json"))
	return cmd
}

// reminderAlertJSON is the JSON form of one alert.
type reminderAlertJSON struct {
	Key      string `json:"key"`
	ID       int    `json:"id"`
	Date     string `json:"date"`
	At       string `json:"at"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Body     string `json:"body"`
}

// runRemindAlerts prints the notifications the tray would send now. It keeps no state, so an alert
// stays listed for reminderNotifyGrace; its key tells repeats apart. With reminders.notifications
// off the tray sends none, so there are none to list either.
func runRemindAlerts(cmd *cobra.Command, opts *remindAlertsOptions) error {
	svc, err := getReminderService(cmd)
	if err != nil {
		return err
	}
	now := reminderNow()
	rt := getRuntime(cmd)

	var alerts []reminderAlert
	if rt.Config.Reminders.Notifications {
		occurrences, loadErr := alertOccurrences(cmd.Context(), svc, now)
		if loadErr != nil {
			return loadErr
		}
		alerts = dueAlerts(occurrences, now)
	}

	banners := newReminderNotifier(rt.Localizer, rt.TimeFormatter)
	out := cmd.OutOrStdout()

	if opts.JSONOutput {
		items := make([]reminderAlertJSON, 0, len(alerts))
		for _, alert := range alerts {
			banner := banners.notification(alert.occurrence, alert.moment, now)
			items = append(items, reminderAlertJSON{
				Key:      alert.key(),
				ID:       alert.occurrence.Reminder.ID,
				Date:     alert.occurrence.Key(),
				At:       alert.moment.at.Format(time.RFC3339),
				Title:    banner.Title,
				Subtitle: banner.Subtitle,
				Body:     banner.Body,
			})
		}
		return writeJSONTo(out, items)
	}

	if len(alerts) == 0 {
		fmt.Fprintln(out, text(cmd, "remind.alerts.empty"))
		return nil
	}
	for _, alert := range alerts {
		banner := banners.notification(alert.occurrence, alert.moment, now)
		fmt.Fprintln(out, text(cmd, "remind.alerts.line", alert.occurrence.Reminder.ID, banner.Title, banner.Subtitle, banner.Body))
	}
	return nil
}
