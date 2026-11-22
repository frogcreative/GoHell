package hack

import (
	"math"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

const (
	flyName = "fly"

	flyModeAbility = 0
	flyModeMotion  = 1
)

type fly struct{}

func newFly() Module { return &fly{} }

func (*fly) Info() Info {
	return Info{
		Name:        flyName,
		Title:       "Fly",
		Description: "Ability mode grants creative flight. Motion mode pushes you through the air instead.",
		Aliases:     []string{"flight"},
		Fields: []Field{
			{Key: "mode", Label: "Mode", Kind: KindDropdown, Options: []string{"Ability", "Motion"}, Default: flyModeAbility},
			{Key: "speed", Label: "Horizontal speed", Kind: KindSlider, Min: 0.5, Max: 10, Step: 0.1, Default: 1.5},
			{Key: "vspeed", Label: "Vertical speed (motion mode)", Kind: KindSlider, Min: 0.1, Max: 3, Step: 0.1, Default: 0.6},
			{Key: "autofly", Label: "Start already flying (ability mode)", Kind: KindToggle, Default: false},
		},
	}
}

func (*fly) abilityMode(s *Session) bool {
	return s.Store.Enabled(flyName) && s.Store.Int(flyName, "mode") == flyModeAbility
}

// Changed always pushes the current abilities, which also restores the server's copy when ability mode ends.
func (f *fly) Changed(s *Session) {
	ad := s.baseAbilities()
	if f.abilityMode(s) {
		ad = f.patch(s, ad)
	}
	s.ToClient(&packet.UpdateAbilities{AbilityData: ad})
}

func (*fly) patch(s *Session, ad protocol.AbilityData) protocol.AbilityData {
	ad = cloneAbilities(ad)
	idx := -1
	for i, l := range ad.Layers {
		if l.Type == protocol.AbilityLayerTypeBase {
			idx = i
			break
		}
	}
	if idx < 0 {
		ad.Layers = append(ad.Layers, protocol.AbilityLayer{
			Type:             protocol.AbilityLayerTypeBase,
			VerticalFlySpeed: protocol.AbilityBaseVerticalFlySpeed,
			WalkSpeed:        protocol.AbilityBaseWalkSpeed,
		})
		idx = len(ad.Layers) - 1
	}
	l := &ad.Layers[idx]
	l.Abilities |= protocol.AbilityMayFly | protocol.AbilityFlySpeed
	l.Values |= protocol.AbilityMayFly
	if s.Store.Bool(flyName, "autofly") {
		l.Values |= protocol.AbilityFlying
	}
	l.FlySpeed = float32(protocol.AbilityBaseFlySpeed * s.Store.Float(flyName, "speed"))
	return ad
}

func (f *fly) HandleServer(s *Session, pk packet.Packet) bool {
	if p, ok := pk.(*packet.UpdateAbilities); ok && f.abilityMode(s) && p.AbilityData.EntityUniqueID == s.Self().UniqueID {
		p.AbilityData = f.patch(s, p.AbilityData)
	}
	return false
}

func (*fly) HandleClient(s *Session, pk packet.Packet) bool {
	in, ok := pk.(*packet.PlayerAuthInput)
	if !ok || !s.Store.Enabled(flyName) || s.Store.Int(flyName, "mode") != flyModeMotion {
		return false
	}

	d := in.InputData
	forward := b2f(d.Load(packet.InputFlagUp) || d.Load(packet.InputFlagUpLeft) || d.Load(packet.InputFlagUpRight)) -
		b2f(d.Load(packet.InputFlagDown) || d.Load(packet.InputFlagDownLeft) || d.Load(packet.InputFlagDownRight))
	strafe := b2f(d.Load(packet.InputFlagRight) || d.Load(packet.InputFlagUpRight) || d.Load(packet.InputFlagDownRight)) -
		b2f(d.Load(packet.InputFlagLeft) || d.Load(packet.InputFlagUpLeft) || d.Load(packet.InputFlagDownLeft))

	yaw := float64(in.Yaw) * math.Pi / 180
	fwd := mgl32.Vec3{float32(-math.Sin(yaw)), 0, float32(math.Cos(yaw))}
	right := mgl32.Vec3{float32(-math.Cos(yaw)), 0, float32(-math.Sin(yaw))}
	move := fwd.Mul(forward).Add(right.Mul(strafe))
	if move.Len() > 1 {
		move = move.Normalize()
	}

	// Speed 1.0 is 0.2 blocks per tick.
	v := move.Mul(float32(0.2 * s.Store.Float(flyName, "speed")))
	vspeed := float32(s.Store.Float(flyName, "vspeed"))
	v[1] = vspeed*b2f(d.Load(packet.InputFlagJumping) || d.Load(packet.InputFlagJumpDown)) -
		vspeed*b2f(d.Load(packet.InputFlagSneaking) || d.Load(packet.InputFlagSneakDown))

	s.ToClient(&packet.SetActorMotion{EntityRuntimeID: s.Self().RuntimeID, Velocity: v, Tick: in.Tick})
	return false
}
