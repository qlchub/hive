package hive

import (
	"context"
	"log/slog"

	"github.com/qlchub/hive/v2/internal/domain"
	"github.com/qlchub/hive/v2/internal/features/execution"
)

// CreateMessageHandlerWithFilter wraps an actual message handler function with logging,
// timing, and an optional message filter.
//
// Parameters:
//   - actualHandler: The core function that processes the message. It receives the message
//     and returns an error if processing fails.
//   - logger: A slog.Logger instance for logging. If nil, slog.Default() is used.
//   - filter: An optional function that can inspect a message and decide if it should be
//     processed by actualHandler. If filter returns false, the message is skipped.
//     If filter is nil, all messages are passed to actualHandler.
//
// Returns a new function that, when called with a message:
//  1. Logs the start of message handling.
//  2. Applies the filter (if provided). If filtered out, logs and returns nil.
//  3. Calls actualHandler, timing its execution.
//  4. Logs the completion (or failure) of handling, including duration and any error.
//  5. Returns the error from actualHandler.
func CreateMessageHandlerWithFilter(
	actualHandler func(msg Message) error,
	logger *slog.Logger,
	filter func(msg Message) bool,
) func(msg Message) error {
	return execution.WithFilter(actualHandler, logger, filter)
}

// ExtractContext safely extracts the context.Context from a Message.
// If the message is nil or its Context() method returns nil,
// context.Background() is returned as a fallback.
func ExtractContext(msg Message) context.Context {
	return domain.ExtractContext(msg)
}
