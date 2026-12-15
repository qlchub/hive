package hive

import (
	"context"
	"fmt"
	"log/slog"
)

// process represents the runtime instance of an actor. It manages the actor's
// lifecycle, message channel (mailbox), and the execution of its logic.
// This type is not exported and is managed internally by the Registry.
type process struct {
	registry      *Registry
	actorID       ID
	actorLogic    any
	isLooping     bool
	producer      actorProducerFunc
	msgCh         chan Message
	actorCtx      *Context
	processCancel context.CancelFunc
}

// newProcess creates and initializes a new actor process.
// It is called by the Registry when an actor needs to be started.
// The actor's specific logic (simple or looping) is instantiated via actorUnit.producer.
// The provided registryCtx and dispatcher are used to create the actor's specific context.
func newProcess(reg *Registry, id ID, actorUnit actorUnit, registryCtx context.Context, dispatcher Dispatcher) *process {
	processCtx, processCancel := context.WithCancel(registryCtx)

	actorLogger := reg.logger.With(
		slog.String("actor_type", string(id.Type)),
		slog.String("actor_id", string(id.ID)),
	)

	actorCtx := NewContext(actorLogger, id, registryCtx, processCtx, processCancel, dispatcher)

	p := &process{
		registry:      reg,
		actorID:       id,
		actorLogic:    actorUnit.producer(),
		isLooping:     actorUnit.isLooping,
		producer:      actorUnit.producer,
		msgCh:         make(chan Message, actorUnit.opts.MailboxSize),
		actorCtx:      actorCtx,
		processCancel: processCancel,
	}
	return p
}

// run is the main goroutine for an actor process.
// It starts the actor's message processing loop (for simple actors) or its custom loop (for looping actors).
// This method is intended to be run in a separate goroutine.
func (p *process) run() {
	defer p.registry.removeProcess(p.actorID)
	defer p.shutdown()

	p.actorCtx.Logger().Debug("hive.process.run: process loop started")

	if p.isLooping {
		looper := p.actorLogic.(LoopingActor).NewActorLoop(p.actorCtx)
		err := looper.ActorLoop(p.msgCh)
		if err != nil {
			p.actorCtx.Logger().Error("hive.process.run: actor loop exited with error", slog.Any("error", err))
		}
		return
	}

	for p.runInstance() {
		p.actorCtx.scheduler.stop()
		if p.actorCtx.ProcessCtx().Err() != nil {
			return
		}
		p.actorLogic = p.producer()
	}
}

func (p *process) shutdown() {
	p.processCancel()
	p.registry.mu.Lock()
	close(p.msgCh)
	p.registry.mu.Unlock()

	if !p.isLooping {
		for msg := range p.msgCh {
			if req, ok := msg.(interface{ rejectQueued() bool }); ok && !req.rejectQueued() {
				p.actorCtx.Logger().Error("hive.process.shutdown: cannot deliver queued request cancellation")
			}
		}
		p.actorCtx.scheduler.stop()
	}
	p.actorCtx.Logger().Debug("hive.process.run: process loop finished")
}

func (p *process) runInstance() (restart bool) {
	actor := p.actorLogic.(Actor)
	ctx := p.actorCtx
	s := &scheduler{}
	ctx.scheduler = s
	defer func() {
		if v := recover(); v != nil {
			ctx.Logger().Error("hive.process.run: actor panicked, restarting", "panic", v)
			restart = true
		}
	}()

	for ctx.ProcessCtx().Err() == nil {
		select {
		case msg := <-p.msgCh:
			if err := actor.HandleMessage(ctx, msg); err != nil {
				ctx.Logger().Error("hive.process.run: actor message handler error", slog.Any("error", err))
			}
			if !s.changed {
				continue
			}
		case <-s.wake:
		case <-s.due:
		case result := <-s.done:
			s.finish(ctx, result)
		case <-ctx.ProcessCtx().Done():
			return false
		}
		s.dispatch(ctx)
	}
	return false
}

// sendMessage attempts to send a message to the actor's mailbox (msgCh).
// This is a non-blocking send. If the mailbox is full, it returns an error immediately.
//
// Returns:
//   - nil: If the message was successfully sent to the actor's mailbox.
//   - error: If the actor's process is shutting down or if the mailbox is full,
//     in which case the message is not delivered.
func (p *process) sendMessage(msg Message) error {
	if p.actorCtx.ProcessCtx().Err() != nil {
		return fmt.Errorf("hive.process.sendMessage: actor failed to send message: process shutting down [actor_id=%s]", p.actorID)
	}
	select {
	case p.msgCh <- msg:
		return nil
	default:
		return fmt.Errorf("hive.process.sendMessage: actor mailbox is full [actor_id=%s]", p.actorID)
	}
}
