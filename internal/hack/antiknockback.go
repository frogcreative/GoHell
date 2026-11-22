package hack

import (
	"math/rand/v2"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

const antiKBName = "antiknockback"

type antiKnockback struct{}

func newAntiKnockback() Module { return &antiKnockback{} }

func (*antiKnockback) Info() Info {
	return Info{
		Name:        antiKBName,
		Title:       "Anti Knockback",
		Description: "Ignores the motion the server sends when you get hit.",
		Aliases:     []string{"antikb", "akb"},
		Fields: []Field{
			{Key: "horizontal", Label: "Cancel horizontal", Kind: KindToggle, Default: true},
			{Key: "vertical", Label: "Cancel vertical", Kind: KindToggle, Default: true},
			{Key: "chance", Label: "Chance (%)", Kind: KindSlider, Min: 0, Max: 100, Step: 5, Default: 100.0},
		},
	}
}

func (*antiKnockback) HandleServer(s *Session, pk packet.Packet) bool {
	if !s.Store.Enabled(antiKBName) {
		return false
	}
	var vel *mgl32.Vec3
	switch p := pk.(type) {
	case *packet.SetActorMotion:
		if p.EntityRuntimeID == s.Self().RuntimeID {
			vel = &p.Velocity
		}
	case *packet.MotionPredictionHints:
		if p.EntityRuntimeID == s.Self().RuntimeID {
			vel = &p.Velocity
		}
	}
	if vel == nil || rand.Float64()*100 >= s.Store.Float(antiKBName, "chance") {
		return false
	}

	horizontal, vertical := s.Store.Bool(antiKBName, "horizontal"), s.Store.Bool(antiKBName, "vertical")
	if horizontal && vertical {
		return true
	}
	if horizontal {
		vel[0], vel[2] = 0, 0
	}
	if vertical {
		vel[1] = 0
	}
	return false
}
