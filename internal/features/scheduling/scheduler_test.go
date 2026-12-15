package scheduling

import (
	"context"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

func TestIndependentSlotsAndDeadlines(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(t.Context(), slog.Default())
		defer s.Stop()
		var first, second Slot
		var results []string
		submit := func(slot *Slot, name string, delay time.Duration) {
			s.Schedule(t.Context(), func(context.Context) (string, error) {
				return name, nil
			}, func(v string, err error) {
				if err != nil {
					results = append(results, name+": "+err.Error())
					return
				}
				results = append(results, v)
			}, After(delay), ReplacePending(slot))
			s.Dispatch()
		}
		start := time.Now()
		submit(&first, "old", time.Second)
		submit(&second, "independent", 2*time.Second)
		submit(&first, "new", 3*time.Second)
		<-s.Due()
		s.Dispatch()
		require.Equal(t, 2*time.Second, time.Since(start))
		require.Equal(t, []string{"old: context canceled", "independent"}, results)
		<-s.Due()
		s.Dispatch()
		require.Equal(t, 3*time.Second, time.Since(start))
		require.Equal(t, []string{"old: context canceled", "independent", "new"}, results)
	})
}
