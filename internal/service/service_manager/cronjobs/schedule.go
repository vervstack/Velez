package cronjobs

import (
	"strings"
	"time"

	"github.com/robfig/cron/v3"
	"go.redsock.ru/rerrors"
)

const (
	scheduleFields = 5
)

var scheduleParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

type Schedule struct {
	schedule cron.Schedule
}

func ParseSchedule(expression string) (Schedule, error) {
	if len(strings.Fields(expression)) != scheduleFields {
		return Schedule{}, rerrors.Wrap(errInvalidSchedule)
	}

	schedule, err := scheduleParser.Parse(expression)
	if err != nil {
		return Schedule{}, rerrors.Wrap(err, "error parsing cron schedule")
	}

	return Schedule{schedule: schedule}, nil
}

func (s Schedule) Next(after time.Time) time.Time {
	return s.schedule.Next(after.UTC()).UTC()
}
