package registration

import (
	"log/slog"
	"testing"

	"github.com/qlchub/hive/v2/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestRegistrationIsUniqueAcrossActorKinds(t *testing.T) {
	catalog := make(Catalog[func() string])
	catalog.MustRegister(slog.Default(), "reader", domain.Simple, func() string { return "original" }, func() int { return 7 })
	require.PanicsWithValue(t, "hive.Registry.MustRegisterLoopingActor: looping actor type already registered [type=reader]", func() {
		catalog.MustRegister(slog.Default(), "reader", domain.Looping, nil, func() int { panic("duplicate must not apply options") })
	})
	def := catalog["reader"]
	require.Equal(t, "original", def.Producer())
	require.Equal(t, 7, def.MailboxSize)
	require.Equal(t, domain.Simple, def.Mode)
}
