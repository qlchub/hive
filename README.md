# Hive

[![Go Reference](https://pkg.go.dev/badge/github.com/qlchub/hive/v2.svg)](https://pkg.go.dev/github.com/qlchub/hive/v2)
[![CI/CD](https://github.com/qlchub/hive/actions/workflows/ci.yaml/badge.svg)](https://github.com/qlchub/hive/actions/workflows/ci.yaml)

Hive is a lightweight, production-ready actor model implementation for Go. It provides a robust framework for building concurrent, stateful, and resilient systems by encapsulating state and behavior within independent actors. The name "Hive" conveys the concept of a collection of busy, autonomous workers collaborating to achieve a common goal.

## Features

-   **Simple and Looping Actors**: Supports both simple request/response actors and long-running looping actors for complex workflows.
-   **Automatic Panic Recovery**: Simple actors are automatically restarted if they panic, ensuring system resilience.
-   **Backpressure Handling**: Non-blocking message dispatch prevents a slow actor from causing cascading failures. Callers are notified immediately if an actor's mailbox is full.
-   **Configurable Mailboxes**: Tune actor performance by specifying mailbox sizes on a per-type basis.
-   **Graceful Shutdown**: Coordinated shutdown of all actors via `context.Context`.
-   **Structured Logging**: Integrates with `log/slog` for structured, context-aware logging.
-   **Type-Safe Request/Response**: Generic helpers for building type-safe request/response patterns.

## Installation

```sh
go get github.com/qlchub/hive/v2
```

## Core Concepts

-   **Actor**: The fundamental unit of computation. An `Actor` has a `HandleMessage` method for processing incoming messages.
-   **LoopingActor**: A specialized actor that manages its own message-processing loop. Ideal for actors that need to manage timers, tickers, or interact with external I/O.
-   **Registry**: Manages the lifecycle of all actors. It's responsible for registering actor types, creating actor instances, and dispatching messages.
-   **ID**: A unique identifier for an actor instance, composed of a `Type` (e.g., "user") and an `EntityID` (e.g., "user-123").
-   **Message**: The unit of communication between actors. All messages must implement the `hive.Message` interface.

## Usage

### 1. Defining a Simple Actor

A simple `Actor` processes one message at a time. State is encapsulated within the actor's struct.

```go
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/qlchub/hive/v2"
)

// GreeterMessage is the message our actor will handle.
type GreeterMessage struct {
	*hive.BaseMessage
	Name string
}

// GreeterActor holds the state and logic.
type GreeterActor struct{}

// NewGreeterActor is the producer function.
func NewGreeterActor() *GreeterActor {
	return &GreeterActor{}
}

// HandleMessage processes the message.
func (a *GreeterActor) HandleMessage(ctx *hive.Context, msg hive.Message) error {
	greeterMsg, ok := msg.(*GreeterMessage)
	if !ok {
		return fmt.Errorf("unexpected message type: %T", msg)
	}
	ctx.Logger().Info(fmt.Sprintf("Hello, %s!", greeterMsg.Name))
	return nil
}

func main() {
	// 1. Create a registry.
	registry := hive.NewRegistry(context.Background())
	defer registry.GracefulStop()
	registry.SetLogger(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	// 2. Register the actor type with a producer function.
	const greeterActorType hive.Type = "greeter"
	registry.MustRegisterActor(greeterActorType, NewGreeterActor)

	// 3. Get an ID and dispatch a message.
	// The actor is created automatically on the first message.
	actorID := hive.NewID(greeterActorType, "my-greeter")
	msg := &GreeterMessage{BaseMessage: hive.NewBaseMessage(), Name: "Hive"}
	if err := registry.DispatchMessage(actorID, msg); err != nil {
		fmt.Printf("Failed to dispatch: %v\n", err)
	}

	time.Sleep(100 * time.Millisecond)
}
```

### 2. Defining a Looping Actor

A `LoopingActor` runs its own `for/select` loop, giving it full control over message processing, timers, and other events.

```go
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/qlchub/hive/v2"
)

// TickerActor is the factory for our looper.
type TickerActor struct{}

func NewTickerActor() *TickerActor { return &TickerActor{} }

// NewActorLoop creates the looper instance.
func (a *TickerActor) NewActorLoop(ctx *hive.Context) hive.ActorLooper {
	return &TickerActorLooper{
		ctx:    ctx,
		ticker: time.NewTicker(1 * time.Second),
	}
}

// TickerActorLooper contains the state and loop logic.
type TickerActorLooper struct {
	ctx    *hive.Context
	ticker *time.Ticker
}

// ActorLoop is the main execution loop.
func (l *TickerActorLooper) ActorLoop(msgCh <-chan hive.Message) error {
	defer l.ticker.Stop()
	l.ctx.Logger().Info("Ticker loop started")

	for {
		select {
		case msg, ok := <-msgCh:
			if !ok {
				return nil // Channel closed, shutdown.
			}
			l.ctx.Logger().Info("Received message", "type", fmt.Sprintf("%T", msg))
		case t := <-l.ticker.C:
			l.ctx.Logger().Info("Tick", "time", t)
		case <-l.ctx.ProcessCtx().Done():
			return nil // Shutdown signal.
		}
	}
}

func main() {
	registry := hive.NewRegistry(context.Background())
	defer registry.GracefulStop()
	registry.SetLogger(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	const tickerActorType hive.Type = "ticker"
	registry.MustRegisterLoopingActor(tickerActorType, NewTickerActor)

	// Start the actor without an initial message.
	actorID, err := registry.RunActor(tickerActorType)
	if err != nil {
		panic(err)
	}
	fmt.Printf("Started ticker actor: %s\n", actorID)

	time.Sleep(3 * time.Second)
}
```

### 3. Asking an Actor for a Typed Response

`Ask` takes the response type explicitly and infers the payload type. The payload does not need to implement `Message`.

```go
type GetUser struct{ ID int }
type User struct{ Name string }

func (a *UserActor) HandleMessage(ctx *hive.Context, msg hive.Message) error {
    switch req := msg.(type) {
    case *hive.Request[GetUser, User]:
        user, err := a.lookup(req.Context(), req.Payload.ID)
        req.Response() <- hive.DataResponse[User]{Data: user, Error: err}
    }
    return nil
}
```

```go
ctx, cancel := context.WithTimeout(ctx, time.Second)
defer cancel()
user, err := registry.Ask[User](ctx, actorID, GetUser{ID: 123})
```

Send exactly one response, including lookup errors. Returning an error from `HandleMessage` does not reply to the caller. Use a deadline: once the actor receives the request, `Ask` waits for a reply or cancellation of the caller's context or the registry. Cancellation does not retract a queued request. A single late reply will not block the actor.

#### Contacting an existing actor

`DispatchMessage` and `Ask` start a missing actor of a registered type. Use `DispatchExisting` and `AskExisting` when a message must not start or recreate an actor:

```go
if err := registry.DispatchExisting(actorID, msg); errors.Is(err, hive.ErrActorNotFound) {
    log.Printf("actor %s is no longer running", actorID)
} else if err != nil {
    log.Printf("dispatch failed: %v", err)
}

user, err := registry.AskExisting[User](ctx, actorID, GetUser{ID: 123})
```

Both methods check the ID and enqueue the message atomically with respect to removal from the registry. If no process exists for a valid ID, both return an error matching `hive.ErrActorNotFound` without calling the producer. A process that is shutting down rejects new messages. A full mailbox still returns an immediate error, and `AskExisting` follows the same context cancellation rules as `Ask`.

#### Requests during shutdown

When a simple actor stops or `ActorLoop` returns (normally or with an error), Hive replies with `context.Canceled` to every `Ask` or `AskExisting` still in the mailbox. Hive does not wait for callers to read those replies. Requests the actor has already received remain its responsibility.

`Context.Shutdown()` signals the process to stop. A looping actor must return from `ActorLoop` for Hive to drain the mailbox. Listen to `ctx.ProcessCtx().Done()` as in the ticker example above.

### 4. Scheduling a Request

A simple actor can hand a request to Hive instead of maintaining its own timer, pending request, cancellation function and completion channel. Call `Schedule` once from `HandleMessage`, then return. Hive sends the result or cancellation; do not also send on `Response()`. The caller still uses `Registry.Ask`. If constructing a request manually, provide an empty buffered response channel with room for one reply.

Use a zero-value `hive.Slot` field per independent group of requests. A slot belongs to one actor instance; do not copy it or share it between actors.

| Option | Execution |
| --- | --- |
| `After(d)` | Wait at least `d` from acceptance, without blocking the mailbox. Without a slot, each request is independent. |
| `ReplacePending(&a.refresh)` | Replace only the pending request. Execute in the actor loop, serialized with other handlers. |
| `Latest(&a.paths)` | Replace the pending request and cancel any running operation in this slot. Execute asynchronously, with at most one running and one pending per slot. |

Use at most one slot option. Without `After`, work is eligible immediately after the handler returns. Without `Latest`, the function runs on the actor goroutine and blocks the mailbox **during execution**, not during the delay.

For example, refresh the same watch after two seconds, but switch targets immediately. Branch queries can run while waiting, never during the read:

```go
var delay time.Duration
if a.active == req.Payload {
    delay = 2 * time.Second
}
if req.Context().Err() == nil {
    a.active = req.Payload
}
root := req.Payload.root
req.Schedule(ctx, func(ctx context.Context) (string, error) {
    return a.changes(ctx, root)
}, hive.After(delay), hive.ReplacePending(&a.refresh))
```

For path completion, capture immutable inputs and a concurrency-safe lookup function. A `Latest` worker can overlap other handlers and other slots; it must not access mutable actor state.

```go
lookup, prefix := a.lookup, req.Payload.prefix
req.Schedule(ctx, func(ctx context.Context) ([]string, error) {
    return lookup(ctx, prefix)
}, hive.After(120*time.Millisecond), hive.Latest(&a.paths))
```

See [the runnable example](examples/scheduled/main.go). The application decides when to ask again and whether results still apply. Hive does not poll or retry.

**Ordering and cancellation**

- Acceptance order is the order in which the actor schedules valid requests, not the order concurrent callers started. An already canceled request cannot supersede another. Check the request context before changing your own actor state.
- A superseded request receives `context.Canceled`. Canceling the context passed to `Ask` also drops pending work or cancels active work without a replacement. Pass the function's context to blocking operations.
- Cancellation is not completion. If a replacement is accepted at 20 ms with a 120 ms delay and the old function returns at 180 ms, the replacement is eligible at 180 ms, not 300 ms. A late result cannot produce a second reply.
- Actor shutdown and restart discard pending work, cancel running work and wait for it to return. A function that ignores cancellation can delay shutdown or restart. A panic in an inline scheduled function returns an error and restarts the actor; a panic in a `Latest` worker returns an error without restarting it. Panics are logged.

## Production-Ready Features

Hive is designed with production requirements in mind.

### Panic Recovery

If a simple `Actor` panics while handling a message, its process will automatically recover. It logs the panic, discards the faulty actor instance, and creates a new one using the original producer function. This prevents a single buggy actor from being permanently disabled.

### Backpressure and Non-Blocking Dispatch

`DispatchMessage` and `DispatchExisting` do not wait for mailbox space. If an actor's mailbox is full, the call returns an error immediately: `hive.process.sendMessage: actor mailbox is full`.

This design prevents a slow actor from blocking the caller and causing cascading failures. The caller can then decide how to handle the backpressure, for example, by implementing a retry strategy with backoff:

```go
func dispatchWithRetry(dispatcher hive.Dispatcher, actorID hive.ID, msg hive.Message, retries int, backoff time.Duration) error {
	var err error
	for i := 0; i < retries; i++ {
		err = dispatcher.DispatchMessage(actorID, msg)
		if err == nil {
			return nil // Success
		}

		// Check for a full mailbox error.
		if strings.Contains(err.Error(), "actor mailbox is full") {
			time.Sleep(backoff)
			continue // Retry
		}

		// For other errors, fail immediately.
		return err
	}
	return fmt.Errorf("failed after %d retries: %w", retries, err)
}
```

### Configurable Mailbox Size

The default mailbox size for an actor is 64. You can override this on a per-type basis using the `WithMailboxSize` option during registration. This allows you to tune actors based on their expected message volume and processing speed.

```go
// Register an actor with a larger mailbox.
registry.MustRegisterActor(
    "high-volume-actor",
    NewHighVolumeActor,
    hive.WithMailboxSize(256),
)
```

## Performance

Hive is designed for high-throughput, low-latency workloads. Benchmarks demonstrate that it scales efficiently when work is distributed
across multiple actors.

### Benchmark Results

The following benchmarks were run on an AMD Ryzen 5 7640U CPU. They measure the performance of `DispatchMessage` under different levels
of concurrency and actor distribution.


```sh
goos: linux goarch: amd64 pkg: github.com/qlchub/hive cpu: AMD Ryzen 5 7640U w/ Radeon 760M Graphics
BenchmarkDispatch/1-Goroutine_1-Actor-12                 1000000              1052 ns/op             464 B/op         12 allocs/op
BenchmarkDispatch/10-Goroutines_1-Actor-12               1000000              1596 ns/op             770 B/op         20 allocs/op
BenchmarkDispatch/10-Goroutines_100-Actors-12           46053830                39.04 ns/op            5 B/op          0 allocs/op
BenchmarkDispatch/100-Goroutines_100-Actors-12          36302100                51.28 ns/op           11 B/op          0 allocs/op
BenchmarkDispatch/100-Goroutines_1000-Actors-12         33734709                35.04 ns/op            0 B/op          0 allocs/op
```


### Key Takeaways for Users

-   **Exceptional Performance for Distributed Workloads**: When your application's work is spread across many actors (e.g., one actor per
user session, device, or job), Hive achieves extremely high throughput (**35-50 ns/op**) with virtually **zero memory allocations**. This
makes it ideal for scalable, concurrent systems.

-   **Architectural Guidance**: The performance data highlights a key design principle of actor systems: **avoid bottlenecks**. Funneling
high-volume, concurrent requests to a single actor will lead to contention, as seen in the single-actor benchmarks. For optimal
performance, partition your work across a larger number of actors.

-   **Proven Scalability**: The framework scales efficiently as you add more actors and goroutines, ensuring your application can handle
growing loads without a significant increase in per-message overhead.

## Development

This project uses Go modules and includes a `Makefile` for common development tasks.

### Where to start reading

The root package is the public API and wires the runtime together. Start with `Registry.DispatchMessage` in [registry.go](registry.go). It finds or starts a process, delivers the message to its mailbox, and returns without waiting for the actor to handle it.

| Question | Start here |
| --- | --- |
| What identifies an actor and which execution modes exist? | [domain](internal/domain/) |
| Where are actor types and their factories registered? | [registration](internal/features/registration/catalog.go) |
| What creates a process, restarts an actor or stops the registry? | [lifecycle manager](internal/features/lifecycle/manager.go) and [process](internal/features/lifecycle/process.go) |
| How does a message reach the mailbox? | [messaging](internal/features/messaging/mailbox.go) and the [in-memory adapter](internal/adapters/mailbox/memory.go) |
| Who reads the mailbox and invokes the handler? | [execution](internal/features/execution/run.go) |
| How does `Ask` wait for a typed reply or cancellation? | [request](internal/features/request/ask.go) |
| How do `After`, `ReplacePending` and `Latest` interact? | [scheduling](internal/features/scheduling/) |

For example, on a handler panic, execution reports the failure to lifecycle. Lifecycle stops the old scheduler, waits for its work, and uses the registered factory to restart the actor with the same mailbox.

Features own the interfaces they need. The root package chooses an adapter in `NewRegistry`. Features do not import adapters, the domain does not import features, and internal packages do not import the public package. Tests beside each package cover its own behavior; the root tests exercise the public API across those boundaries.

### Prerequisites

-   Go (version 1.27 or later)
-   Make

Each development tool has its own pair of files under `tools/`, for example `mockery.mod` and `mockery.sum`. The Makefile runs the pinned versions without a global installation.

### Running Tests

To run all tests and generate mocks:

```sh
make test
```

`make test` runs `make generate` before `go test`. If you run `go test` directly, run `make generate` first. The generated `mock_*_test.go` files belong to the `hive_test` package and are not committed.

## License

This project is licensed under the MIT License.
