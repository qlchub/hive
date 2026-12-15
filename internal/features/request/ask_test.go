package request

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAskDeadlineLeavesRoomForOneLateReply(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		var replies chan<- int
		_, err := Ask(ctx, t.Context(), func(out chan<- int) error {
			replies = out
			return nil
		})
		require.ErrorIs(t, err, context.DeadlineExceeded)
		replies <- 1
		require.False(t, RejectQueued(replies, 2))
	})
}
