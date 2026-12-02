package models

import (
	"encoding/json"
	"slices"
	"time"
)

type StartActivityRequest struct {
	Description string
	Project     string
	StartTime   time.Time
	Notes       string
	Tags        []string
}

type StopActivityRequest struct {
	EndTime time.Time
	Notes   string
	Tags    []string
}

// ContinueActivityRequest starts one of the recent activities again. Empty fields keep its values.
type ContinueActivityRequest struct {
	// Index picks the activity in GetRecent order, 0 being the latest.
	Index       int
	Description string
	Project     string
	StartTime   time.Time
	Notes       string
	Tags        []string
}

type AddActivityRequest struct {
	Description string
	Project     string
	StartTime   time.Time
	EndTime     time.Time
	Notes       string
	Tags        []string
}

type ActivityFilter struct {
	FromDate    *time.Time
	ToDate      *time.Time
	Project     *string
	Description *string
	IsRunning   *bool
}

type Report struct {
	Activities []Activity
	// Keys[i] is the DATE-INDEX key of Activities[i], numbered by the day the entry
	// really started, so it resolves to the same entry in edit and remove.
	Keys          []string
	TotalDuration time.Duration
	ByProject     map[string]ProjectReport
}

// ReportEntry is an activity with its DATE-INDEX key.
type ReportEntry struct {
	Key      string
	Activity Activity
}

// MarshalJSON writes the activity's JSON with a "key" field.
func (e ReportEntry) MarshalJSON() ([]byte, error) {
	type Alias Activity
	return json.Marshal(&struct {
		Alias

		Duration string `json:"duration"`
		Key      string `json:"key"`
	}{
		Alias:    Alias(e.Activity),
		Duration: e.Activity.DurationString(),
		Key:      e.Key,
	})
}

// Entries returns the activities with their keys, in report order.
func (r *Report) Entries() []ReportEntry {
	entries := make([]ReportEntry, len(r.Activities))
	for i, activity := range r.Activities {
		entries[i] = ReportEntry{Activity: activity}
		if i < len(r.Keys) {
			entries[i].Key = r.Keys[i]
		}
	}
	return entries
}

// ProjectEntries returns the project's activities with their keys, in report order.
func (r *Report) ProjectEntries(project string) []ReportEntry {
	var entries []ReportEntry
	for _, entry := range r.Entries() {
		if entry.Activity.Project == project {
			entries = append(entries, entry)
		}
	}
	return entries
}

type ProjectReport struct {
	ProjectName string
	Duration    time.Duration
	Activities  []Activity
}

// UpdateActivityRequest describes a partial update of an existing activity.
// Nil fields keep the current value.
type UpdateActivityRequest struct {
	Description  *string
	Project      *string
	StartTime    *time.Time
	EndTime      *time.Time
	ClearEndTime bool
	Notes        *string
	Tags         *[]string
}

// IsEmpty reports whether the request carries no change at all.
func (r UpdateActivityRequest) IsEmpty() bool {
	return r.Description == nil && r.Project == nil && r.StartTime == nil &&
		r.EndTime == nil && !r.ClearEndTime && r.Notes == nil && r.Tags == nil
}

// Apply returns a copy of activity with the requested fields replaced.
func (r UpdateActivityRequest) Apply(activity Activity) Activity {
	updated := activity

	if r.Description != nil {
		updated.Description = *r.Description
	}
	if r.Project != nil {
		updated.Project = *r.Project
	}
	if r.StartTime != nil {
		updated.StartTime = *r.StartTime
	}

	switch {
	case r.ClearEndTime:
		updated.EndTime = nil
	case r.EndTime != nil:
		endTime := *r.EndTime
		updated.EndTime = &endTime
	}

	if r.Notes != nil {
		updated.Notes = *r.Notes
	}
	if r.Tags != nil {
		updated.Tags = slices.Clone(*r.Tags)
	}
	return updated
}

// MoveActivityToDay moves an activity to another day, keeping its time of day
// and its duration.
func MoveActivityToDay(activity Activity, day time.Time) Activity {
	startTime := time.Date(
		day.Year(), day.Month(), day.Day(),
		activity.StartTime.Hour(), activity.StartTime.Minute(), activity.StartTime.Second(), 0,
		activity.StartTime.Location(),
	)
	return RescheduleActivity(activity, startTime)
}

// RescheduleActivity moves an activity to a new start time, keeping its duration.
func RescheduleActivity(activity Activity, startTime time.Time) Activity {
	rescheduled := activity
	rescheduled.StartTime = startTime

	if activity.EndTime != nil {
		endTime := activity.EndTime.Add(startTime.Sub(activity.StartTime))
		rescheduled.EndTime = &endTime
	}
	return rescheduled
}
