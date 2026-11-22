package hack

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
)

type Kind int

const (
	KindToggle Kind = iota
	KindSlider
	KindDropdown
	KindInput
)

// Field describes one setting. The same description drives the in-game form, the /.<module> set command and the saved file.
type Field struct {
	Key            string
	Label          string
	Kind           Kind
	Min, Max, Step float64
	Options        []string
	Default        any
}

type Info struct {
	Name        string
	Title       string
	Description string
	Aliases     []string
	Fields      []Field
}

type moduleState struct {
	// Enabled is deliberately not saved, so every launch starts with all cheats off.
	Enabled bool           `json:"-"`
	Values  map[string]any `json:"values"`
}

type Store struct {
	mu    sync.RWMutex
	path  string
	infos map[string]Info
	state map[string]*moduleState
}

func NewStore(path string, infos []Info) (*Store, error) {
	st := &Store{path: path, infos: map[string]Info{}, state: map[string]*moduleState{}}
	for _, info := range infos {
		st.infos[info.Name] = info
		ms := &moduleState{Values: map[string]any{}}
		for _, f := range info.Fields {
			ms.Values[f.Key] = f.Default
		}
		st.state[info.Name] = ms
	}

	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return st, st.save()
	}
	if err != nil {
		return nil, err
	}
	var saved map[string]*moduleState
	if err := json.Unmarshal(raw, &saved); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	for name, ss := range saved {
		cur, ok := st.state[name]
		if !ok || ss == nil {
			continue
		}
		for _, f := range st.infos[name].Fields {
			if v, ok := ss.Values[f.Key]; ok {
				if c, ok := coerce(f, v); ok {
					cur.Values[f.Key] = c
				}
			}
		}
	}
	return st, nil
}

func (s *Store) Info(name string) (Info, bool) {
	info, ok := s.infos[name]
	return info, ok
}

func (s *Store) Enabled(name string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ms := s.state[name]
	return ms != nil && ms.Enabled
}

func (s *Store) SetEnabled(name string, on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ms := s.state[name]; ms != nil {
		ms.Enabled = on
	}
}

func (s *Store) Bool(name, key string) bool {
	v, _ := s.value(name, key).(bool)
	return v
}

func (s *Store) Float(name, key string) float64 {
	f, _ := toFloat(s.value(name, key))
	return f
}

// Int reads a slider or a dropdown index.
func (s *Store) Int(name, key string) int {
	return int(math.Round(s.Float(name, key)))
}

func (s *Store) String(name, key string) string {
	v, _ := s.value(name, key).(string)
	return v
}

func (s *Store) value(name, key string) any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ms := s.state[name]
	if ms == nil {
		return nil
	}
	return ms.Values[key]
}

// Update validates every value first, so a bad entry leaves the module untouched.
func (s *Store) Update(name string, values map[string]any) error {
	info, ok := s.infos[name]
	if !ok {
		return fmt.Errorf("unknown module %q", name)
	}
	clean := make(map[string]any, len(values))
	for key, v := range values {
		f, ok := findField(info, key)
		if !ok {
			return fmt.Errorf("unknown setting %q", key)
		}
		c, ok := coerce(f, v)
		if !ok {
			return fmt.Errorf("invalid value for %q", f.Label)
		}
		clean[f.Key] = c
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, v := range clean {
		s.state[name].Values[key] = v
	}
	return s.save()
}

// save expects the caller to hold the lock.
func (s *Store) save() error {
	raw, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func findField(info Info, key string) (Field, bool) {
	for _, f := range info.Fields {
		if strings.EqualFold(f.Key, key) {
			return f, true
		}
	}
	return Field{}, false
}

func coerce(f Field, v any) (any, bool) {
	switch f.Kind {
	case KindToggle:
		b, ok := v.(bool)
		return b, ok
	case KindSlider:
		x, ok := toFloat(v)
		if !ok || math.IsNaN(x) || math.IsInf(x, 0) {
			return nil, false
		}
		x = math.Max(f.Min, math.Min(f.Max, x))
		if f.Step > 0 {
			x = f.Min + math.Round((x-f.Min)/f.Step)*f.Step
		}
		x = math.Max(f.Min, math.Min(f.Max, x))
		return math.Round(x*1000) / 1000, true
	case KindDropdown:
		x, ok := toFloat(v)
		i := int(x)
		if !ok || i < 0 || i >= len(f.Options) {
			return nil, false
		}
		return i, true
	case KindInput:
		str, ok := v.(string)
		return strings.TrimSpace(str), ok
	}
	return nil, false
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	}
	return 0, false
}
