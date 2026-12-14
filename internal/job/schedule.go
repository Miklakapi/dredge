package job

import (
	"context"
	"sync/atomic"
	"time"
)

// Schedule runs one job at a time, daily and on demand.
type Schedule struct {
	asked   chan string // The server to scan, empty for everything.
	running atomic.Bool
}

func NewSchedule() *Schedule {
	return &Schedule{asked: make(chan string, 1)}
}

// RunNow asks for a run of everything, unless one is already going or waiting.
func (s *Schedule) RunNow() {
	s.ask("")
}

// RunServer asks for a run of one server, on the same terms.
func (s *Schedule) RunServer(name string) {
	s.ask(name)
}

func (s *Schedule) ask(server string) {
	if s.running.CompareAndSwap(false, true) {
		s.asked <- server
	}
}

// Running is true from the moment a run is asked for until it ends.
func (s *Schedule) Running() bool {
	return s.running.Load()
}

// Daily runs every day at the given HH:MM of local time, until the context ends.
// It also runs at start when the last scheduled run was missed, or there was none.
func (s *Schedule) Daily(ctx context.Context, at string, lastRun time.Time, run func(ctx context.Context, server string)) error {
	clock, err := time.Parse("15:04", at)
	if err != nil {
		return err
	}

	do := func(server string) {
		s.running.Store(true)
		defer s.running.Store(false)
		run(ctx, server)
	}

	if lastRun.Before(nextRun(time.Now(), clock).AddDate(0, 0, -1)) {
		do("")
	}

	for {
		timer := time.NewTimer(time.Until(nextRun(time.Now(), clock)))

		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case server := <-s.asked:
			timer.Stop()
			do(server)
		case <-timer.C:
			do("")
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
