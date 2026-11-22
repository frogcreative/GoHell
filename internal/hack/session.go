package hack

import (
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

const hotbarSize = 9

// Self is a snapshot of what the proxy knows about the local player.
type Self struct {
	RuntimeID   uint64
	UniqueID    int64
	Eye         mgl32.Vec3
	Yaw, Pitch  float32
	Delta       mgl32.Vec3
	Tick        uint64
	Grounded    bool
	WasGrounded bool
	HotbarSlot  int32
	hotbar      [hotbarSize]protocol.ItemInstance
}

func (s Self) Held() protocol.ItemInstance {
	if s.HotbarSlot < 0 || int(s.HotbarSlot) >= hotbarSize {
		return protocol.ItemInstance{}
	}
	return s.hotbar[s.HotbarSlot]
}

// Session is the state of one player going through the proxy.
type Session struct {
	Client, Server *minecraft.Conn
	Store          *Store
	Log            *slog.Logger
	World          *World

	modules []Module
	byName  map[string]Module
	formReg formRegistry

	mu        sync.Mutex
	self      Self
	abilities *protocol.AbilityData

	sawCommands atomic.Bool

	// after is only touched by the client goroutine.
	after []func()
}

func NewSession(client, server *minecraft.Conn, store *Store, log *slog.Logger) *Session {
	gd := server.GameData()
	s := &Session{
		Client: client,
		Server: server,
		Store:  store,
		Log:    log,
		World:  NewWorld(),
		byName: map[string]Module{},
	}
	s.self.RuntimeID = gd.EntityRuntimeID
	s.self.UniqueID = gd.EntityUniqueID
	s.self.Eye = gd.PlayerPosition
	for _, c := range constructors {
		m := c()
		s.modules = append(s.modules, m)
		info := m.Info()
		s.byName[info.Name] = m
		for _, alias := range info.Aliases {
			s.byName[alias] = m
		}
	}
	time.AfterFunc(2*time.Second, func() { s.Tell("Loaded. Type §e/.gohell§r to open the menu.") })
	time.AfterFunc(5*time.Second, s.advertiseCommands)
	return s
}

func (s *Session) Self() Self {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.self
}

func (s *Session) ToClient(pk packet.Packet) {
	if err := s.Client.WritePacket(pk); err != nil {
		s.Log.Debug("write to client", "err", err)
	}
}

func (s *Session) ToServer(pk packet.Packet) {
	if err := s.Server.WritePacket(pk); err != nil {
		s.Log.Debug("write to server", "err", err)
	}
}

func (s *Session) Tell(format string, args ...any) {
	s.ToClient(&packet.Text{
		TextType: packet.TextTypeRaw,
		Message:  "§l§b[GoHell]§r " + fmt.Sprintf(format, args...),
	})
}

// After queues work that must reach the server after the packet currently being handled. Client hooks only.
func (s *Session) After(fn func()) {
	s.after = append(s.after, fn)
}

func (s *Session) Flush() {
	defer s.recoverPanic("flush", nil)
	fns := s.after
	s.after = nil
	for _, fn := range fns {
		fn()
	}
}

func (s *Session) Attack(target Entity, swing bool) {
	self := s.Self()
	s.ToServer(&packet.InventoryTransaction{
		TransactionData: &protocol.UseItemOnEntityTransactionData{
			TargetEntityRuntimeID: target.RuntimeID,
			ActionType:            protocol.UseItemOnEntityActionAttack,
			HotBarSlot:            self.HotbarSlot,
			HeldItem:              self.Held(),
			Position:              self.Eye,
		},
	})
	if swing {
		s.ToServer(&packet.Animate{
			ActionType:      packet.AnimateActionSwingArm,
			EntityRuntimeID: self.RuntimeID,
			SwingSource:     packet.AnimateSwingSourceAttack,
		})
	}
}

// HandleClient reports whether the packet should still be forwarded to the server.
func (s *Session) HandleClient(pk packet.Packet) (forward bool) {
	defer s.recoverPanic("client", &forward)

	switch p := pk.(type) {
	case *packet.CommandRequest:
		if s.handleCommandLine(p.CommandLine, false) {
			return false
		}
	case *packet.Text:
		if p.TextType == packet.TextTypeChat && s.handleCommandLine(p.Message, true) {
			return false
		}
	case *packet.ModalFormResponse:
		if s.handleFormResponse(p) {
			return false
		}
	case *packet.PlayerAuthInput:
		s.trackInput(p)
	case *packet.MobEquipment:
		s.trackEquipment(p)
	}

	for _, m := range s.modules {
		if h, ok := m.(ClientHook); ok && h.HandleClient(s, pk) {
			return false
		}
	}
	return true
}

// HandleServer reports whether the packet should still be forwarded to the client.
func (s *Session) HandleServer(pk packet.Packet) (forward bool) {
	defer s.recoverPanic("server", &forward)

	switch p := pk.(type) {
	case *packet.AddPlayer:
		s.World.AddPlayer(p)
	case *packet.AddActor:
		s.World.AddActor(p)
	case *packet.MovePlayer:
		s.World.MovePlayer(p)
	case *packet.MoveActorAbsolute:
		s.World.MoveAbsolute(p)
	case *packet.MoveActorDelta:
		s.World.MoveDelta(p)
	case *packet.RemoveActor:
		s.World.Remove(p.EntityUniqueID)
	case *packet.ChangeDimension:
		s.World.Clear()
	case *packet.MobEquipment:
		s.trackEquipment(p)
	case *packet.InventoryContent:
		s.trackInventoryContent(p)
	case *packet.InventorySlot:
		s.trackInventorySlot(p)
	case *packet.UpdateAbilities:
		s.rememberAbilities(p.AbilityData)
	case *packet.AvailableCommands:
		s.sawCommands.Store(true)
		s.patchCommands(p)
	}

	for _, m := range s.modules {
		if h, ok := m.(ServerHook); ok && h.HandleServer(s, pk) {
			return false
		}
	}
	return true
}

func (s *Session) recoverPanic(side string, forward *bool) {
	if r := recover(); r != nil {
		s.Log.Error("module panic", "side", side, "panic", r, "stack", string(debug.Stack()))
		if forward != nil {
			*forward = true
		}
	}
}

func (s *Session) trackInput(p *packet.PlayerAuthInput) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.self.Eye = p.Position
	s.self.Yaw, s.self.Pitch = p.Yaw, p.Pitch
	s.self.Delta = p.Delta
	s.self.Tick = p.Tick
	s.self.WasGrounded = s.self.Grounded
	s.self.Grounded = p.InputData.Load(packet.InputFlagVerticalCollision) && p.Delta.Y() <= 0.001
}

func (s *Session) trackEquipment(p *packet.MobEquipment) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.EntityRuntimeID != s.self.RuntimeID || int(p.HotBarSlot) >= hotbarSize {
		return
	}
	s.self.HotbarSlot = int32(p.HotBarSlot)
	s.self.hotbar[p.HotBarSlot] = p.NewItem
}

func (s *Session) trackInventoryContent(p *packet.InventoryContent) {
	if p.WindowID != protocol.WindowIDInventory || p.Container.ContainerID == protocol.ContainerInventory {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := 0; i < len(p.Content) && i < hotbarSize; i++ {
		s.self.hotbar[i] = p.Content[i]
	}
}

func (s *Session) trackInventorySlot(p *packet.InventorySlot) {
	if p.WindowID != protocol.WindowIDInventory || p.Slot >= hotbarSize {
		return
	}
	if c, ok := p.Container.Value(); ok && c.ContainerID == protocol.ContainerInventory {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.self.hotbar[p.Slot] = p.NewItem
}

// rememberAbilities keeps the server's own copy so Fly can restore it when switched off.
func (s *Session) rememberAbilities(ad protocol.AbilityData) {
	if ad.EntityUniqueID != s.self.UniqueID {
		return
	}
	clone := cloneAbilities(ad)
	s.mu.Lock()
	s.abilities = &clone
	s.mu.Unlock()
}

func (s *Session) baseAbilities() protocol.AbilityData {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.abilities != nil {
		return cloneAbilities(*s.abilities)
	}
	return protocol.AbilityData{
		EntityUniqueID: s.self.UniqueID,
		Layers: []protocol.AbilityLayer{{
			Type:      protocol.AbilityLayerTypeBase,
			Abilities: protocol.AbilityCount - 1,
			Values: protocol.AbilityBuild | protocol.AbilityMine | protocol.AbilityDoorsAndSwitches |
				protocol.AbilityOpenContainers | protocol.AbilityAttackPlayers | protocol.AbilityAttackMobs,
			FlySpeed:         protocol.AbilityBaseFlySpeed,
			VerticalFlySpeed: protocol.AbilityBaseVerticalFlySpeed,
			WalkSpeed:        protocol.AbilityBaseWalkSpeed,
		}},
	}
}

func cloneAbilities(ad protocol.AbilityData) protocol.AbilityData {
	ad.Layers = append([]protocol.AbilityLayer(nil), ad.Layers...)
	return ad
}
