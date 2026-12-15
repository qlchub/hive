package mailbox_test

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/qlchub/hive/v2/internal/adapters/mailbox"
	"github.com/stretchr/testify/require"
)

type message int

func (message) Context() context.Context { return context.Background() }

func TestMemoryBackpressureAndDrain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inbox := mailbox.NewMemory[message](2)
		require.True(t, inbox.TrySend(1))
		require.True(t, inbox.TrySend(2))
		require.False(t, inbox.TrySend(3))
		require.Equal(t, message(1), <-inbox.Messages())
		require.True(t, inbox.TrySend(4))
		inbox.Close()
		var pending []message
		for msg := range inbox.Messages() {
			pending = append(pending, msg)
		}
		require.Equal(t, []message{2, 4}, pending)
	})
}
