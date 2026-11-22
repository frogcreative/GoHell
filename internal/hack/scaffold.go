package hack

import (
	"github.com/go-gl/mathgl/mgl32"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

const (
	scaffoldName = "scaffold"
	// Blocks further than this from the last support are assumed to be a teleport, not a walk.
	maxChain = 4

	faceNorth int32 = 2
	faceSouth int32 = 3
	faceWest  int32 = 4
	faceEast  int32 = 5
)

type placement struct {
	against protocol.BlockPos
	target  protocol.BlockPos
	face    int32
}

// scaffold has no view of the world, so it assumes the block under the feet is solid whenever the
// client reports a floor collision and builds outwards from there.
type scaffold struct {
	support    protocol.BlockPos
	hasSupport bool
	queue      []placement
	cooldown   int
}

func newScaffold() Module { return &scaffold{} }

func (*scaffold) Info() Info {
	return Info{
		Name:        scaffoldName,
		Title:       "Scaffold",
		Description: "Places the held block under you while you walk. Hold a block.",
		Aliases:     []string{"scaffolding", "scafold"},
		Fields: []Field{
			{Key: "delay", Label: "Delay between blocks (ticks)", Kind: KindSlider, Min: 0, Max: 10, Step: 1, Default: 0.0},
			{Key: "swing", Label: "Swing arm", Kind: KindToggle, Default: true},
		},
	}
}

func (sc *scaffold) Changed(*Session) {
	sc.queue = nil
	sc.hasSupport = false
}

func (sc *scaffold) HandleClient(s *Session, pk packet.Packet) bool {
	in, ok := pk.(*packet.PlayerAuthInput)
	if !ok || !s.Store.Enabled(scaffoldName) {
		return false
	}
	self := s.Self()
	held := self.Held()
	if held.Stack.Count == 0 || held.Stack.BlockRuntimeID == 0 {
		sc.queue = nil
		return false
	}

	feet := in.Position.Sub(mgl32.Vec3{0, eyeHeight, 0})
	under := protocol.BlockPos{blockFloor(feet[0]), blockFloor(feet[1] - 1 + 0.001), blockFloor(feet[2])}
	if self.Grounded {
		sc.support, sc.hasSupport, sc.queue = under, true, nil
		return false
	}
	if !sc.hasSupport {
		return false
	}
	if len(sc.queue) == 0 && under != sc.support {
		sc.queue = planPlacements(sc.support, under)
	}
	if sc.cooldown > 0 {
		sc.cooldown--
		return false
	}
	if len(sc.queue) == 0 {
		return false
	}
	// A vanilla interaction in the same tick wins; the placement waits one tick.
	if _, busy := in.ItemInteractionData.Value(); busy {
		return false
	}

	step := sc.queue[0]
	sc.queue = sc.queue[1:]
	sc.support = step.target
	sc.cooldown = s.Store.Int(scaffoldName, "delay")

	in.InputData.Set(packet.InputFlagPerformItemInteraction)
	in.ItemInteractionData = protocol.Option(protocol.UseItemTransactionData{
		ActionType:       protocol.UseItemActionClickBlock,
		TriggerType:      protocol.TriggerTypePlayerInput,
		BlockPosition:    step.against,
		BlockFace:        step.face,
		HotBarSlot:       self.HotbarSlot,
		HeldItem:         held,
		Position:         in.Position,
		ClickedPosition:  clickOffset(step.face),
		BlockRuntimeID:   uint32(held.Stack.BlockRuntimeID),
		ClientPrediction: protocol.ClientPredictionSuccess,
	})
	if s.Store.Bool(scaffoldName, "swing") {
		s.After(func() {
			s.ToServer(&packet.Animate{
				ActionType:      packet.AnimateActionSwingArm,
				EntityRuntimeID: self.RuntimeID,
				SwingSource:     packet.AnimateSwingSourceBuild,
			})
		})
	}
	return false
}

// planPlacements walks from one block to another along X and then Z, one placement per block.
func planPlacements(from, to protocol.BlockPos) []placement {
	dx, dy, dz := to[0]-from[0], to[1]-from[1], to[2]-from[2]
	if dy != 0 || abs32i(dx)+abs32i(dz) > maxChain {
		return nil
	}
	var out []placement
	cur := from
	for cur[0] != to[0] {
		step := sign32(dx)
		next := protocol.BlockPos{cur[0] + step, cur[1], cur[2]}
		out = append(out, placement{against: cur, target: next, face: faceFor(step, 0)})
		cur = next
	}
	for cur[2] != to[2] {
		step := sign32(dz)
		next := protocol.BlockPos{cur[0], cur[1], cur[2] + step}
		out = append(out, placement{against: cur, target: next, face: faceFor(0, step)})
		cur = next
	}
	return out
}

func faceFor(dx, dz int32) int32 {
	switch {
	case dx > 0:
		return faceEast
	case dx < 0:
		return faceWest
	case dz > 0:
		return faceSouth
	default:
		return faceNorth
	}
}

// clickOffset is the hit point inside the supporting block, on the face being clicked.
func clickOffset(face int32) mgl32.Vec3 {
	switch face {
	case faceEast:
		return mgl32.Vec3{1, 0.5, 0.5}
	case faceWest:
		return mgl32.Vec3{0, 0.5, 0.5}
	case faceSouth:
		return mgl32.Vec3{0.5, 0.5, 1}
	default:
		return mgl32.Vec3{0.5, 0.5, 0}
	}
}

func abs32i(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

func sign32(v int32) int32 {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}
