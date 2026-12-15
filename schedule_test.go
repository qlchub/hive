package hive_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/qlchub/hive/v2"
	"github.com/stretchr/testify/require"
)

type operation struct {
	run     func(context.Context) (string, error)
	options []hive.ScheduleOption
}

func value(s string, opts ...hive.ScheduleOption) operation {
	return operation{func(context.Context) (string, error) { return s, nil }, opts}
}

type scheduledActor struct {
	generation int
}

type generation struct{}
type shutdown struct{}
type crash struct{}

func (a *scheduledActor) HandleMessage(ctx *hive.Context, msg hive.Message) error {
	switch req := msg.(type) {
	case *hive.Request[operation, string]:
		req.Schedule(ctx, req.Payload.run, req.Payload.options...)
	case *hive.Request[generation, int]:
		req.Response() <- hive.DataResponse[int]{Data: a.generation}
	case *hive.Request[crash, string]:
		req.Schedule(ctx, func(context.Context) (string, error) { return "unexpected", nil }, hive.After(time.Hour))
		panic("handler failed")
	case *hive.Request[shutdown, string]:
		ctx.Shutdown()
		req.Response() <- hive.DataResponse[string]{}
	}
	return nil
}

type scheduleFixture struct {
	reg     *hive.Registry
	id      hive.ID
	created int
}

func newScheduleFixture(t *testing.T) *scheduleFixture {
	t.Helper()
	f := &scheduleFixture{reg: hive.NewRegistry(t.Context())}
	id, err := f.reg.MustRegisterActorAndRun("worker", func() *scheduledActor {
		f.created++
		return &scheduledActor{generation: f.created}
	})
	require.NoError(t, err)
	f.id = id
	return f
}

func (f *scheduleFixture) send(t *testing.T, ctx context.Context, op operation) <-chan hive.DataResponse[string] {
	t.Helper()
	responses := make(chan hive.DataResponse[string], 2)
	req := &hive.Request[operation, string]{ActorDataRequest: hive.NewDataRequest(ctx, responses), Payload: op}
	require.NoError(t, f.reg.DispatchMessage(f.id, req))
	synctest.Wait()
	return responses
}

func (f *scheduleFixture) ask(ctx context.Context, op operation) <-chan hive.DataResponse[string] {
	response := make(chan hive.DataResponse[string], 1)
	go func() {
		v, err := f.reg.Ask[string](ctx, f.id, op)
		response <- hive.DataResponse[string]{Data: v, Error: err}
	}()
	synctest.Wait()
	return response
}

func TestScheduleAfter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newScheduleFixture(t)
		defer f.reg.GracefulStop()
		start := time.Now()
		first := f.ask(t.Context(), value("first", hive.After(2*time.Second)))
		second := f.ask(t.Context(), value("second", hive.After(3*time.Second)))
		time.Sleep(time.Second)
		n, err := f.reg.Ask[int](t.Context(), f.id, generation{})
		require.NoError(t, err)
		require.Equal(t, 1, n)
		require.Equal(t, time.Second, time.Since(start))
		require.Equal(t, "first", (<-first).Data)
		require.Equal(t, 2*time.Second, time.Since(start))
		require.Equal(t, "second", (<-second).Data)
		require.Equal(t, 3*time.Second, time.Since(start))
	})
}

func TestScheduleReplacePending(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newScheduleFixture(t)
		var slot hive.Slot
		var calls []string
		release := make(chan struct{})
		read := func(name string, delay time.Duration) operation {
			return operation{func(context.Context) (string, error) {
				calls = append(calls, name)
				<-release
				return name, nil
			}, []hive.ScheduleOption{hive.After(delay), hive.ReplacePending(&slot)}}
		}

		old := f.send(t, t.Context(), read("old", time.Second))
		current := f.send(t, t.Context(), read("current", 0))
		require.ErrorIs(t, (<-old).Error, context.Canceled)
		next := f.ask(t.Context(), read("next", 0))
		require.Equal(t, []string{"current"}, calls)
		require.Empty(t, current)
		close(release)
		require.Equal(t, "current", (<-current).Data)
		require.Equal(t, "next", (<-next).Data)
		time.Sleep(time.Second)
		f.reg.GracefulStop()
		require.Equal(t, []string{"current", "next"}, calls)
		require.Empty(t, old)
		require.Empty(t, current)
	})
}

func TestScheduleCancelBeforeStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newScheduleFixture(t)
		var slot hive.Slot
		ctx, cancel := context.WithCancel(t.Context())
		called := false
		result := f.send(t, ctx, operation{func(context.Context) (string, error) {
			called = true
			return "", nil
		}, []hive.ScheduleOption{hive.Latest(&slot), hive.After(time.Hour)}})
		start := time.Now()
		cancel()
		require.ErrorIs(t, (<-result).Error, context.Canceled)
		require.Equal(t, time.Duration(0), time.Since(start))
		time.Sleep(time.Hour)
		f.reg.GracefulStop()
		require.False(t, called)
		require.Empty(t, result)
	})
}

func TestScheduleCanceledArrivalCannotSupersede(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newScheduleFixture(t)
		defer f.reg.GracefulStop()
		var active, pending hive.Slot
		release := make(chan struct{})
		running := f.ask(t.Context(), operation{func(ctx context.Context) (string, error) {
			<-release
			return "running", ctx.Err()
		}, []hive.ScheduleOption{hive.Latest(&active)}})
		waiting := f.ask(t.Context(), value("waiting", hive.After(time.Second), hive.ReplacePending(&pending)))
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		for _, opt := range []hive.ScheduleOption{hive.Latest(&active), hive.ReplacePending(&pending)} {
			late := f.send(t, ctx, value("late", opt))
			require.ErrorIs(t, (<-late).Error, context.Canceled)
		}
		close(release)
		require.Equal(t, hive.DataResponse[string]{Data: "running"}, <-running)
		require.Equal(t, hive.DataResponse[string]{Data: "waiting"}, <-waiting)
	})
}

func TestScheduleLatestWaitsForReturn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newScheduleFixture(t)
		var slot hive.Slot
		canceled, release := make(chan struct{}), make(chan struct{})
		var started []string
		read := func(name string, delay time.Duration) operation {
			return operation{func(ctx context.Context) (string, error) {
				started = append(started, name)
				if name == "A" {
					<-ctx.Done()
					close(canceled)
					<-release
				}
				return name, nil
			}, []hive.ScheduleOption{hive.Latest(&slot), hive.After(delay)}}
		}
		a := f.send(t, t.Context(), read("A", 0))
		b := f.send(t, t.Context(), read("B", 0))
		<-canceled
		require.ErrorIs(t, (<-a).Error, context.Canceled)
		time.Sleep(20 * time.Millisecond)
		start := time.Now()
		c := f.send(t, t.Context(), read("C", 120*time.Millisecond))
		require.ErrorIs(t, (<-b).Error, context.Canceled)
		time.Sleep(160 * time.Millisecond)
		require.Equal(t, []string{"A"}, started)
		close(release)
		require.Equal(t, hive.DataResponse[string]{Data: "C"}, <-c)
		require.Equal(t, 160*time.Millisecond, time.Since(start))
		f.reg.GracefulStop()
		require.Equal(t, []string{"A", "C"}, started)
		require.Empty(t, a)
		require.Empty(t, b)
		require.Empty(t, c)
	})
}

func TestScheduleCancelActiveWithoutReplacement(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newScheduleFixture(t)
		defer f.reg.GracefulStop()
		var slot hive.Slot
		ctx, cancel := context.WithCancel(t.Context())
		canceled, release := make(chan struct{}), make(chan struct{})
		result := f.ask(ctx, operation{func(ctx context.Context) (string, error) {
			<-ctx.Done()
			close(canceled)
			<-release
			return "late", nil
		}, []hive.ScheduleOption{hive.Latest(&slot)}})
		cancel()
		<-canceled
		require.ErrorIs(t, (<-result).Error, context.Canceled)
		start := time.Now()
		next := f.ask(t.Context(), value("next", hive.Latest(&slot)))
		require.Empty(t, next)
		close(release)
		require.Equal(t, "next", (<-next).Data)
		require.Equal(t, time.Duration(0), time.Since(start))
	})
}

func TestScheduleLatestWaitsForRemainingDelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newScheduleFixture(t)
		defer f.reg.GracefulStop()
		var slot hive.Slot
		old := f.ask(t.Context(), operation{func(ctx context.Context) (string, error) {
			<-ctx.Done()
			time.Sleep(100 * time.Millisecond)
			return "", ctx.Err()
		}, []hive.ScheduleOption{hive.Latest(&slot)}})
		start := time.Now()
		next := f.ask(t.Context(), value("next", hive.After(time.Second), hive.Latest(&slot)))
		require.ErrorIs(t, (<-old).Error, context.Canceled)
		require.Equal(t, "next", (<-next).Data)
		require.Equal(t, time.Second, time.Since(start))
	})
}

func TestScheduleInvalidOptionsLeaveSlotIntact(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newScheduleFixture(t)
		defer f.reg.GracefulStop()
		var slot hive.Slot
		pending := f.ask(t.Context(), value("valid", hive.After(time.Second), hive.Latest(&slot)))
		for _, opt := range []hive.ScheduleOption{nil, hive.ReplacePending(nil), hive.Latest(&slot)} {
			_, err := f.reg.Ask[string](t.Context(), f.id, value("invalid", hive.ReplacePending(&slot), opt))
			require.Error(t, err)
		}
		require.Equal(t, "valid", (<-pending).Data)
	})
}

func TestScheduleCompletionRacesCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newScheduleFixture(t)
		var slot hive.Slot
		for range 50 {
			ctx, cancel := context.WithCancel(t.Context())
			release := make(chan struct{})
			response := f.send(t, ctx, operation{func(context.Context) (string, error) {
				<-release
				return "done", nil
			}, []hive.ScheduleOption{hive.Latest(&slot)}})
			go cancel()
			close(release)
			synctest.Wait()
			require.Len(t, response, 1)
			v := <-response
			if v.Error == nil {
				require.Equal(t, "done", v.Data)
			} else {
				require.ErrorIs(t, v.Error, context.Canceled)
				require.Empty(t, v.Data)
			}
		}
		f.reg.GracefulStop()
	})
}

func TestScheduleShutdown(t *testing.T) {
	for _, source := range []string{"actor", "registry"} {
		t.Run(source, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := newScheduleFixture(t)
				var slot hive.Slot
				release, canceled := make(chan struct{}), make(chan struct{})
				active := f.send(t, t.Context(), operation{func(ctx context.Context) (string, error) {
					<-ctx.Done()
					close(canceled)
					<-release
					return "late", nil
				}, []hive.ScheduleOption{hive.Latest(&slot)}})
				pending := f.send(t, t.Context(), value("pending", hive.After(time.Hour)))
				start := time.Now()
				if source == "actor" {
					_, err := f.reg.Ask[string](t.Context(), f.id, shutdown{})
					require.NoError(t, err)
					<-canceled
					_, err = f.reg.Ask[string](t.Context(), f.id, value("late"))
					require.ErrorContains(t, err, "shutting down")
				}
				stopped := make(chan struct{})
				go func() { f.reg.GracefulStop(); close(stopped) }()
				<-canceled
				require.ErrorIs(t, (<-pending).Error, context.Canceled)
				require.ErrorIs(t, (<-active).Error, context.Canceled)
				synctest.Wait()
				select {
				case <-stopped:
					t.Fatal("shutdown returned before running work")
				default:
				}
				close(release)
				<-stopped
				require.Empty(t, active)
				require.Empty(t, pending)
				require.Equal(t, time.Duration(0), time.Since(start))
			})
		})
	}
}

func TestScheduleActorShutdownWithQueuedAsk(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newScheduleFixture(t)
		defer f.reg.GracefulStop()
		release := make(chan struct{})
		blocked := f.ask(t.Context(), operation{func(context.Context) (string, error) {
			<-release
			return "done", nil
		}, nil})
		go func() { _, _ = f.reg.Ask[string](t.Context(), f.id, shutdown{}) }()
		synctest.Wait()
		ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
		defer cancel()
		queued := f.ask(ctx, value("queued", hive.After(time.Second)))
		close(release)
		require.Equal(t, "done", (<-blocked).Data)
		require.ErrorIs(t, (<-queued).Error, context.Canceled)
	})
}

func TestScheduleShutdownDuringInlineExecution(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newScheduleFixture(t)
		var slot hive.Slot
		result := f.send(t, t.Context(), operation{func(ctx context.Context) (string, error) {
			<-ctx.Done()
			return "", ctx.Err()
		}, []hive.ScheduleOption{hive.ReplacePending(&slot)}})
		f.reg.GracefulStop()
		require.ErrorIs(t, (<-result).Error, context.Canceled)
		require.Empty(t, result)
	})
}

func TestScheduleRestartJoinsOldInstance(t *testing.T) {
	for _, source := range []string{"handler", "inline"} {
		t.Run(source, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := newScheduleFixture(t)
				defer f.reg.GracefulStop()
				var slot hive.Slot
				release, canceled := make(chan struct{}), make(chan struct{})
				active := f.send(t, t.Context(), operation{func(ctx context.Context) (string, error) {
					<-ctx.Done()
					close(canceled)
					<-release
					return "late", nil
				}, []hive.ScheduleOption{hive.Latest(&slot)}})
				pending := f.send(t, t.Context(), value("pending", hive.After(time.Hour)))
				if source == "handler" {
					_, err := f.reg.Ask[string](t.Context(), f.id, crash{})
					require.ErrorIs(t, err, context.Canceled)
				} else {
					_, err := f.reg.Ask[string](t.Context(), f.id, operation{
						func(context.Context) (string, error) { panic("inline failed") },
						[]hive.ScheduleOption{hive.After(time.Second)},
					})
					require.ErrorContains(t, err, "inline failed")
				}
				<-canceled
				require.ErrorIs(t, (<-active).Error, context.Canceled)
				require.ErrorIs(t, (<-pending).Error, context.Canceled)
				synctest.Wait()
				require.Equal(t, 1, f.created)
				close(release)
				n, err := f.reg.Ask[int](t.Context(), f.id, generation{})
				require.NoError(t, err)
				require.Equal(t, 2, n)
				require.Empty(t, active)
				require.Empty(t, pending)
				v, err := f.reg.Ask[string](t.Context(), f.id, value("new", hive.Latest(&slot)))
				require.NoError(t, err)
				require.Equal(t, "new", v)
			})
		})
	}
}

func TestScheduleLatestRecoversWithoutRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newScheduleFixture(t)
		defer f.reg.GracefulStop()
		var slot hive.Slot
		_, err := f.reg.Ask[string](t.Context(), f.id, operation{
			func(context.Context) (string, error) { panic("read failed") },
			[]hive.ScheduleOption{hive.Latest(&slot)},
		})
		require.ErrorContains(t, err, "read failed")
		failure := errors.New("unavailable")
		v, err := f.reg.Ask[string](t.Context(), f.id, operation{
			func(context.Context) (string, error) { return "partial", failure },
			[]hive.ScheduleOption{hive.Latest(&slot)},
		})
		require.ErrorIs(t, err, failure)
		require.Equal(t, "partial", v)
		require.Equal(t, 1, f.created)
	})
}
