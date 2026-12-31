package file

import (
	"fmt"
	"strings"
	"time"

	"github.com/go-faster/errors"

	"github.com/kriuchkov/tock/internal/core/models"
)

var ErrSkip = errors.New("skip line")

const (
	timeLayoutMin = "2006-01-02 15:04"
	timeLayoutSec = "2006-01-02 15:04:05"
)

func ParseActivity(line string) (*models.Activity, error) {
	parts := splitFields(line)
	if len(parts) < 3 {
		return nil, ErrSkip // Not an activity line
	}

	timePart := strings.TrimSpace(parts[0])
	project := strings.TrimSpace(parts[1])
	// Lines written before "|" was escaped can hold more fields; they belong to the description.
	description := strings.TrimSpace(strings.Join(parts[2:], "|"))

	var start, end time.Time
	var err error

	if strings.Contains(timePart, " - ") {
		times := strings.Split(timePart, " - ")
		start, err = parseTime(times[0])
		if err != nil {
			return nil, errors.Wrap(err, "parse start time")
		}
		end, err = parseTime(times[1])
		if err != nil {
			return nil, errors.Wrap(err, "parse end time")
		}
		return &models.Activity{
			StartTime:   start,
			EndTime:     &end,
			Project:     project,
			Description: description,
		}, nil
	}

	start, err = parseTime(timePart)
	if err != nil {
		return nil, errors.Wrap(err, "parse start time")
	}

	return &models.Activity{
		StartTime:   start,
		EndTime:     nil,
		Project:     project,
		Description: description,
	}, nil
}

func parseTime(s string) (time.Time, error) {
	t, err := time.ParseInLocation(timeLayoutMin, s, time.Local)
	if err == nil {
		return t, nil
	}
	return time.ParseInLocation(timeLayoutSec, s, time.Local)
}

// escapeField escapes a field the way Bartib does, so "|" inside it doesn't end it.
func escapeField(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `|`, `\|`)
}

// splitFields splits a line at each unescaped "|" and unescapes the fields. A backslash
// before any other character is kept, since it was typed by hand or saved unescaped.
func splitFields(line string) []string {
	var fields []string
	var field strings.Builder
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '\\' && i+1 < len(line) && (line[i+1] == '\\' || line[i+1] == '|'):
			i++
			field.WriteByte(line[i])
		case line[i] == '|':
			fields = append(fields, field.String())
			field.Reset()
		default:
			field.WriteByte(line[i])
		}
	}
	return append(fields, field.String())
}

func FormatActivity(a models.Activity) string {
	startStr := a.StartTime.Format(timeLayoutMin)
	project := escapeField(a.Project)
	description := escapeField(a.Description)

	if a.EndTime != nil {
		endStr := a.EndTime.Format(timeLayoutMin)
		return fmt.Sprintf("%s - %s | %s | %s", startStr, endStr, project, description)
	}
	return fmt.Sprintf("%s | %s | %s", startStr, project, description)
}
