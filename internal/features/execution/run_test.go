package execution

import (
	"errors"
	"log/slog"
	"testing"

	"github.com/qlchub/hive/v2/internal/domain"
	"github.com/qlchub/hive/v2/internal/features/scheduling"
	"github.com/stretchr/testify/require"
)

func TestRunContinuesAfterErrorAndReturnsPanic(t *testing.T) {
	inbox := make(chan domain.Message, 3)
	for range cap(inbox) {
		inbox <- nil
	}
	close(inbox)
	s := scheduling.New(t.Context(), slog.Default())
	defer s.Stop()
	calls := 0
	failure := Run(t.Context(), slog.Default(), inbox, s, func(domain.Message) error {
		calls++
		if calls == 1 {
			return errors.New("handler error")
		}
		panic("failed")
	})
	require.Equal(t, "failed", failure)
	require.Len(t, inbox, 1)
}
