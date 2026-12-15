package scheduling

import (
	"cmp"
	"context"
	"errors"
	"time"
)

type Slot struct {
	pending *scheduled
	running *scheduled
}

type Options struct {
	delay   time.Duration
	slot    *Slot
	async   bool
	invalid bool
}

func After(delay time.Duration) func(*Options) {
	return func(opts *Options) { opts.delay = delay }
}

func ReplacePending(slot *Slot) func(*Options) {
	return withSlot(slot, false)
}

func Latest(slot *Slot) func(*Options) {
	return withSlot(slot, true)
}

func withSlot(slot *Slot, async bool) func(*Options) {
	return func(opts *Options) {
		if slot == nil || opts.slot != nil {
			opts.invalid = true
		}
		opts.slot, opts.async = slot, async
	}
}

func (s *Scheduler) Schedule[T any, O ~func(*Options)](ctx context.Context, run func(context.Context) (T, error), reply func(T, error), opts ...O) {
	var zero T
	var options Options
	for _, opt := range opts {
		if opt == nil {
			options.invalid = true
			break
		}
		opt(&options)
	}
	if s == nil || options.invalid || run == nil {
		reply(zero, errors.New("hive.Request.Schedule: invalid actor, function or options"))
		return
	}

	work, cancel := context.WithCancel(ctx)
	if err := cmp.Or(work.Err(), s.ctx.Err()); err != nil {
		cancel()
		reply(zero, err)
		return
	}
	var result T
	var runErr error
	s.add(&scheduled{
		ctx:    work,
		cancel: cancel,
		due:    time.Now().Add(options.delay),
		slot:   options.slot,
		async:  options.async,
		run:    func() { result, runErr = run(work) },
		reply: func(err error) {
			if err != nil {
				reply(zero, err)
				return
			}
			reply(result, runErr)
		},
	})
}
