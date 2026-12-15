package messaging

import (
	"context"
	"testing"

	"github.com/qlchub/hive/v2/internal/domain"
	"github.com/stretchr/testify/require"
)

type fullMailbox struct {
	sends int
}

func (m *fullMailbox) TrySend(domain.Message) bool   { m.sends++; return false }
func (*fullMailbox) Messages() <-chan domain.Message { return nil }
func (*fullMailbox) Close()                          {}

func TestDeliveryRespectsBackpressureAndShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	id := domain.Address{Type: "reader", Entity: "one"}
	m := &fullMailbox{}
	require.EqualError(t, Send(ctx, id, m, nil), "hive.process.sendMessage: actor mailbox is full [actor_id=reader:one]")
	cancel()
	require.ErrorContains(t, Send(ctx, id, m, nil), "process shutting down")
	require.Equal(t, 1, m.sends)
}
