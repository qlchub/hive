package scheduling

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"time"
)

type scheduled struct {
	ctx      context.Context
	cancel   context.CancelFunc
	stopWake func() bool
	due      time.Time
	slot     *Slot
	async    bool
	run      func()
	reply    func(error)
}

func (j *scheduled) running() bool {
	return j.slot != nil && j.slot.running == j
}

func (j *scheduled) resolve(err error) {
	if j.reply == nil {
		return
	}
	j.stopWake()
	j.cancel()
	j.reply(err)
	j.reply = nil
}

func (j *scheduled) execute(s *Scheduler) (panicErr error) {
	defer func() {
		if v := recover(); v != nil {
			panicErr = fmt.Errorf("hive.Request.Schedule: panic: %v", v)
			if j.async {
				s.logger.Error("scheduled request panicked", "panic", v)
			}
		}
	}()
	stop := context.AfterFunc(s.ctx, j.cancel)
	defer stop()
	if s.ctx.Err() == nil && j.ctx.Err() == nil {
		j.run()
	}
	return nil
}

type completion struct {
	job      *scheduled
	panicErr error
}

type Scheduler struct {
	ctx     context.Context
	logger  *slog.Logger
	jobs    map[*scheduled]struct{}
	wake    chan struct{}
	done    chan completion
	timer   *time.Timer
	due     <-chan time.Time
	changed bool
}

func New(ctx context.Context, logger *slog.Logger) *Scheduler {
	return &Scheduler{ctx: ctx, logger: logger}
}

func (s *Scheduler) Wake() <-chan struct{}   { return s.wake }
func (s *Scheduler) Due() <-chan time.Time   { return s.due }
func (s *Scheduler) Done() <-chan completion { return s.done }
func (s *Scheduler) Changed() bool           { return s.changed }

func (s *Scheduler) add(j *scheduled) {
	if s.jobs == nil {
		s.jobs = make(map[*scheduled]struct{})
		s.wake = make(chan struct{}, 1)
		s.done = make(chan completion)
	}
	if slot := j.slot; slot != nil {
		if old := slot.pending; old != nil {
			s.discard(old, context.Canceled)
		}
		if j.async && slot.running != nil {
			slot.running.resolve(context.Canceled)
		}
		slot.pending = j
	}
	j.stopWake = context.AfterFunc(j.ctx, s.notify)
	s.jobs[j] = struct{}{}
	s.changed = true
}

func (s *Scheduler) notify() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Scheduler) discard(j *scheduled, err error) {
	j.resolve(err)
	if !j.running() {
		s.remove(j)
	}
}

func (s *Scheduler) Dispatch() {
	s.changed = false
	var next time.Time
	for j := range s.jobs {
		if s.ctx.Err() != nil {
			return
		}
		if err := j.ctx.Err(); err != nil {
			s.discard(j, err)
			continue
		}
		if j.slot != nil && j.slot.running != nil {
			continue
		}
		if time.Until(j.due) > 0 {
			if next.IsZero() || j.due.Before(next) {
				next = j.due
			}
			continue
		}
		s.start(j)
	}
	s.setTimer(next)
}

func (s *Scheduler) setTimer(next time.Time) {
	if next.IsZero() {
		if s.timer != nil {
			s.timer.Stop()
		}
		s.due = nil
		return
	}
	if s.timer == nil {
		s.timer = time.NewTimer(time.Until(next))
	} else {
		s.timer.Reset(time.Until(next))
	}
	s.due = s.timer.C
}

func (s *Scheduler) start(j *scheduled) {
	if j.async {
		j.slot.pending, j.slot.running = nil, j
		go func() {
			s.done <- completion{job: j, panicErr: j.execute(s)}
		}()
		return
	}
	panicErr := j.execute(s)
	s.Finish(completion{job: j, panicErr: panicErr})
	if panicErr != nil {
		panic(panicErr)
	}
}

func (s *Scheduler) Finish(c completion) {
	j := c.job
	s.remove(j)
	j.resolve(cmp.Or(j.ctx.Err(), s.ctx.Err(), c.panicErr))
}

func (s *Scheduler) remove(j *scheduled) {
	delete(s.jobs, j)
	if j.slot != nil {
		if j.running() {
			j.slot.running = nil
		} else {
			j.slot.pending = nil
		}
	}
}

func (s *Scheduler) Stop() {
	s.setTimer(time.Time{})
	for j := range s.jobs {
		s.discard(j, context.Canceled)
	}
	for len(s.jobs) > 0 {
		s.remove((<-s.done).job)
	}
}
