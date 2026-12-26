// Package job runs long work one piece at a time and tells everyone who is
// watching how far it has come.
package job

import (
	"context"
	"errors"
	"fmt"
	"math"
	"runtime/debug"
	"sync"
)

// States of a job.
const (
	Idle    = "idle"
	Running = "running"
	Done    = "done"
	Failed  = "error"
)

// Job is what the interface shows about the current or last update.
type Job struct {
	State      string  `json:"state"`
	Step       string  `json:"step"`
	Detail     string  `json:"detail"`
	Pct        float64 `json:"pct"`
	Error      string  `json:"error"`
	NewVersion string  `json:"newVersion"`
}

// ErrClosed means that the app is closing.
var ErrClosed = errors.New("LawBot is closing.")

// ErrBusy means that another job is still running.
var ErrBusy = errors.New("An update is already running.")

// Report passes progress on. pct is 0 to 100 for the whole job.
type Report func(step string, pct float64, detail string)

// Work does the job. It returns a sentence about the result and the version of
// the data that is now in use. The text of an error is shown to the person.
type Work func(ctx context.Context, report Report) (detail, version string, err error)

// Runner holds the current job.
type Runner struct {
	// Log, when set, gets errors that are only of use to a developer.
	Log func(format string, args ...any)

	mu     sync.Mutex
	now    Job
	watch  map[chan Job]bool
	cancel context.CancelFunc
	ended  chan struct{}
	closed bool
}

// NewRunner returns an idle runner.
func NewRunner() *Runner {
	return &Runner{now: Job{State: Idle}, watch: map[chan Job]bool{}}
}

// Now returns the state of the current or last job.
func (r *Runner) Now() Job {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.now
}

// Running reports whether a job is at work.
func (r *Runner) Running() bool { return r.Now().State == Running }

// Watch returns a channel that always holds the newest state. Call the returned
// function when done.
func (r *Runner) Watch() (<-chan Job, func()) {
	c := make(chan Job, 1)
	r.mu.Lock()
	defer r.mu.Unlock()
	c <- r.now
	r.watch[c] = true
	return c, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		delete(r.watch, c)
	}
}

// set stores the new state and hands it to everyone who watches. A slow watcher
// misses steps in between, never the last one.
func (r *Runner) set(j Job) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if j == r.now {
		return
	}
	r.now = j
	for c := range r.watch {
		select {
		case <-c:
		default:
		}
		c <- j
	}
}

// Start begins work and returns at once. It fails with ErrBusy when a job is
// still running.
func (r *Runner) Start(first string, work Work) error {
	r.mu.Lock()
	if r.now.State == Running {
		r.mu.Unlock()
		return ErrBusy
	}
	if r.closed {
		r.mu.Unlock()
		return ErrClosed
	}
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	r.cancel, r.ended = cancel, ended
	r.now.State = Running // claimed before the lock is given up
	r.mu.Unlock()
	r.set(Job{State: Running, Step: first})

	go func() {
		defer close(ended)
		defer cancel()
		var last float64
		detail, version, err := r.run(ctx, work, func(step string, pct float64, detail string) {
			if math.IsNaN(pct) || pct < last {
				pct = last // a bar that runs backwards helps nobody
			}
			last = min(pct, 100)
			r.set(Job{State: Running, Step: step, Pct: math.Round(last*10) / 10, Detail: detail})
		})
		if err != nil {
			r.logf("update failed: %+v", err)
			r.set(Job{State: Failed, Error: err.Error(), Pct: last})
			return
		}
		r.set(Job{State: Done, Step: "Done", Pct: 100, Detail: detail, NewVersion: version})
	}()
	return nil
}

func (r *Runner) run(ctx context.Context, work Work, report Report) (detail, version string, err error) {
	defer func() {
		if p := recover(); p != nil {
			r.logf("update crashed: %v\n%s", p, debug.Stack())
			err = errors.New("The update stopped because of a fault in LawBot. Your current copy was not changed.")
		}
	}()
	return work(ctx, report)
}

func (r *Runner) logf(format string, args ...any) {
	if r.Log != nil {
		r.Log(format, args...)
	}
}

// Stop asks a running job to end and waits for it. No job can start after it.
func (r *Runner) Stop() {
	r.mu.Lock()
	r.closed = true
	cancel, ended := r.cancel, r.ended
	r.mu.Unlock()
	if cancel != nil {
		cancel()
		<-ended
	}
}

// Within returns a Report that maps 0 to 100 onto a part of a larger job.
func Within(r Report, from, to float64) Report {
	return func(step string, pct float64, detail string) {
		r(step, from+(to-from)*max(0, min(pct, 100))/100, detail)
	}
}

// MB writes a size the way people read it.
func MB(n int64) string { return fmt.Sprintf("%.0f MB", float64(n)/1e6) }
