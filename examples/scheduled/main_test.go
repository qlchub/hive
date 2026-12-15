package main

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/qlchub/hive/v2"
	"github.com/stretchr/testify/require"
)

func TestWatchSwitchAndPathCompletion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		reg := hive.NewRegistry(ctx)
		defer reg.GracefulStop()
		var reads, lookups []string
		id, err := reg.MustRegisterActorAndRun("reader", func() *reader {
			return &reader{
				changes: func(_ context.Context, root string) (string, error) {
					reads = append(reads, root)
					return root, nil
				},
				lookup: func(_ context.Context, prefix string) ([]string, error) {
					lookups = append(lookups, prefix)
					return []string{prefix}, nil
				},
			}
		})
		require.NoError(t, err)
		start := time.Now()
		first, second := &watch{"first"}, &watch{"second"}
		_, err = reg.Ask[string](ctx, id, first)
		require.NoError(t, err)
		refresh := make(chan error, 1)
		go func() {
			_, err := reg.Ask[string](ctx, id, first)
			refresh <- err
		}()
		synctest.Wait()
		names, err := reg.Ask[[]string](ctx, id, branches{})
		require.NoError(t, err)
		require.Equal(t, []string{"main"}, names)
		v, err := reg.Ask[string](ctx, id, second)
		require.NoError(t, err)
		require.Equal(t, "second", v)
		require.ErrorIs(t, <-refresh, context.Canceled)
		require.Equal(t, time.Duration(0), time.Since(start))

		completion := make(chan error, 1)
		go func() {
			_, err := reg.Ask[[]string](ctx, id, complete{"s"})
			completion <- err
		}()
		synctest.Wait()
		time.Sleep(50 * time.Millisecond)
		paths, err := reg.Ask[[]string](ctx, id, complete{"src"})
		require.NoError(t, err)
		require.ErrorIs(t, <-completion, context.Canceled)
		require.Equal(t, []string{"src"}, paths)
		require.Equal(t, paths, lookups)
		require.Equal(t, 170*time.Millisecond, time.Since(start))

		start = time.Now()
		_, err = reg.Ask[string](ctx, id, second)
		require.NoError(t, err)
		require.Equal(t, 2*time.Second, time.Since(start))
		require.Equal(t, []string{"first", "second", "second"}, reads)
	})
}
