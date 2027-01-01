package job

import (
	"context"
	"sync/atomic"
	"time"
)

// Part is what a run does. The daily one does everything, the buttons of the page one part each.
type Part int

const (
	Everything      Part = iota
	Vulnerabilities      // Scans the apps and the servers for CVEs.
	Updates              // Looks for newer versions of the images.
)

// Request is a run of a part, or of the same part for one server or repository only.
type Request struct {
	Part       Part
	Server     string
	Repository string
}

// Schedule runs one job at a time, daily and on demand.
type Schedule struct {
	asked   chan Request
	running atomic.Int32 // The part of the run that is going or waiting, plus one. Zero when none.
}

func NewSchedule() *Schedule {
	return &Schedule{asked: make(chan Request, 1)}
}

// RunVulnerabilities asks for a scan of everything for CVEs, unless a run is already going or waiting.
func (s *Schedule) RunVulnerabilities() {
	s.ask(Request{Part: Vulnerabilities})
}

// RunUpdates asks for a look for newer versions, on the same terms.
func (s *Schedule) RunUpdates() {
	s.ask(Request{Part: Updates})
}

// RunServer asks for a scan of one server for CVEs, on the same terms.
func (s *Schedule) RunServer(name string) {
	s.ask(Request{Part: Vulnerabilities, Server: name})
}

// RunRepository asks for a scan of one repository, on the same terms.
func (s *Schedule) RunRepository(name string) {
	s.ask(Request{Part: Vulnerabilities, Repository: name})
}

// RunRepositoryUpdates asks for a look for newer dependencies of one repository, on the same terms.
func (s *Schedule) RunRepositoryUpdates(name string) {
	s.ask(Request{Part: Updates, Repository: name})
}

// RunServerUpdates asks for a look for newer packages of one server, on the same terms.
func (s *Schedule) RunServerUpdates(name string) {
	s.ask(Request{Part: Updates, Server: name})
}

func (s *Schedule) ask(request Request) {
	if s.running.CompareAndSwap(0, int32(request.Part)+1) {
		s.asked <- request
	}
}

// Scanning is true from the moment a scan for CVEs is asked for until it ends.
func (s *Schedule) Scanning() bool {
	return s.runs(Vulnerabilities)
}

// Checking is true from the moment a look for newer versions is asked for until it ends.
func (s *Schedule) Checking() bool {
	return s.runs(Updates)
}

func (s *Schedule) runs(part Part) bool {
	running := Part(s.running.Load() - 1)
	return s.running.Load() != 0 && (running == Everything || running == part)
}

// Daily runs everything every day at the given HH:MM of local time, until the context ends.
// It also runs at start when the last scheduled run was missed, or there was none.
func (s *Schedule) Daily(ctx context.Context, at string, lastRun time.Time, run func(ctx context.Context, request Request)) error {
	clock, err := time.Parse("15:04", at)
	if err != nil {
		return err
	}

	do := func(request Request) {
		s.running.Store(int32(request.Part) + 1)
		defer s.running.Store(0)
		run(ctx, request)
	}

	if lastRun.Before(nextRun(time.Now(), clock).AddDate(0, 0, -1)) {
		do(Request{})
	}

	for {
		timer := time.NewTimer(time.Until(nextRun(time.Now(), clock)))

		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case request := <-s.asked:
			timer.Stop()
			do(request)
		case <-timer.C:
			do(Request{})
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
