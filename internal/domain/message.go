package domain

import "context"

type Message interface {
	Context() context.Context
}

// ExtractContext safely extracts the context.Context from a Message.
// If the message is nil or its Context() method returns nil,
// context.Background() is returned as a fallback.
func ExtractContext(msg Message) context.Context {
	if msg == nil {
		return context.Background()
	}
	ctx := msg.Context()
	if ctx == nil {
		return context.Background()
	}
	return ctx
}
