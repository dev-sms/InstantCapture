package ui

import (
	"sync"

	"instantcapture/internal/exporter"
)

// taskQueue runs work off the UI goroutine on one worker, in request order, so
// an older clipboard copy or window change can never undo a newer one.
type taskQueue struct {
	jobs    chan task
	ready   chan struct{}
	pending sync.WaitGroup

	mu       sync.Mutex
	finished []func()
}

type task struct {
	work func() error
	done func(error)
}

func newTaskQueue() *taskQueue {
	q := &taskQueue{jobs: make(chan task, 16), ready: make(chan struct{}, 1)}
	go q.run()
	return q
}

func (q *taskQueue) run() {
	for job := range q.jobs {
		err := job.work()
		q.mu.Lock()
		q.finished = append(q.finished, func() { job.done(err) })
		q.mu.Unlock()
		// Never block here: the UI goroutine may be inside wait.
		select {
		case q.ready <- struct{}{}:
		default:
		}
		q.pending.Done()
	}
}

func (q *taskQueue) submit(job task) {
	q.pending.Add(1)
	q.jobs <- job
}

func (q *taskQueue) takeFinished() []func() {
	q.mu.Lock()
	defer q.mu.Unlock()
	finished := q.finished
	q.finished = nil
	return finished
}

func (q *taskQueue) wait() {
	q.pending.Wait()
}

// export runs work on the export worker and done on the UI goroutine. Without
// a queue, both run immediately.
func (u *windowUI) export(work func() error, done func(error)) {
	if u.exports == nil {
		done(work())
		return
	}
	u.exports.submit(task{work: work, done: done})
}

func (u *windowUI) applyFinishedExports() {
	for _, done := range u.exports.takeFinished() {
		done()
	}
	u.scheduleOSMemoryRelease(0)
}

// prepareCopy renders on the UI goroutine; the result is a fresh buffer, so the
// returned work is safe to run elsewhere while editing continues.
func (u *windowUI) prepareCopy() (func() error, error) {
	u.cancelRotation()
	if u.copyImage != nil {
		return u.copyImage, nil
	}
	img, err := u.controller.RenderedImage()
	if err != nil {
		return nil, err
	}
	options := clipboardOptions(u.appConfig)
	return func() error { return exporter.CopyImage(img, options) }, nil
}

func (u *windowUI) copyImageAsync(done func(error)) {
	work, err := u.prepareCopy()
	if err != nil {
		done(err)
		return
	}
	u.export(work, done)
}

// copyImageToClipboard copies before returning, after any queued exports.
func (u *windowUI) copyImageToClipboard() error {
	if u.exports != nil {
		u.exports.wait()
	}
	work, err := u.prepareCopy()
	if err != nil {
		return err
	}
	return work()
}
