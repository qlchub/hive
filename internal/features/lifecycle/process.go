package lifecycle

import (
	"context"
	"log/slog"

	"github.com/qlchub/hive/v2/internal/domain"
	"github.com/qlchub/hive/v2/internal/features/execution"
	"github.com/qlchub/hive/v2/internal/features/messaging"
	"github.com/qlchub/hive/v2/internal/features/registration"
	"github.com/qlchub/hive/v2/internal/features/scheduling"
)

type Environment struct {
	ID          domain.Address
	Logger      *slog.Logger
	RegistryCtx context.Context
	ProcessCtx  context.Context
	Cancel      context.CancelFunc
	Scheduler   *scheduling.Scheduler
}

type Producer[M domain.Message] func(Environment) Instance[M]

type Instance[M domain.Message] struct {
	Handle  func(M) error
	Restart func(*scheduling.Scheduler)
	Loop    func(<-chan M) error
}

// process represents the runtime instance of an actor. It manages the actor's
// lifecycle, message channel (mailbox), and the execution of its logic.
// This type is not exported and is managed internally by the Registry.
type process[M domain.Message] struct {
	manager *Manager[M]
	env     Environment
	actor   Instance[M]
	mailbox messaging.Mailbox[M]
}

// newProcess creates and initializes a new actor process.
// It is called by the Registry when an actor needs to be started.
func (m *Manager[M]) newProcess(id domain.Address, def registration.Definition[Producer[M]]) *process[M] {
	ctx, cancel := context.WithCancel(m.ctx)
	logger := m.logger.With(
		slog.String("actor_type", id.Type),
		slog.String("actor_id", id.Entity),
	)
	p := &process[M]{
		manager: m,
		env: Environment{
			ID:          id,
			Logger:      logger,
			RegistryCtx: m.ctx,
			ProcessCtx:  ctx,
			Cancel:      cancel,
		},
		mailbox: m.newMailbox(def.MailboxSize),
	}
	if def.Mode == domain.Simple {
		p.env.Scheduler = scheduling.New(ctx, logger)
	}
	p.actor = def.Producer(p.env)
	return p
}

// run is the main goroutine for an actor process.
// It starts the actor's message processing loop (for simple actors) or its custom loop (for looping actors).
// This method is intended to be run in a separate goroutine.
func (p *process[M]) run() {
	defer p.manager.removeProcess(p.env.ID)
	defer p.shutdown()

	logger := p.env.Logger
	logger.Debug("hive.process.run: process loop started")
	inbox := p.mailbox.Messages()
	if p.actor.Loop != nil {
		execution.RunLoop(logger, inbox, p.actor.Loop)
		return
	}

	for {
		failure := execution.Run(p.env.ProcessCtx, logger, inbox, p.env.Scheduler, p.actor.Handle)
		if failure == nil {
			return
		}
		logger.Error("hive.process.run: actor panicked, restarting", "panic", failure)
		p.env.Scheduler.Stop()
		if p.env.ProcessCtx.Err() != nil {
			return
		}
		p.env.Scheduler = scheduling.New(p.env.ProcessCtx, logger)
		p.actor.Restart(p.env.Scheduler)
	}
}

func (p *process[M]) shutdown() {
	p.env.Cancel()
	p.manager.mu.Lock()
	p.mailbox.Close()
	p.manager.mu.Unlock()

	if p.env.Scheduler != nil {
		for msg := range p.mailbox.Messages() {
			if !p.manager.rejectQueued(msg) {
				p.env.Logger.Error("hive.process.shutdown: cannot deliver queued request cancellation")
			}
		}
		p.env.Scheduler.Stop()
	}
	p.env.Logger.Debug("hive.process.run: process loop finished")
}

func (p *process[M]) send(msg M) error {
	return messaging.Send(p.env.ProcessCtx, p.env.ID, p.mailbox, msg)
}
