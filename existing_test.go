package hive_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/qlchub/hive/v2"
	"github.com/stretchr/testify/require"
)

type testLoopingActor func(*hive.Context, <-chan hive.Message) error

func (a testLoopingActor) NewActorLoop(ctx *hive.Context) hive.ActorLooper {
	return loopFunc(func(inbox <-chan hive.Message) error { return a(ctx, inbox) })
}

type loopFunc func(<-chan hive.Message) error

func (f loopFunc) ActorLoop(inbox <-chan hive.Message) error {
	return f(inbox)
}

func TestRegistryExisting(t *testing.T) {
	for _, kind := range []hive.Type{"simple", "looping"} {
		t.Run(string(kind), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				reg := hive.NewRegistry(t.Context())
				defer reg.GracefulStop()
				id := hive.NewID(kind, "one")
				msg := hive.NewBaseMessage()
				var produced int
				var received hive.Message
				resume := make(chan struct{})
				finish := make(chan struct{})
				handle := func(ctx *hive.Context, m hive.Message) error {
					if req, ok := m.(*hive.Request[int, int]); ok {
						req.Response() <- hive.DataResponse[int]{Data: req.Payload * 2}
						ctx.Shutdown()
						<-finish
						return nil
					}
					received = m
					<-resume
					return nil
				}
				if kind == "simple" {
					reg.MustRegisterActor(kind, func() *testSimpleActor {
						produced++
						return &testSimpleActor{handleMessageFunc: handle}
					}, hive.WithMailboxSize(1))
				} else {
					reg.MustRegisterLoopingActor(kind, func() testLoopingActor {
						produced++
						return func(ctx *hive.Context, inbox <-chan hive.Message) error {
							for ctx.ProcessCtx().Err() == nil {
								select {
								case m := <-inbox:
									if err := handle(ctx, m); err != nil {
										return err
									}
								case <-ctx.ProcessCtx().Done():
									return nil
								}
							}
							return nil
						}
					}, hive.WithMailboxSize(1))
				}

				require.ErrorIs(t, reg.DispatchExisting(id, msg), hive.ErrActorNotFound)
				_, err := reg.AskExisting[int](t.Context(), id, 21)
				require.ErrorIs(t, err, hive.ErrActorNotFound)
				require.Zero(t, produced)

				id, err = reg.RunActor(kind)
				require.NoError(t, err)
				require.NoError(t, reg.DispatchExisting(id, msg))
				synctest.Wait()
				require.Same(t, msg, received)

				ctx, cancel := context.WithCancel(t.Context())
				cancel()
				_, err = reg.AskExisting[int](ctx, id, 1)
				require.ErrorIs(t, err, context.Canceled)

				reply := make(chan hive.DataResponse[int], 1)
				go func() {
					value, err := reg.AskExisting[int](t.Context(), id, 21)
					reply <- hive.DataResponse[int]{Data: value, Error: err}
				}()
				synctest.Wait()
				require.ErrorContains(t, reg.DispatchExisting(id, msg), "mailbox is full")
				_, err = reg.AskExisting[int](t.Context(), id, 1)
				require.ErrorContains(t, err, "mailbox is full")

				close(resume)
				synctest.Wait()
				require.Equal(t, hive.DataResponse[int]{Data: 42}, <-reply)
				require.ErrorContains(t, reg.DispatchExisting(id, msg), "process shutting down")
				_, err = reg.AskExisting[int](t.Context(), id, 1)
				require.ErrorContains(t, err, "process shutting down")

				close(finish)
				synctest.Wait()
				require.ErrorIs(t, reg.DispatchExisting(id, msg), hive.ErrActorNotFound)
				_, err = reg.AskExisting[int](t.Context(), id, 1)
				require.ErrorIs(t, err, hive.ErrActorNotFound)
				require.Equal(t, 1, produced)
			})
		})
	}
}

func TestDispatchExistingDuringShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reg := hive.NewRegistry(t.Context())
		defer reg.GracefulStop()
		start := make(chan struct{})
		id, err := reg.MustRegisterLoopingActorAndRun("worker", func() testLoopingActor {
			return func(ctx *hive.Context, _ <-chan hive.Message) error {
				<-start
				ctx.Shutdown()
				return nil
			}
		})
		require.NoError(t, err)

		const senders = 32
		results := make(chan error, senders)
		for i := range senders {
			go func() {
				<-start
				_, err := reg.AskExisting[int](t.Context(), id, i)
				results <- err
			}()
		}
		synctest.Wait()
		close(start)
		synctest.Wait()
		require.Len(t, results, senders)
		for range senders {
			err := <-results
			if !errors.Is(err, context.Canceled) && !errors.Is(err, hive.ErrActorNotFound) {
				require.ErrorContains(t, err, "process shutting down")
			}
		}
	})
}

func TestLoopingActorRejectsQueuedRequests(t *testing.T) {
	for _, exit := range []string{"shutdown", "error", "return"} {
		t.Run(exit, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				reg := hive.NewRegistry(t.Context())
				defer reg.GracefulStop()
				release := make(chan struct{})
				var received *hive.Request[string, int]
				id, err := reg.MustRegisterLoopingActorAndRun("worker", func() testLoopingActor {
					return func(ctx *hive.Context, inbox <-chan hive.Message) error {
						received = (<-inbox).(*hive.Request[string, int])
						<-release
						switch exit {
						case "shutdown":
							ctx.Shutdown()
						case "error":
							return errors.New("loop failed")
						}
						return nil
					}
				})
				require.NoError(t, err)

				ctx := t.Context()
				reply := make(chan hive.DataResponse[int], 1)
				go func() {
					value, err := reg.AskExisting[int](ctx, id, "received")
					reply <- hive.DataResponse[int]{Data: value, Error: err}
				}()
				synctest.Wait()
				require.NotNil(t, received)

				abandoned := &hive.Request[string, int]{
					ActorDataRequest: hive.NewDataRequest(ctx, make(chan hive.DataResponse[int])),
				}
				require.NoError(t, reg.DispatchExisting(id, abandoned))
				queued := make(chan error, 2)
				go func() {
					_, err := reg.Ask[int](ctx, id, "queued")
					queued <- err
				}()
				go func() {
					_, err := reg.AskExisting[int](ctx, id, "also queued")
					queued <- err
				}()
				synctest.Wait()
				require.Empty(t, queued)

				close(release)
				synctest.Wait()
				require.Len(t, queued, 2)
				require.ErrorIs(t, <-queued, context.Canceled)
				require.ErrorIs(t, <-queued, context.Canceled)
				require.NoError(t, ctx.Err())
				require.Empty(t, reply)
				received.Response() <- hive.DataResponse[int]{Data: 42}
				require.Equal(t, hive.DataResponse[int]{Data: 42}, <-reply)
			})
		})
	}
}
