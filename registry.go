package hive

import (
	"context"
	"log/slog"

	"github.com/qlchub/hive/v2/internal/adapters/mailbox"
	"github.com/qlchub/hive/v2/internal/domain"
	"github.com/qlchub/hive/v2/internal/features/lifecycle"
)

var ErrActorNotFound = lifecycle.ErrActorNotFound

// Registry manages the lifecycle of actors. It allows registering actor types,
// dispatching messages to actors, and gracefully shutting down all active actors.
// Each actor instance is run in its own goroutine (process).
type Registry struct {
	actors *lifecycle.Manager[Message]
}

// NewRegistry creates and initializes a new actor Registry.
// It sets up a root context that can be used to signal shutdown to all actors
// managed by this registry.
func NewRegistry(ctx context.Context) *Registry {
	ctx, cancel := context.WithCancel(ctx)
	return &Registry{actors: lifecycle.New(ctx, cancel, mailbox.NewMemory[Message], rejectQueued)}
}

// MustRegisterActor registers a new actor type with the registry.
// An actor type is defined by its Type and a producer function that creates instances of the actor.
// This version is for actors implementing the `Actor` interface (simple, non-looping actors).
// It panics if the actorType is already registered.
//
// Parameters:
//   - actorType: The Type identifier for this kind of actor.
//   - producer: A function that returns a new instance of an object implementing the Actor interface.
func (r *Registry) MustRegisterActor[T Actor](actorType Type, producer func() T, opts ...Option) {
	r.register(actorType, domain.Simple, r.simpleActor(producer), opts)
}

func (r *Registry) MustRegisterActorAndRun[T Actor](actorType Type, producer func() T, opts ...Option) (ID, error) {
	r.MustRegisterActor(actorType, producer, opts...)

	return r.RunActor(actorType)
}

// portChargingStatusManagerID, err := actorRegistry.RunActor(elomap.PortChargingStatusManagerActorType)
// if err != nil {
// 	return fmt.Errorf("elomap.run: failed to start ports actor: %w", err)
// }

// MustRegisterLoopingActor registers a new looping actor type with the registry.
// A looping actor type is defined by its Type and a producer function that creates instances
// of actors implementing the `LoopingActor` interface.
// It panics if the actorType is already registered.
//
// Parameters:
//   - actorType: The Type identifier for this kind of actor.
//   - producer: A function that returns a new instance of an object implementing the LoopingActor interface.
func (r *Registry) MustRegisterLoopingActor[T LoopingActor](actorType Type, producer func() T, opts ...Option) {
	r.register(actorType, domain.Looping, r.loopingActor(producer), opts)
}

func (r *Registry) MustRegisterLoopingActorAndRun[T LoopingActor](actorType Type, producer func() T, opts ...Option) (ID, error) {
	r.MustRegisterLoopingActor(actorType, producer, opts...)

	return r.RunActor(actorType)
}

func (r *Registry) register(actorType Type, mode domain.ProcessMode, producer lifecycle.Producer[Message], opts []Option) {
	r.actors.Register(string(actorType), mode, producer, func() int {
		options := defaultOptions()
		for _, opt := range opts {
			opt(&options)
		}
		return options.MailboxSize
	})
}

// DispatchMessage sends a message to the actor identified by the given ID.
// If the actor process does not exist, DispatchMessage will attempt to create and start it,
// using the provided message as the initial message for the new actor.
// If the actor's mailbox is full, an error is returned and the message is dropped.
// If the registry is shutting down and a new actor needs to be created, an error is returned.
//
// Parameters:
//   - id: The ID of the target actor.
//   - msg: The message to send.
//
// Returns an error if the message could not be dispatched (e.g., actor type not registered,
// mailbox full, registry shutting down, invalid actor ID).
func (r *Registry) DispatchMessage(id ID, msg Message) error {
	return r.actors.Dispatch(id.address(), msg)
}

func (r *Registry) DispatchExisting(id ID, msg Message) error {
	return r.actors.DispatchExisting(id.address(), msg)
}

func (r *Registry) DispatchTypeMessage(typ Type, msg Message) error {
	return r.DispatchMessage(NewID(typ, EntityID(GenerateUID())), msg)
}

// GracefulStop signals all active actor processes to shut down and waits for them to complete.
// It cancels the registry's context, which actors should listen to, and then waits on
// a sync.WaitGroup for all actor goroutines to finish.
func (r *Registry) GracefulStop() {
	r.actors.Stop()
}

// SetLogger sets the logger for the Registry.
// This allows users to provide a custom slog.Logger instance for all registry-related logging.
func (r *Registry) SetLogger(logger *slog.Logger) {
	r.actors.SetLogger(logger)
}

// RunActor creates and starts a new actor instance of the specified type.
// This method is used to explicitly start an actor without sending an initial message.
// The actor will be assigned a new unique entity ID.
//
// Parameters:
//   - actorType: The Type identifier for the kind of actor to run.
//
// Returns:
//   - The ID of the newly created and started actor.
//   - An error if the actor type is not registered or if the registry is shutting down.
func (r *Registry) RunActor(actorType Type) (ID, error) {
	id := NewID(actorType, EntityID(GenerateUID()))
	if err := r.actors.Run(id.address()); err != nil {
		return ID{}, err
	}
	return id, nil
}
