package lifecycle

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/qlchub/hive/v2/internal/domain"
	"github.com/qlchub/hive/v2/internal/features/messaging"
	"github.com/qlchub/hive/v2/internal/features/scheduling"
	"github.com/stretchr/testify/require"
)

type message int

func (message) Context() context.Context { return context.Background() }

type inbox chan message

func (i inbox) Messages() <-chan message { return i }
func (i inbox) Close()                   { close(i) }
func (i inbox) TrySend(msg message) bool {
	select {
	case i <- msg:
		return true
	default:
		return false
	}
}

func TestRestartKeepsMailboxAndReplacesScheduler(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var mailboxes int
		var rejected []message
		m := New(ctx, cancel, func(size int) messaging.Mailbox[message] {
			mailboxes++
			return make(inbox, size)
		}, func(msg message) bool {
			rejected = append(rejected, msg)
			return true
		})
		defer m.Stop()
		id := domain.Address{Type: "reader", Entity: "one"}
		release := make(chan struct{})
		var schedulers []*scheduling.Scheduler
		var handled []message
		m.Register(id.Type, domain.Simple, func(env Environment) Instance[message] {
			schedulers = append(schedulers, env.Scheduler)
			return Instance[message]{
				Handle: func(msg message) error {
					handled = append(handled, msg)
					if msg == 1 {
						<-release
						panic("restart")
					}
					env.Cancel()
					return nil
				},
				Restart: func(s *scheduling.Scheduler) { schedulers = append(schedulers, s) },
			}
		}, func() int { return 2 })

		require.NoError(t, m.Dispatch(id, 1))
		synctest.Wait()
		require.NoError(t, m.Dispatch(id, 2))
		require.NoError(t, m.Dispatch(id, 3))
		require.ErrorContains(t, m.Dispatch(id, 4), "mailbox is full")
		close(release)
		synctest.Wait()

		require.Equal(t, 1, mailboxes)
		require.Len(t, schedulers, 2)
		require.NotSame(t, schedulers[0], schedulers[1])
		require.Equal(t, []message{1, 2}, handled)
		require.Equal(t, []message{3}, rejected)
	})
}
