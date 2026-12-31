package file

import (
	"bufio"
	"context"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/go-faster/errors"

	"github.com/kriuchkov/tock/internal/adapters/repositories/fileio"
	coreErrors "github.com/kriuchkov/tock/internal/core/errors"
	"github.com/kriuchkov/tock/internal/core/models"
	"github.com/kriuchkov/tock/internal/core/ports"
)

type repository struct {
	filePath string
}

func NewRepository(filePath string) ports.ActivityRepository {
	return &repository{filePath: filePath}
}

func (r *repository) Find(_ context.Context, filter models.ActivityFilter) ([]models.Activity, error) {
	f, err := os.Open(r.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return []models.Activity{}, nil
		}
		return nil, errors.Wrap(err, "open file")
	}
	defer f.Close()

	var activities []models.Activity
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()

		if strings.TrimSpace(line) == "" {
			continue
		}

		act, parseErr := ParseActivity(line)
		if parseErr != nil {
			continue
		}

		if act == nil {
			continue
		}

		if filter.Project != nil && act.Project != *filter.Project {
			continue
		}
		if filter.Description != nil && act.Description != *filter.Description {
			continue
		}

		if !overlapsDateRange(*act, filter.FromDate, filter.ToDate) {
			continue
		}

		if filter.IsRunning != nil {
			if *filter.IsRunning && act.EndTime != nil {
				continue
			}
			if !*filter.IsRunning && act.EndTime == nil {
				continue
			}
		}

		activities = append(activities, *act)
	}
	if scanErr := scanner.Err(); scanErr != nil {
		return activities, errors.Wrap(scanErr, "scan file")
	}
	return activities, nil
}

func overlapsDateRange(act models.Activity, fromDate, toDate *time.Time) bool {
	actEnd := time.Now()
	if act.EndTime != nil {
		actEnd = *act.EndTime
	}

	if fromDate != nil && !actEnd.After(*fromDate) {
		return false
	}
	if toDate != nil && !act.StartTime.Before(*toDate) {
		return false
	}
	return true
}

func (r *repository) FindLast(_ context.Context) (*models.Activity, error) {
	f, err := os.Open(r.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, coreErrors.ErrActivityNotFound
		}
		return nil, errors.Wrap(err, "open file")
	}
	defer f.Close()

	var lastAct *models.Activity
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		act, parseErr := ParseActivity(line)
		if parseErr != nil {
			continue
		}
		if act != nil {
			// Keep the activity with the latest start time, the later line if they share a minute
			if lastAct == nil || !act.StartTime.Before(lastAct.StartTime) {
				lastAct = act
			}
		}
	}
	if scanErr := scanner.Err(); scanErr != nil {
		return nil, errors.Wrap(scanErr, "scan file")
	}
	if lastAct == nil {
		return nil, coreErrors.ErrActivityNotFound
	}
	return lastAct, nil
}

func (r *repository) Save(_ context.Context, activity models.Activity) error {
	return fileio.Update(r.filePath, func() error {
		return r.save(activity, func(models.Activity) bool { return true })
	})
}

// Append adds a new activity and keeps the ones that started in the same minute. Only the same
// work without any time in it is replaced, so stopping and continuing it at once leaves one line.
func (r *repository) Append(_ context.Context, activity models.Activity) error {
	return fileio.Update(r.filePath, func() error {
		return r.save(activity, func(stored models.Activity) bool {
			return sameWork(stored, activity) && (stored.EndTime == nil || !stored.EndTime.After(stored.StartTime))
		})
	})
}

func sameWork(a, b models.Activity) bool {
	return a.Project == b.Project && a.Description == b.Description
}

// save replaces the last line that started in the activity's minute if replaces accepts it,
// and adds a line otherwise.
func (r *repository) save(activity models.Activity, replaces func(models.Activity) bool) error {
	lines, err := r.readLines()
	if err != nil {
		if !os.IsNotExist(err) {
			return errors.Wrap(err, "read lines")
		}
		// File doesn't exist, will be created on write
		lines = []string{}
	}

	// Check if we are updating an existing activity
	updated := false
	// Iterate backwards to find the most recent entry (though StartTime should be unique)
	for i, v := range slices.Backward(lines) {
		if strings.TrimSpace(v) == "" {
			continue
		}
		act, _ := ParseActivity(v)
		// We identify the activity by StartTime.
		// Since file format might have lower precision (minutes), we compare formatted strings or truncated times.
		// Using Unix() comparison for simplicity, assuming minute precision is enough for uniqueness in this context.
		if act != nil && act.StartTime.Unix()/60 == activity.StartTime.Unix()/60 {
			if replaces(*act) {
				lines[i] = FormatActivity(activity)
				updated = true
			}
			break
		}
	}

	if !updated {
		lines = append(lines, FormatActivity(activity))
	}

	if writeErr := r.writeLines(lines); writeErr != nil {
		return errors.Wrap(writeErr, "write lines")
	}
	return nil
}

func (r *repository) Remove(_ context.Context, activity models.Activity) error {
	return fileio.Update(r.filePath, func() error { return r.remove(activity) })
}

func (r *repository) remove(activity models.Activity) error {
	lines, err := r.readLines()
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return errors.Wrap(err, "read lines")
	}

	target := findLine(lines, activity)
	if target < 0 {
		return errors.New("activity not found")
	}

	var newLines []string

	// Iterate over lines.
	// We want to avoid consecutive empty lines if removing an item causes it.
	// We implement a simple cleanup: remove consecutive empty lines.

	for i, line := range lines {
		if i == target {
			continue
		}
		trimmed := strings.TrimSpace(line)

		// If current line is empty, check if previous was also empty in our new list.
		if trimmed == "" {
			if len(newLines) == 0 {
				continue // Skip leading empty lines
			}
			if strings.TrimSpace(newLines[len(newLines)-1]) == "" {
				continue // Skip duplicate empty line
			}
			newLines = append(newLines, line)
			continue
		}
		newLines = append(newLines, line)
	}

	// Remove trailing empty line if it exists to avoid double newlines at EOF
	if len(newLines) > 0 {
		if strings.TrimSpace(newLines[len(newLines)-1]) == "" {
			newLines = newLines[:len(newLines)-1]
		}
	}

	if err = r.writeLines(newLines); err != nil {
		return errors.Wrap(err, "write lines")
	}
	return nil
}

// findLine returns the index of the activity's line, or -1. If several activities start at
// the same time, the one with the same project and description wins.
func findLine(lines []string, activity models.Activity) int {
	found := -1
	for i, line := range lines {
		act, err := ParseActivity(line)
		if err != nil || !act.StartTime.Equal(activity.StartTime) {
			continue
		}
		if sameWork(*act, activity) {
			return i
		}
		found = i
	}
	return found
}

func (r *repository) readLines() ([]string, error) {
	f, err := os.Open(r.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, err
		}
		return nil, errors.Wrap(err, "open file")
	}
	defer f.Close()

	var lines []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if scanErr := scanner.Err(); scanErr != nil {
		return nil, errors.Wrap(scanErr, "scan file")
	}
	return lines, nil
}

func (r *repository) writeLines(lines []string) error {
	var sb strings.Builder
	for _, line := range lines {
		sb.WriteString(line)
		sb.WriteByte('\n')
	}
	return fileio.WriteAtomic(r.filePath, []byte(sb.String()))
}
