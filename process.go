package hive

import (
	"github.com/qlchub/hive/v2/internal/features/lifecycle"
	"github.com/qlchub/hive/v2/internal/features/scheduling"
)

func (r *Registry) simpleActor[T Actor](producer func() T) lifecycle.Producer[Message] {
	return func(env lifecycle.Environment) lifecycle.Instance[Message] {
		ctx := r.actorContext(env)
		actor := producer()
		return lifecycle.Instance[Message]{
			Handle: func(msg Message) error {
				return actor.HandleMessage(ctx, msg)
			},
			Restart: func(s *scheduling.Scheduler) {
				ctx.scheduler = s
				actor = producer()
			},
		}
	}
}

func (r *Registry) loopingActor[T LoopingActor](producer func() T) lifecycle.Producer[Message] {
	return func(env lifecycle.Environment) lifecycle.Instance[Message] {
		ctx := r.actorContext(env)
		actor := producer()
		return lifecycle.Instance[Message]{
			Loop: func(inbox <-chan Message) error {
				return actor.NewActorLoop(ctx).ActorLoop(inbox)
			},
		}
	}
}

func (r *Registry) actorContext(env lifecycle.Environment) *Context {
	id := ID{Type: Type(env.ID.Type), ID: EntityID(env.ID.Entity), uniqueID: env.ID.CachedKey}
	ctx := NewContext(env.Logger, id, env.RegistryCtx, env.ProcessCtx, env.Cancel, r)
	ctx.scheduler = env.Scheduler
	return ctx
}
