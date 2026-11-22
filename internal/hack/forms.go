package hack

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// GoHell forms use a reserved ID range so their responses are never mistaken for the server's forms.
const (
	formIDBase     uint32 = 0x474F4800
	formIDSpan     uint32 = 0x10000
	formRetryLimit        = 5
	// The client refuses forms while the chat screen is still closing.
	formShowDelay  = 350 * time.Millisecond
	formRetryDelay = 700 * time.Millisecond
)

type formEntry struct {
	data    []byte
	done    func(FormResult)
	retries int
}

type formRegistry struct {
	mu   sync.Mutex
	next uint32
	open map[uint32]*formEntry
}

type FormResult struct {
	Closed bool
	Raw    []byte
}

func (r FormResult) Index() (int, bool) {
	if r.Closed {
		return 0, false
	}
	var v *int
	if err := json.Unmarshal(r.Raw, &v); err != nil || v == nil {
		return 0, false
	}
	return *v, true
}

func (s *Session) openForm(data []byte, done func(FormResult)) {
	s.formReg.mu.Lock()
	if s.formReg.open == nil {
		s.formReg.open = map[uint32]*formEntry{}
	}
	id := formIDBase + s.formReg.next%formIDSpan
	s.formReg.next++
	s.formReg.open[id] = &formEntry{data: data, done: done}
	s.formReg.mu.Unlock()
	s.sendFormLater(id, formShowDelay)
}

func (s *Session) sendFormLater(id uint32, delay time.Duration) {
	time.AfterFunc(delay, func() {
		s.formReg.mu.Lock()
		e := s.formReg.open[id]
		s.formReg.mu.Unlock()
		if e != nil {
			s.ToClient(&packet.ModalFormRequest{FormID: id, FormData: e.data})
		}
	})
}

// handleFormResponse reports whether the response belonged to a GoHell form.
func (s *Session) handleFormResponse(p *packet.ModalFormResponse) bool {
	if p.FormID < formIDBase || p.FormID >= formIDBase+formIDSpan {
		return false
	}
	s.formReg.mu.Lock()
	e := s.formReg.open[p.FormID]
	if e == nil {
		s.formReg.mu.Unlock()
		return true
	}
	reason, cancelled := p.CancelReason.Value()
	if cancelled && reason == packet.ModalFormCancelReasonUserBusy && e.retries < formRetryLimit {
		e.retries++
		s.formReg.mu.Unlock()
		s.sendFormLater(p.FormID, formRetryDelay)
		return true
	}
	delete(s.formReg.open, p.FormID)
	s.formReg.mu.Unlock()

	if cancelled {
		e.done(FormResult{Closed: true})
		return true
	}
	raw, _ := p.ResponseData.Value()
	e.done(FormResult{Raw: raw})
	return true
}

func (s *Session) openMenu() {
	buttons := make([]map[string]any, 0, len(s.modules))
	for _, m := range s.modules {
		info := m.Info()
		buttons = append(buttons, map[string]any{
			"text": fmt.Sprintf("%s  %s", info.Title, stateLabel(s.Store.Enabled(info.Name))),
		})
	}
	data, err := json.Marshal(map[string]any{
		"type":    "form",
		"title":   "§l§bGoHell",
		"content": "Pick a module to change its settings.",
		"buttons": buttons,
	})
	if err != nil {
		s.Log.Error("build menu form", "err", err)
		return
	}
	s.openForm(data, func(r FormResult) {
		if i, ok := r.Index(); ok && i >= 0 && i < len(s.modules) {
			s.openSettings(s.modules[i])
		}
	})
}

func (s *Session) openSettings(m Module) {
	info := m.Info()
	content := []map[string]any{
		{"type": "label", "text": "§7" + info.Description},
		{"type": "toggle", "text": "Enabled", "default": s.Store.Enabled(info.Name)},
	}
	for _, f := range info.Fields {
		content = append(content, s.fieldJSON(info.Name, f))
	}
	data, err := json.Marshal(map[string]any{
		"type":    "custom_form",
		"title":   info.Title,
		"content": content,
	})
	if err != nil {
		s.Log.Error("build settings form", "module", info.Name, "err", err)
		return
	}
	s.openForm(data, func(r FormResult) { s.applySettings(m, r) })
}

func (s *Session) fieldJSON(module string, f Field) map[string]any {
	switch f.Kind {
	case KindToggle:
		return map[string]any{"type": "toggle", "text": f.Label, "default": s.Store.Bool(module, f.Key)}
	case KindSlider:
		return map[string]any{
			"type": "slider", "text": f.Label,
			"min": f.Min, "max": f.Max, "step": f.Step,
			"default": s.Store.Float(module, f.Key),
		}
	case KindDropdown:
		return map[string]any{
			"type": "dropdown", "text": f.Label,
			"options": f.Options, "default": s.Store.Int(module, f.Key),
		}
	default:
		return map[string]any{
			"type": "input", "text": f.Label,
			"placeholder": f.Label, "default": s.Store.String(module, f.Key),
		}
	}
}

// applySettings reads the response array: index 0 is the description label, index 1 the enable toggle, then one entry per field.
func (s *Session) applySettings(m Module, res FormResult) {
	if res.Closed {
		return
	}
	var raw []json.RawMessage
	if err := json.Unmarshal(res.Raw, &raw); err != nil || len(raw) < 2 {
		s.Tell("§cCould not read the form response.")
		return
	}
	info := m.Info()
	var enabled bool
	if err := json.Unmarshal(raw[1], &enabled); err != nil {
		s.Tell("§cCould not read the form response.")
		return
	}
	values := make(map[string]any, len(info.Fields))
	for i, f := range info.Fields {
		if i+2 >= len(raw) {
			break
		}
		v, err := decodeField(f, raw[i+2])
		if err != nil {
			s.Tell("§cInvalid value for %s", f.Label)
			return
		}
		values[f.Key] = v
	}
	if err := s.Store.Update(info.Name, values); err != nil {
		s.Tell("§c%v", err)
		return
	}
	s.Store.SetEnabled(info.Name, enabled)
	if c, ok := m.(Changer); ok {
		c.Changed(s)
	}
	s.Tell("%s saved, now %s", info.Title, stateLabel(enabled))
}

func decodeField(f Field, raw json.RawMessage) (any, error) {
	switch f.Kind {
	case KindToggle:
		var v bool
		err := json.Unmarshal(raw, &v)
		return v, err
	case KindSlider:
		var v float64
		err := json.Unmarshal(raw, &v)
		return v, err
	case KindDropdown:
		var v int
		err := json.Unmarshal(raw, &v)
		return v, err
	default:
		var v string
		err := json.Unmarshal(raw, &v)
		return v, err
	}
}
