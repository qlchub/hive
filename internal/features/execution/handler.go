package execution

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/qlchub/hive/v2/internal/domain"
)

func WithFilter[M domain.Message](actualHandler func(M) error, logger *slog.Logger, filter func(M) bool) func(M) error {
	return func(msg M) error {
		if logger == nil {
			logger = slog.Default()
		}

		var msgStr string
		if s, ok := any(msg).(interface{ String() string }); ok {
			msgStr = s.String()
		} else {
			msgStr = fmt.Sprintf("%T", msg)
		}

		logger.Debug("hive.CreateMessageHandlerWithFilter: message handling started", slog.String("message_type", msgStr))

		if filter != nil {
			if !filter(msg) {
				logger.Debug("hive.CreateMessageHandlerWithFilter: message filtered out", slog.String("message_type", msgStr))
				return nil
			}
		}

		startTime := time.Now()
		err := actualHandler(msg)
		duration := time.Since(startTime)

		logArgs := []any{
			slog.Duration("duration", duration),
			slog.String("message_type", msgStr),
		}

		if err != nil {
			logArgs = append(logArgs, slog.String("error", err.Error()))
			logger.Error("hive.CreateMessageHandlerWithFilter: message handling failed", logArgs...)
		} else {
			logger.Debug("hive.CreateMessageHandlerWithFilter: message handling completed", logArgs...)
		}

		return err
	}
}
