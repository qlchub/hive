package messaging

import (
	"context"
	"fmt"

	"github.com/qlchub/hive/v2/internal/domain"
)

type Mailbox[M domain.Message] interface {
	TrySend(M) bool
	Messages() <-chan M
	Close()
}

func Validate(id domain.Address) error {
	if !id.Valid() {
		return fmt.Errorf("hive.Registry.DispatchMessage: actor id is invalid [actor_id=%s;actor_type=%s]", id.Entity, id.Type)
	}
	return nil
}

// Send attempts to send a message to the actor's mailbox.
// This is a non-blocking send. If the mailbox is full, it returns an error immediately.
//
// Returns:
//   - nil: If the message was successfully sent to the actor's mailbox.
//   - error: If the actor's process is shutting down or if the mailbox is full,
//     in which case the message is not delivered.
func Send[M domain.Message](ctx context.Context, id domain.Address, mailbox Mailbox[M], msg M) error {
	if ctx.Err() != nil {
		return fmt.Errorf("hive.process.sendMessage: actor failed to send message: process shutting down [actor_id=%s]", id)
	}
	if !mailbox.TrySend(msg) {
		return fmt.Errorf("hive.process.sendMessage: actor mailbox is full [actor_id=%s]", id)
	}
	return nil
}
