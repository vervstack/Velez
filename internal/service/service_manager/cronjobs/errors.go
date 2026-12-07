package cronjobs

import (
	"go.redsock.ru/rerrors"
)

var (
	errInvalidSchedule     = rerrors.New("cron schedule must have five fields")
	errInvalidJob          = rerrors.New("invalid cron job")
	errJobNotFound         = rerrors.New("cron job not found")
	errCronContainerFailed = rerrors.New("cron container failed")
	errWait                = rerrors.New("cron container wait failed")
	errHookFailed          = rerrors.New("cron hook failed")
)
