package hive_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/qlchub/hive/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegistry_Ask(t *testing.T) {
	type getUser struct{ ID int }
	type user struct{ Name string }

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	reg := hive.NewRegistry(t.Context())
	defer reg.GracefulStop()
	notFound := errors.New("user not found")
	reg.MustRegisterActor("users", func() *testSimpleActor {
		return &testSimpleActor{handleMessageFunc: func(_ *hive.Context, msg hive.Message) error {
			req := msg.(*hive.Request[getUser, user])
			assert.Same(t, ctx, req.Context())
			switch req.Payload.ID {
			case 123:
				req.Response() <- hive.DataResponse[user]{Data: user{Name: "Ada"}}
			case 0:
				close(req.Response())
			default:
				req.Response() <- hive.DataResponse[user]{Error: notFound}
			}
			return nil
		}}
	})

	id := hive.NewID("users", "directory")
	got, err := reg.Ask[user](ctx, id, getUser{ID: 123})
	require.NoError(t, err)
	assert.Equal(t, user{Name: "Ada"}, got)

	_, err = reg.Ask[user](ctx, id, getUser{ID: 456})
	require.ErrorIs(t, err, notFound)

	_, err = reg.Ask[user](ctx, id, getUser{})
	require.ErrorContains(t, err, "closed without a response")
}

func TestRegistry_AskDispatchFailure(t *testing.T) {
	reg := hive.NewRegistry(t.Context())
	defer reg.GracefulStop()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	id := hive.NewID("unknown", "1")
	_, err := reg.Ask[int](ctx, id, "query")
	require.ErrorContains(t, err, "actor type not registered")

	cancel()
	_, err = reg.Ask[int](ctx, id, "query")
	require.ErrorIs(t, err, context.Canceled)
}

func TestRegistry_AskCancellation(t *testing.T) {
	for _, source := range []string{"caller", "registry"} {
		t.Run(source, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			parent, stop := context.WithCancel(t.Context())
			defer stop()
			reg := hive.NewRegistry(parent)
			defer reg.GracefulStop()

			pending := make(chan *hive.Request[string, int], 1)
			reg.MustRegisterActor("worker", func() *testSimpleActor {
				return &testSimpleActor{handleMessageFunc: func(_ *hive.Context, msg hive.Message) error {
					pending <- msg.(*hive.Request[string, int])
					if source == "caller" {
						cancel()
					} else {
						stop()
					}
					return nil
				}}
			})

			_, err := reg.Ask[int](ctx, hive.NewID("worker", "1"), "query")
			require.ErrorIs(t, err, context.Canceled)
			req := <-pending
			select {
			case req.Response() <- hive.DataResponse[int]{Data: 42}:
			default:
				t.Fatal("late response would block")
			}
		})
	}
}

func TestNewErrorRequest(t *testing.T) {
	//lint:ignore SA1029 allowed in test
	expectedCtx := context.WithValue(context.Background(), "key", "error_req_value")
	errChan := make(chan error)

	req := hive.NewErrorRequest(expectedCtx, errChan)

	assert.Equal(t, expectedCtx, req.Context(), "Context should be set in BaseMessage")
	assert.Equal(t, (chan<- error)(errChan), req.Response(), "Response channel should be set")
}

func TestActorErrorRequest_Response(t *testing.T) {
	errChan := make(chan error, 1)
	req := hive.NewErrorRequest(context.Background(), errChan)

	assert.Equal(t, (chan<- error)(errChan), req.Response(), "Response() should return the initially provided channel")

	testErr := errors.New("test error")
	go func() {
		req.Response() <- testErr
	}()

	receivedErr := <-errChan
	assert.Equal(t, testErr, receivedErr)
}

func TestNewDataRequest(t *testing.T) {
	type testDataType struct {
		Value string
	}
	//lint:ignore SA1029 allowed in test
	expectedCtx := context.WithValue(context.Background(), "key", "data_req_value")
	dataChan := make(chan hive.DataResponse[testDataType])

	req := hive.NewDataRequest[testDataType](expectedCtx, dataChan)

	assert.Equal(t, expectedCtx, req.Context(), "Context should be set in BaseMessage")
	assert.Equal(t, (chan<- hive.DataResponse[testDataType])(dataChan), req.Response(), "Response channel should be set")
}

func TestActorDataRequest_Response(t *testing.T) {
	type testDataType struct {
		ID   int
		Name string
	}
	dataChan := make(chan hive.DataResponse[testDataType], 1)
	req := hive.NewDataRequest[testDataType](context.Background(), dataChan)

	assert.Equal(t, (chan<- hive.DataResponse[testDataType])(dataChan), req.Response(), "Response() should return the initially provided channel")

	expectedData := testDataType{ID: 1, Name: "Test Data"}
	expectedErr := errors.New("data error")

	tests := []struct {
		name           string
		responseToSend hive.DataResponse[testDataType]
	}{
		{
			name:           "Successful data response",
			responseToSend: hive.DataResponse[testDataType]{Data: expectedData, Error: nil},
		},
		{
			name:           "Error data response",
			responseToSend: hive.DataResponse[testDataType]{Data: testDataType{}, Error: expectedErr},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			go func() {
				req.Response() <- tc.responseToSend
			}()

			receivedResponse := <-dataChan
			assert.Equal(t, tc.responseToSend, receivedResponse)
		})
	}
}
