package options

import (
	"encoding/json"
	"os"
)

// Set changes a single switch. Never overwrite another writer's update.
// A disabled parent must stay disabled even if one of its entries is enabled.
func (s *Store) Set(key string, enabled bool) error {
	if s == nil {
		return os.ErrInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c, e := s.loadLocked()
	if e != nil {
		return e
	}
	var field *bool
	switch key {
	case "guest":
		field = &c.Guest.Enabled
	case "night":
		field = &c.Night.Enabled
	case "speech":
		field = &c.Speech.Enabled
	case "greeting":
		field = &c.Greeting.Enabled
	case "pronunciation":
		field = &c.Pronunciation.Enabled
	case "macros":
		field = &c.Macros.Enabled
	default:
		return os.ErrInvalid
	}
	if *field == enabled {
		return nil
	}
	*field = enabled
	b, e := json.MarshalIndent(c, "", "  ")
	if e != nil {
		return e
	}
	b = append(b, '\n')
	if e = save(s.dir, b, s.scope, s.good); e != nil {
		return e
	}
	s.good, s.last = b, c
	return nil
}
