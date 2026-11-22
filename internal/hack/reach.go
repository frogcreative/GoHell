package hack

import (
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

const reachName = "reach"

type reach struct{}

func newReach() Module { return &reach{} }

func (*reach) Info() Info {
	return Info{
		Name:        reachName,
		Title:       "Reach",
		Description: "Your clicks land on targets further away than vanilla allows.",
		Fields: append([]Field{
			{Key: "distance", Label: "Reach (blocks)", Kind: KindSlider, Min: 3.2, Max: 12, Step: 0.1, Default: 6.0},
			{Key: "expand", Label: "Hitbox expansion (blocks)", Kind: KindSlider, Min: 0, Max: 1, Step: 0.05, Default: 0.0},
		}, targetFields()...),
	}
}

// A swing that hit nothing arrives as InputFlagMissedSwing. Casting it along the view ray
// turns the clicks that were too far for vanilla into attacks.
func (*reach) HandleClient(s *Session, pk packet.Packet) bool {
	in, ok := pk.(*packet.PlayerAuthInput)
	if !ok || !s.Store.Enabled(reachName) || !in.InputData.Load(packet.InputFlagMissedSwing) {
		return false
	}
	target, hit := s.World.Cast(
		in.Position,
		lookDir(in.Yaw, in.Pitch),
		float32(s.Store.Float(reachName, "distance")),
		float32(s.Store.Float(reachName, "expand")),
		s.filter(reachName),
	)
	if hit {
		s.After(func() { s.Attack(target, false) })
	}
	return false
}
