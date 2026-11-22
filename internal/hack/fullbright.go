package hack

import (
	"time"

	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

const (
	fullbrightName = "fullbright"
	// Ten hours of ticks. The effect is also refreshed on a timer, so this only has to outlast the gap.
	nightVisionTicks = 20 * 60 * 60 * 10
)

type fullbright struct {
	ticks int
}

func newFullbright() Module { return &fullbright{} }

func (*fullbright) Info() Info {
	return Info{
		Name:        fullbrightName,
		Title:       "Full Brightness",
		Description: "Everything is lit as if you had night vision.",
		Aliases:     []string{"fb", "brightness"},
		Fields: []Field{
			{Key: "refresh", Label: "Reapply every (seconds)", Kind: KindSlider, Min: 2, Max: 60, Step: 1, Default: 10.0},
		},
	}
}

func (f *fullbright) Changed(s *Session) {
	f.ticks = 0
	if s.Store.Enabled(fullbrightName) {
		f.apply(s)
		return
	}
	s.ToClient(&packet.MobEffect{
		EntityRuntimeID: s.Self().RuntimeID,
		Operation:       packet.MobEffectRemove,
		EffectType:      packet.EffectNightVision,
	})
}

func (f *fullbright) apply(s *Session) {
	s.ToClient(&packet.MobEffect{
		EntityRuntimeID: s.Self().RuntimeID,
		Operation:       packet.MobEffectAdd,
		EffectType:      packet.EffectNightVision,
		Duration:        nightVisionTicks,
		Ambient:         true,
	})
}

func (f *fullbright) HandleClient(s *Session, pk packet.Packet) bool {
	if _, ok := pk.(*packet.PlayerAuthInput); !ok || !s.Store.Enabled(fullbrightName) {
		return false
	}
	f.ticks++
	if f.ticks >= s.Store.Int(fullbrightName, "refresh")*20 {
		f.ticks = 0
		f.apply(s)
	}
	return false
}

func (*fullbright) HandleServer(s *Session, pk packet.Packet) bool {
	if !s.Store.Enabled(fullbrightName) {
		return false
	}
	switch p := pk.(type) {
	case *packet.MobEffect:
		return p.EntityRuntimeID == s.Self().RuntimeID &&
			p.EffectType == packet.EffectNightVision &&
			p.Operation == packet.MobEffectRemove
	case *packet.Respawn:
		// Effects are wiped on death, so put it back once the client has settled in.
		time.AfterFunc(time.Second, func() {
			if s.Store.Enabled(fullbrightName) {
				(&fullbright{}).apply(s)
			}
		})
	}
	return false
}
