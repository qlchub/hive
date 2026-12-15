package registration

import (
	"fmt"
	"log/slog"

	"github.com/qlchub/hive/v2/internal/domain"
)

// Definition holds the producer function and type information for a registered actor type.
type Definition[F any] struct {
	Producer    F
	Mode        domain.ProcessMode
	MailboxSize int
}

type Catalog[F any] map[string]Definition[F]

func (c Catalog[F]) MustRegister(logger *slog.Logger, actorType string, mode domain.ProcessMode, producer F, mailboxSize func() int) {
	method, kind := "hive.Registry.MustRegisterActor", "actor"
	if mode == domain.Looping {
		method, kind = "hive.Registry.MustRegisterLoopingActor", "looping actor"
	}
	if _, exists := c[actorType]; exists {
		panic(fmt.Sprintf("%s: %s type already registered [type=%s]", method, kind, actorType))
	}
	c[actorType] = Definition[F]{Producer: producer, Mode: mode, MailboxSize: mailboxSize()}
	logger.Debug(method+": "+kind+" type registered", "type", actorType, "is_looping", mode == domain.Looping)
}
