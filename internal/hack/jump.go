package hack

import (
	"github.com/go-gl/mathgl/mgl32"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

const jumpName = "jump"

type jump struct{}

func newJump() Module { return &jump{} }

func (*jump) Info() Info {
	return Info{
		Name:        jumpName,
		Title:       "Jump",
		Description: "Higher jumps, optionally repeatable in mid-air.",
		Fields: []Field{
			{Key: "power", Label: "Jump power (vanilla is 0.42)", Kind: KindSlider, Min: 0.3, Max: 3, Step: 0.05, Default: 0.9},
			{Key: "infinite", Label: "Jump in mid-air", Kind: KindToggle, Default: false},
		},
	}
}

// The jump is a motion packet sent to the client at the moment the jump key goes down.
func (*jump) HandleClient(s *Session, pk packet.Packet) bool {
	in, ok := pk.(*packet.PlayerAuthInput)
	if !ok || !s.Store.Enabled(jumpName) || !in.InputData.Load(packet.InputFlagStartJumping) {
		return false
	}
	self := s.Self()
	if !s.Store.Bool(jumpName, "infinite") && !self.Grounded && !self.WasGrounded {
		return false
	}
	s.ToClient(&packet.SetActorMotion{
		EntityRuntimeID: self.RuntimeID,
		Velocity:        mgl32.Vec3{in.Delta.X(), float32(s.Store.Float(jumpName, "power")), in.Delta.Z()},
		Tick:            in.Tick,
	})
	return false
}
