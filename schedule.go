package hive

import (
	"context"
	"time"

	"github.com/qlchub/hive/v2/internal/features/scheduling"
)

type Slot struct {
	state scheduling.Slot
}

func (s *Slot) internal() *scheduling.Slot {
	if s == nil {
		return nil
	}
	return &s.state
}

type scheduleOptions = scheduling.Options

type ScheduleOption func(*scheduleOptions)

func After(delay time.Duration) ScheduleOption {
	return scheduling.After(delay)
}

func ReplacePending(slot *Slot) ScheduleOption {
	return scheduling.ReplacePending(slot.internal())
}

func Latest(slot *Slot) ScheduleOption {
	return scheduling.Latest(slot.internal())
}

func (r *Request[Q, T]) Schedule(actor *Context, run func(context.Context) (T, error), opts ...ScheduleOption) {
	var scheduler *scheduling.Scheduler
	if actor != nil {
		scheduler = actor.scheduler
	}
	scheduler.Schedule(ExtractContext(r), run, func(value T, err error) {
		r.Response() <- DataResponse[T]{Data: value, Error: err}
	}, opts...)
}
