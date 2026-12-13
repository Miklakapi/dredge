package job

import (
	"context"
	"time"
)

// Daily runs every day at the given HH:MM of local time, until the context ends.
// It also runs at start when the last scheduled run was missed, or there was none.
func Daily(ctx context.Context, at string, lastRun time.Time, run func(context.Context)) error {
	clock, err := time.Parse("15:04", at)
	if err != nil {
		return err
	}

	if lastRun.Before(nextRun(time.Now(), clock).AddDate(0, 0, -1)) {
		run(ctx)
	}

	for {
		timer := time.NewTimer(time.Until(nextRun(time.Now(), clock)))

		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
			run(ctx)
		}
	}
}

// nextRun is the first time after now with the hour and minute of the clock.
func nextRun(now, clock time.Time) time.Time {
	year, month, day := now.Date()
	next := time.Date(year, month, day, clock.Hour(), clock.Minute(), 0, 0, now.Location())

	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}

	return next
}
