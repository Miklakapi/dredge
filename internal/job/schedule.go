package job

import (
	"context"
	"sync/atomic"
	"time"
)

// Schedule runs one job at a time, daily and on demand.
type Schedule struct {
	now     chan struct{}
	running atomic.Bool
}

func NewSchedule() *Schedule {
	return &Schedule{now: make(chan struct{}, 1)}
}

// RunNow asks for a run, unless one is already going or waiting.
func (s *Schedule) RunNow() {
	if s.running.CompareAndSwap(false, true) {
		s.now <- struct{}{}
	}
}

// Running is true from the moment a run is asked for until it ends.
func (s *Schedule) Running() bool {
	return s.running.Load()
}

// Daily runs every day at the given HH:MM of local time, until the context ends.
// It also runs at start when the last scheduled run was missed, or there was none.
func (s *Schedule) Daily(ctx context.Context, at string, lastRun time.Time, run func(context.Context)) error {
	clock, err := time.Parse("15:04", at)
	if err != nil {
		return err
	}

	do := func() {
		s.running.Store(true)
		defer s.running.Store(false)
		run(ctx)
	}

	if lastRun.Before(nextRun(time.Now(), clock).AddDate(0, 0, -1)) {
		do()
	}

	for {
		timer := time.NewTimer(time.Until(nextRun(time.Now(), clock)))

		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-s.now:
			timer.Stop()
			do()
		case <-timer.C:
			do()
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
