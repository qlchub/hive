package mailbox

import (
	"github.com/qlchub/hive/v2/internal/domain"
	"github.com/qlchub/hive/v2/internal/features/messaging"
)

type memory[M domain.Message] chan M

func NewMemory[M domain.Message](size int) messaging.Mailbox[M] {
	return make(memory[M], size)
}

func (m memory[M]) TrySend(msg M) bool {
	select {
	case m <- msg:
		return true
	default:
		return false
	}
}

func (m memory[M]) Messages() <-chan M {
	return m
}

func (m memory[M]) Close() {
	close(m)
}
