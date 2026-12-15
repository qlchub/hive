package execution

import (
	"context"
	"log/slog"

	"github.com/qlchub/hive/v2/internal/domain"
	"github.com/qlchub/hive/v2/internal/features/scheduling"
)

func Run[M domain.Message](ctx context.Context, logger *slog.Logger, inbox <-chan M, s *scheduling.Scheduler, handle func(M) error) (failure any) {
	defer func() { failure = recover() }()

	for ctx.Err() == nil {
		select {
		case msg, open := <-inbox:
			if !open {
				return nil
			}
			if err := handle(msg); err != nil {
				logger.Error("hive.process.run: actor message handler error", slog.Any("error", err))
			}
			if !s.Changed() {
				continue
			}
		case <-s.Wake():
		case <-s.Due():
		case result := <-s.Done():
			s.Finish(result)
		case <-ctx.Done():
			return nil
		}
		s.Dispatch()
	}
	return nil
}

func RunLoop[M domain.Message](logger *slog.Logger, inbox <-chan M, loop func(<-chan M) error) {
	if err := loop(inbox); err != nil {
		logger.Error("hive.process.run: actor loop exited with error", slog.Any("error", err))
	}
}
