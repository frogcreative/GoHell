package hack

import (
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

const velocityName = "velocity"

type velocity struct{}

func newVelocity() Module { return &velocity{} }

func (*velocity) Info() Info {
	return Info{
		Name:        velocityName,
		Title:       "Velocity",
		Description: "Scales the knockback the server applies to you.",
		Aliases:     []string{"vel"},
		Fields: []Field{
			{Key: "horizontal", Label: "Horizontal (%)", Kind: KindSlider, Min: 0, Max: 200, Step: 5, Default: 50.0},
			{Key: "vertical", Label: "Vertical (%)", Kind: KindSlider, Min: 0, Max: 200, Step: 5, Default: 100.0},
		},
	}
}

func (*velocity) HandleServer(s *Session, pk packet.Packet) bool {
	if !s.Store.Enabled(velocityName) {
		return false
	}
	h := float32(s.Store.Float(velocityName, "horizontal") / 100)
	v := float32(s.Store.Float(velocityName, "vertical") / 100)
	self := s.Self().RuntimeID

	switch p := pk.(type) {
	case *packet.SetActorMotion:
		if p.EntityRuntimeID == self {
			p.Velocity = scaleMotion(p.Velocity, h, v)
		}
	case *packet.MotionPredictionHints:
		if p.EntityRuntimeID == self {
			p.Velocity = scaleMotion(p.Velocity, h, v)
		}
	}
	return false
}
