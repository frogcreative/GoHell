package hack

import (
	"slices"
	"time"

	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

const killAuraName = "killaura"

type killAura struct {
	last time.Time
}

func newKillAura() Module { return &killAura{} }

func (*killAura) Info() Info {
	return Info{
		Name:        killAuraName,
		Title:       "Kill Aura",
		Description: "Attacks nearby targets without you aiming.",
		Aliases:     []string{"ka", "aura"},
		Fields: append([]Field{
			{Key: "range", Label: "Range (blocks)", Kind: KindSlider, Min: 2, Max: 8, Step: 0.1, Default: 4.2},
			{Key: "cps", Label: "Attacks per second", Kind: KindSlider, Min: 1, Max: 20, Step: 1, Default: 8.0},
			{Key: "targets", Label: "Targets per attack", Kind: KindSlider, Min: 1, Max: 5, Step: 1, Default: 1.0},
			{Key: "fov", Label: "Field of view (degrees)", Kind: KindSlider, Min: 30, Max: 360, Step: 10, Default: 360.0},
			{Key: "rotate", Label: "Face the target (server side only)", Kind: KindToggle, Default: true},
			{Key: "swing", Label: "Swing arm", Kind: KindToggle, Default: true},
		}, targetFields()...),
	}
}

// PlayerAuthInput arrives every tick, so it doubles as the aura's clock.
func (k *killAura) HandleClient(s *Session, pk packet.Packet) bool {
	in, ok := pk.(*packet.PlayerAuthInput)
	if !ok || !s.Store.Enabled(killAuraName) {
		return false
	}
	cps := max(1, s.Store.Float(killAuraName, "cps"))
	if time.Since(k.last) < time.Duration(float64(time.Second)/cps) {
		return false
	}

	targets := s.World.Nearby(in.Position, float32(s.Store.Float(killAuraName, "range")), s.filter(killAuraName))
	if fov := float32(s.Store.Float(killAuraName, "fov")); fov < 360 {
		targets = slices.DeleteFunc(targets, func(t Target) bool {
			yaw, _ := lookAt(in.Position, t.Center())
			return abs32(angleDiff(yaw, in.Yaw)) > fov/2
		})
	}
	if limit := s.Store.Int(killAuraName, "targets"); len(targets) > limit {
		targets = targets[:limit]
	}
	if len(targets) == 0 {
		return false
	}
	k.last = time.Now()

	if s.Store.Bool(killAuraName, "rotate") {
		yaw, pitch := lookAt(in.Position, targets[0].Center())
		in.Yaw, in.HeadYaw, in.Pitch = yaw, yaw, pitch
	}
	swing := s.Store.Bool(killAuraName, "swing")
	s.After(func() {
		for i, t := range targets {
			s.Attack(t.Entity, swing && i == 0)
		}
	})
	return false
}
