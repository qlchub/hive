package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/qlchub/hive/v2/internal/domain"
	"github.com/qlchub/hive/v2/internal/features/messaging"
	"github.com/qlchub/hive/v2/internal/features/registration"
)

var ErrActorNotFound = errors.New("actor not found")

type Manager[M domain.Message] struct {
	logger       *slog.Logger
	types        registration.Catalog[Producer[M]]
	processes    map[string]*process[M]
	mu           sync.RWMutex
	ctx          context.Context
	cancel       context.CancelFunc
	wg           sync.WaitGroup
	newMailbox   func(int) messaging.Mailbox[M]
	rejectQueued func(M) bool
}

func New[M domain.Message](ctx context.Context, cancel context.CancelFunc, newMailbox func(int) messaging.Mailbox[M], rejectQueued func(M) bool) *Manager[M] {
	return &Manager[M]{
		ctx:          ctx,
		cancel:       cancel,
		logger:       slog.Default(),
		types:        make(registration.Catalog[Producer[M]]),
		processes:    make(map[string]*process[M]),
		newMailbox:   newMailbox,
		rejectQueued: rejectQueued,
	}
}

func (m *Manager[M]) Context() context.Context {
	return m.ctx
}

func (m *Manager[M]) SetLogger(logger *slog.Logger) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.logger = logger
}

func (m *Manager[M]) Register(typ string, mode domain.ProcessMode, producer Producer[M], mailboxSize func() int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.types.MustRegister(m.logger, typ, mode, producer, mailboxSize)
}

func (m *Manager[M]) Dispatch(id domain.Address, msg M) error {
	return m.dispatch(id, msg, true)
}

func (m *Manager[M]) DispatchExisting(id domain.Address, msg M) error {
	return m.dispatch(id, msg, false)
}

func (m *Manager[M]) dispatch(id domain.Address, msg M, createIfMissing bool) error {
	if err := messaging.Validate(id); err != nil {
		return err
	}
	key := id.String()
	m.mu.RLock()
	if p := m.processes[key]; p != nil {
		err := p.send(msg)
		m.mu.RUnlock()
		return err
	}
	m.mu.RUnlock()
	if !createIfMissing {
		return fmt.Errorf("hive.Registry.DispatchExisting: %w [actor_id=%s]", ErrActorNotFound, id)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if p := m.processes[key]; p != nil {
		return p.send(msg)
	}
	if m.ctx.Err() != nil {
		return fmt.Errorf("hive.Registry.DispatchMessage: registry is shutting down, cannot create new actor [actor_id=%s]", id)
	}
	def, ok := m.types[id.Type]
	if !ok {
		return fmt.Errorf("hive.Registry.DispatchMessage: actor type not registered [actor_type=%s]", id.Type)
	}
	p := m.newProcess(id, def)
	if any(msg) != nil {
		if err := p.send(msg); err != nil {
			p.env.Cancel()
			return err
		}
	}
	m.start(p)
	return nil
}

func (m *Manager[M]) Run(id domain.Address) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ctx.Err() != nil {
		return fmt.Errorf("hive.Registry.RunActor: registry is shutting down, cannot create new actor [actor_type=%s]", id.Type)
	}
	def, ok := m.types[id.Type]
	if !ok {
		return fmt.Errorf("hive.Registry.RunActor: actor type not registered [actor_type=%s]", id.Type)
	}
	m.start(m.newProcess(id, def))
	return nil
}

func (m *Manager[M]) start(p *process[M]) {
	m.processes[p.env.ID.String()] = p
	m.wg.Go(p.run)
}

// removeProcess is an internal method called by an actor's process (goroutine) when it exits.
// It removes the actor process from the registry's active processes map.
func (m *Manager[M]) removeProcess(id domain.Address) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !id.Valid() {
		m.logger.Error("hive.Registry.removeProcess: called with invalid actorID", slog.Any("type", id.Type), slog.Any("id", id.Entity))
		return
	}
	delete(m.processes, id.String())
	m.logger.Debug("hive.Registry.removeProcess: process removed from registry", slog.String("actor_id", id.String()))
}

func (m *Manager[M]) Stop() {
	m.mu.RLock()
	logger := m.logger
	m.mu.RUnlock()
	logger.Debug("hive.Registry.GracefulStop: registry stopping")
	m.mu.Lock()
	m.cancel()
	m.mu.Unlock()
	m.wg.Wait()
	logger.Debug("hive.Registry.GracefulStop: registry stopped")
}
