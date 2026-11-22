package hack

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

const (
	// Player positions on the wire are eye level, everything else is tracked at the feet.
	eyeHeight  = 1.62001
	halfWidth  = 0.3
	bodyHeight = 1.8
)

type Entity struct {
	RuntimeID uint64
	Name      string
	Type      string
	Player    bool
	Pos       mgl32.Vec3
}

func (e Entity) Center() mgl32.Vec3 {
	return e.Pos.Add(mgl32.Vec3{0, bodyHeight / 2, 0})
}

func (e Entity) bounds(expand float32) (lo, hi mgl32.Vec3) {
	r := float32(halfWidth) + expand
	lo = mgl32.Vec3{e.Pos[0] - r, e.Pos[1] - expand, e.Pos[2] - r}
	hi = mgl32.Vec3{e.Pos[0] + r, e.Pos[1] + bodyHeight + expand, e.Pos[2] + r}
	return lo, hi
}

type Target struct {
	Entity
	Dist float32
}

// World tracks the entities the server has told the client about. All hitboxes use the player size.
type World struct {
	mu       sync.RWMutex
	entities map[uint64]*Entity
	unique   map[int64]uint64
}

func NewWorld() *World {
	return &World{entities: map[uint64]*Entity{}, unique: map[int64]uint64{}}
}

func (w *World) AddPlayer(pk *packet.AddPlayer) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.entities[pk.EntityRuntimeID] = &Entity{
		RuntimeID: pk.EntityRuntimeID,
		Name:      pk.Username,
		Type:      "player",
		Player:    true,
		Pos:       pk.Position.Sub(mgl32.Vec3{0, eyeHeight, 0}),
	}
}

func (w *World) AddActor(pk *packet.AddActor) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.entities[pk.EntityRuntimeID] = &Entity{RuntimeID: pk.EntityRuntimeID, Type: pk.EntityType, Pos: pk.Position}
	w.unique[pk.EntityUniqueID] = pk.EntityRuntimeID
}

func (w *World) MovePlayer(pk *packet.MovePlayer) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if e := w.entities[pk.EntityRuntimeID]; e != nil {
		e.Pos = pk.Position.Sub(mgl32.Vec3{0, eyeHeight, 0})
	}
}

func (w *World) MoveAbsolute(pk *packet.MoveActorAbsolute) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if e := w.entities[pk.EntityRuntimeID]; e != nil {
		e.Pos = pk.Position
	}
}

func (w *World) MoveDelta(pk *packet.MoveActorDelta) {
	w.mu.Lock()
	defer w.mu.Unlock()
	e := w.entities[pk.EntityRuntimeID]
	if e == nil {
		return
	}
	if v, ok := pk.PositionX.Value(); ok {
		e.Pos[0] = v
	}
	if v, ok := pk.PositionY.Value(); ok {
		e.Pos[1] = v
	}
	if v, ok := pk.PositionZ.Value(); ok {
		e.Pos[2] = v
	}
}

// Remove takes a unique ID. Players are never announced with one, so it falls back to the runtime ID.
func (w *World) Remove(unique int64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	id, ok := w.unique[unique]
	if !ok {
		id = uint64(unique)
	}
	delete(w.entities, id)
	delete(w.unique, unique)
}

func (w *World) Clear() {
	w.mu.Lock()
	defer w.mu.Unlock()
	clear(w.entities)
	clear(w.unique)
}

// Nearby returns targets sorted by the distance from origin to their hitbox.
func (w *World) Nearby(origin mgl32.Vec3, maxDist float32, f Filter) []Target {
	w.mu.RLock()
	defer w.mu.RUnlock()
	var out []Target
	for _, e := range w.entities {
		if !f.allows(*e) {
			continue
		}
		lo, hi := e.bounds(0)
		if d := distanceToBox(origin, lo, hi); d <= maxDist {
			out = append(out, Target{Entity: *e, Dist: d})
		}
	}
	slices.SortFunc(out, func(a, b Target) int { return cmp.Compare(a.Dist, b.Dist) })
	return out
}

// Cast returns the first entity hit by the ray within maxDist.
func (w *World) Cast(origin, dir mgl32.Vec3, maxDist, expand float32, f Filter) (Entity, bool) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	var best Entity
	bestT := float32(math.MaxFloat32)
	found := false
	for _, e := range w.entities {
		if !f.allows(*e) {
			continue
		}
		lo, hi := e.bounds(expand)
		if t, ok := rayBox(origin, dir, lo, hi); ok && t <= maxDist && t < bestT {
			best, bestT, found = *e, t, true
		}
	}
	return best, found
}

type Filter struct {
	Players bool
	Mobs    bool
	Ignore  map[string]struct{}
}

// Projectiles and static entities that cannot be attacked in any useful way.
var nonLiving = []string{
	"armor_stand", "arrow", "boat", "minecart", "snowball", "egg", "ender_pearl", "fireball",
	"fishing_hook", "tnt", "falling_block", "lightning", "xp_", "item", "painting", "npc",
	"thrown", "splash", "area_effect_cloud", "firework", "eye_of_ender", "wither_skull",
	"shulker_bullet", "llama_spit", "trident", "leash_knot", "evocation_fang",
}

func (f Filter) allows(e Entity) bool {
	if e.Player {
		if !f.Players {
			return false
		}
		_, skip := f.Ignore[strings.ToLower(e.Name)]
		return !skip
	}
	if !f.Mobs {
		return false
	}
	for _, frag := range nonLiving {
		if strings.Contains(e.Type, frag) {
			return false
		}
	}
	return true
}
