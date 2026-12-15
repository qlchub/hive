package hive

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"
)

type Slot struct {
	pending *scheduled
	running *scheduled
}

type ScheduleOption func(*scheduleOptions)

type scheduleOptions struct {
	delay   time.Duration
	slot    *Slot
	async   bool
	invalid bool
}

func After(delay time.Duration) ScheduleOption {
	return func(opts *scheduleOptions) { opts.delay = delay }
}

func ReplacePending(slot *Slot) ScheduleOption {
	return withSlot(slot, false)
}

func Latest(slot *Slot) ScheduleOption {
	return withSlot(slot, true)
}

func withSlot(slot *Slot, async bool) ScheduleOption {
	return func(opts *scheduleOptions) {
		if slot == nil || opts.slot != nil {
			opts.invalid = true
		}
		opts.slot, opts.async = slot, async
	}
}

func (r *Request[Q, T]) Schedule(actor *Context, run func(context.Context) (T, error), opts ...ScheduleOption) {
	var options scheduleOptions
	for _, opt := range opts {
		if opt == nil {
			options.invalid = true
			break
		}
		opt(&options)
	}
	if actor == nil || actor.scheduler == nil || options.invalid || run == nil {
		r.Response() <- DataResponse[T]{Error: errors.New("hive.Request.Schedule: invalid actor, function or options")}
		return
	}

	work, cancel := context.WithCancel(ExtractContext(r))
	if err := cmp.Or(work.Err(), actor.ProcessCtx().Err()); err != nil {
		cancel()
		r.Response() <- DataResponse[T]{Error: err}
		return
	}
	var result DataResponse[T]
	job := &scheduled{
		ctx:    work,
		cancel: cancel,
		due:    time.Now().Add(options.delay),
		slot:   options.slot,
		async:  options.async,
		run:    func() { result.Data, result.Error = run(work) },
		reply: func(err error) {
			if err != nil {
				r.Response() <- DataResponse[T]{Error: err}
				return
			}
			r.Response() <- result
		},
	}
	actor.scheduler.add(job)
}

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

func (j *scheduled) execute(actor *Context) (panicErr error) {
	defer func() {
		if v := recover(); v != nil {
			panicErr = fmt.Errorf("hive.Request.Schedule: panic: %v", v)
			if j.async {
				actor.Logger().Error("scheduled request panicked", "panic", v)
			}
		}
	}()
	stop := context.AfterFunc(actor.ProcessCtx(), j.cancel)
	defer stop()
	if actor.ProcessCtx().Err() == nil && j.ctx.Err() == nil {
		j.run()
	}
	return nil
}

type completion struct {
	job      *scheduled
	panicErr error
}

type scheduler struct {
	jobs    map[*scheduled]struct{}
	wake    chan struct{}
	done    chan completion
	timer   *time.Timer
	due     <-chan time.Time
	changed bool
}

func (s *scheduler) add(j *scheduled) {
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

func (s *scheduler) notify() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *scheduler) discard(j *scheduled, err error) {
	j.resolve(err)
	if !j.running() {
		s.remove(j)
	}
}

func (s *scheduler) dispatch(actor *Context) {
	s.changed = false
	var next time.Time
	for j := range s.jobs {
		if actor.ProcessCtx().Err() != nil {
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
		s.start(actor, j)
	}
	s.setTimer(next)
}

func (s *scheduler) setTimer(next time.Time) {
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

func (s *scheduler) start(actor *Context, j *scheduled) {
	if j.async {
		j.slot.pending, j.slot.running = nil, j
		go func() {
			s.done <- completion{job: j, panicErr: j.execute(actor)}
		}()
		return
	}
	panicErr := j.execute(actor)
	s.finish(actor, completion{job: j, panicErr: panicErr})
	if panicErr != nil {
		panic(panicErr)
	}
}

func (s *scheduler) finish(actor *Context, c completion) {
	j := c.job
	s.remove(j)
	j.resolve(cmp.Or(j.ctx.Err(), actor.ProcessCtx().Err(), c.panicErr))
}

func (s *scheduler) remove(j *scheduled) {
	delete(s.jobs, j)
	if j.slot != nil {
		if j.running() {
			j.slot.running = nil
		} else {
			j.slot.pending = nil
		}
	}
}

func (s *scheduler) stop() {
	s.setTimer(time.Time{})
	for j := range s.jobs {
		s.discard(j, context.Canceled)
	}
	for len(s.jobs) > 0 {
		s.remove((<-s.done).job)
	}
}
