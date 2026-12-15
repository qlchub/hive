package request

import (
	"context"
	"errors"
)

func Ask[R any](ctx, registryCtx context.Context, dispatch func(chan<- R) error) (R, error) {
	var zero R
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if err := registryCtx.Err(); err != nil {
		return zero, err
	}

	responses := make(chan R, 1)
	if err := dispatch(responses); err != nil {
		return zero, err
	}

	select {
	case response, ok := <-responses:
		if !ok {
			return zero, errors.New("hive.Registry.Ask: response channel closed without a response")
		}
		return response, nil
	case <-ctx.Done():
		return zero, ctx.Err()
	case <-registryCtx.Done():
		return zero, registryCtx.Err()
	}
}

func RejectQueued[R any](out chan<- R, cancellation R) bool {
	select {
	case out <- cancellation:
		return true
	default:
		return false
	}
}
