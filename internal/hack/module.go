package hack

import (
	"strings"

	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

type Module interface {
	Info() Info
}

// ClientHook sees packets travelling from the game client to the server. Returning true drops the packet.
type ClientHook interface {
	HandleClient(s *Session, pk packet.Packet) (drop bool)
}

// ServerHook sees packets travelling from the server to the game client. Returning true drops the packet.
type ServerHook interface {
	HandleServer(s *Session, pk packet.Packet) (drop bool)
}

// Changer is called after a module is toggled or its settings are edited.
type Changer interface {
	Changed(s *Session)
}

// Order here is the order of the in-game menu and of packet hooks.
var constructors = []func() Module{
	newKillAura,
	newScaffold,
	newReach,
	newFullbright,
	newFly,
	newJump,
	newVelocity,
	newAntiKnockback,
}

// Catalog lists every module's description so a Store can be built before any player connects.
func Catalog() []Info {
	infos := make([]Info, 0, len(constructors))
	for _, c := range constructors {
		infos = append(infos, c().Info())
	}
	return infos
}

func targetFields() []Field {
	return []Field{
		{Key: "players", Label: "Target players", Kind: KindToggle, Default: true},
		{Key: "mobs", Label: "Target mobs", Kind: KindToggle, Default: false},
		{Key: "ignore", Label: "Ignore players (comma separated)", Kind: KindInput, Default: ""},
	}
}

func (s *Session) filter(module string) Filter {
	ignore := map[string]struct{}{}
	for _, name := range strings.Split(s.Store.String(module, "ignore"), ",") {
		if name = strings.ToLower(strings.TrimSpace(name)); name != "" {
			ignore[name] = struct{}{}
		}
	}
	return Filter{
		Players: s.Store.Bool(module, "players"),
		Mobs:    s.Store.Bool(module, "mobs"),
		Ignore:  ignore,
	}
}
