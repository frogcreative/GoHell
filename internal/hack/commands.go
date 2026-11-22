package hack

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

var actions = []string{"on", "off", "toggle", "settings"}

var builtinCommands = []string{"gohell", "menu", "help", "list", "modules"}

// handleCommandLine reports whether the line was a GoHell command and must not reach the server.
// Plain chat is only treated as a command when it starts with "." and names a real module.
func (s *Session) handleCommandLine(line string, viaChat bool) bool {
	text := strings.TrimSpace(line)
	slash := strings.HasPrefix(text, "/")
	text = strings.TrimPrefix(text, "/")
	if !strings.HasPrefix(text, ".") {
		return false
	}
	fields := strings.Fields(text[1:])
	if len(fields) == 0 {
		return false
	}
	name := strings.ToLower(fields[0])
	if s.runCommand(name, fields[1:]) {
		return true
	}
	if viaChat && !slash {
		return false
	}
	s.Tell("Unknown command §e.%s§r. Try §e/.help§r.", name)
	return true
}

func (s *Session) runCommand(name string, args []string) bool {
	switch name {
	case "gohell", "menu":
		s.openMenu()
		return true
	case "help":
		s.sendHelp()
		return true
	case "list", "modules":
		s.sendList()
		return true
	}

	m, ok := s.byName[name]
	if !ok {
		return false
	}
	info := m.Info()
	if len(args) == 0 {
		s.openSettings(m)
		return true
	}
	switch strings.ToLower(args[0]) {
	case "on":
		s.setEnabled(m, true)
	case "off":
		s.setEnabled(m, false)
	case "toggle":
		s.setEnabled(m, !s.Store.Enabled(info.Name))
	case "settings", "ui":
		s.openSettings(m)
	case "status":
		s.Tell("%s is %s", info.Title, stateLabel(s.Store.Enabled(info.Name)))
	case "set":
		s.setValue(m, args[1:])
	default:
		s.Tell("Usage: §e/.%s <on|off|toggle|settings|status|set>§r", info.Name)
	}
	return true
}

func (s *Session) setEnabled(m Module, on bool) {
	info := m.Info()
	s.Store.SetEnabled(info.Name, on)
	if c, ok := m.(Changer); ok {
		c.Changed(s)
	}
	s.Tell("%s %s", info.Title, stateLabel(on))
}

func (s *Session) setValue(m Module, args []string) {
	info := m.Info()
	if len(args) < 2 {
		keys := make([]string, 0, len(info.Fields))
		for _, f := range info.Fields {
			keys = append(keys, f.Key)
		}
		s.Tell("Usage: §e/.%s set <setting> <value>§r. Settings: %s", info.Name, strings.Join(keys, ", "))
		return
	}
	f, ok := findField(info, args[0])
	if !ok {
		s.Tell("§c%s has no setting called %q", info.Title, args[0])
		return
	}
	val, err := parseValue(f, strings.Join(args[1:], " "))
	if err != nil {
		s.Tell("§c%v", err)
		return
	}
	if err := s.Store.Update(info.Name, map[string]any{f.Key: val}); err != nil {
		s.Tell("§c%v", err)
		return
	}
	if c, ok := m.(Changer); ok {
		c.Changed(s)
	}
	s.Tell("%s: %s updated", info.Title, f.Label)
}

func parseValue(f Field, raw string) (any, error) {
	switch f.Kind {
	case KindToggle:
		switch strings.ToLower(raw) {
		case "on", "true", "yes", "1":
			return true, nil
		case "off", "false", "no", "0":
			return false, nil
		}
		return nil, fmt.Errorf("%s expects on or off", f.Key)
	case KindSlider:
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return nil, fmt.Errorf("%s expects a number between %g and %g", f.Key, f.Min, f.Max)
		}
		return v, nil
	case KindDropdown:
		for i, opt := range f.Options {
			if strings.EqualFold(opt, raw) {
				return i, nil
			}
		}
		if i, err := strconv.Atoi(raw); err == nil {
			return i, nil
		}
		return nil, fmt.Errorf("%s expects one of: %s", f.Key, strings.Join(f.Options, ", "))
	default:
		return raw, nil
	}
}

func stateLabel(on bool) string {
	if on {
		return "§aON"
	}
	return "§cOFF"
}

func (s *Session) sendHelp() {
	s.Tell("Open the menu with §e/.gohell§r. Modules take §e/.<module> <on|off|toggle|settings>§r.")
	s.Tell("Tune values with §e/.<module> set <setting> <value>§r. §e/.list§r shows module states.")
	s.Tell("Typing §e.<module> on§r in chat works too.")
}

func (s *Session) sendList() {
	for _, m := range s.modules {
		info := m.Info()
		s.Tell("§e.%s§r %s §7%s", info.Name, stateLabel(s.Store.Enabled(info.Name)), info.Description)
	}
}

// patchCommands adds GoHell's commands to the list the client uses for syntax checks and autocomplete.
func (s *Session) patchCommands(p *packet.AvailableCommands) {
	indices := make([]uint32, 0, len(actions))
	for _, a := range actions {
		p.EnumValues = append(p.EnumValues, a)
		indices = append(indices, uint32(len(p.EnumValues)-1))
	}
	p.Enums = append(p.Enums, protocol.CommandEnum{Type: "gohellAction", ValueIndices: indices})
	enumRef := uint32(len(p.Enums) - 1)

	for _, m := range s.modules {
		info := m.Info()
		for _, name := range append([]string{info.Name}, info.Aliases...) {
			p.Commands = append(p.Commands, protocol.Command{
				Name:            "." + name,
				Description:     info.Description,
				PermissionLevel: protocol.CommandPermissionLevelAny,
				AliasesOffset:   math.MaxUint32,
				Overloads: []protocol.CommandOverload{{
					Parameters: []protocol.CommandParameter{{
						Name:     "action",
						Type:     protocol.CommandArgValid | protocol.CommandArgEnum | enumRef,
						Optional: true,
					}},
				}},
			})
		}
	}
	for _, name := range builtinCommands {
		p.Commands = append(p.Commands, protocol.Command{
			Name:            "." + name,
			Description:     "GoHell",
			PermissionLevel: protocol.CommandPermissionLevelAny,
			AliasesOffset:   math.MaxUint32,
			Overloads:       []protocol.CommandOverload{{}},
		})
	}
}

// advertiseCommands covers servers that never send a command list, which would leave /.killaura rejected by the client.
func (s *Session) advertiseCommands() {
	if s.sawCommands.Load() {
		return
	}
	pk := &packet.AvailableCommands{}
	s.patchCommands(pk)
	s.ToClient(pk)
}
