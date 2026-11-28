package harness

import (
	"sync"
)

// MemStore is the engine's store in memory, in two generations like the files, and able to
// lose writes the way a power cut does.
type MemStore struct {
	mu     sync.Mutex
	states map[string][2][]byte
	logs   map[string][][]byte

	// FailState and FailLog make the next writes fail with the error.
	FailState error
	FailLog   error
	// DropState makes the next writes of the state report success and keep nothing: the
	// write a power cut took.
	DropState bool
	// Saves counts the states written.
	Saves int
}

// NewMemStore makes an empty store.
func NewMemStore() *MemStore {
	return &MemStore{states: map[string][2][]byte{}, logs: map[string][][]byte{}}
}

// LoadState answers the newest generation valid takes.
func (s *MemStore) LoadState(key string, valid func([]byte) bool) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	damaged := false
	for _, b := range s.states[key] {
		if b == nil {
			continue
		}
		if !valid(b) {
			damaged = true
			continue
		}
		return append([]byte(nil), b...), damaged
	}
	return nil, damaged
}

// SaveState keeps a state and the one before it.
func (s *MemStore) SaveState(key string, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.FailState != nil {
		return s.FailState
	}
	s.Saves++
	if s.DropState {
		return nil
	}
	g := s.states[key]
	s.states[key] = [2][]byte{append([]byte(nil), data...), g[0]}
	return nil
}

// RemoveState forgets an area's state.
func (s *MemStore) RemoveState(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.FailState != nil {
		return s.FailState
	}
	delete(s.states, key)
	return nil
}

// AppendLog adds lines to an area's log.
func (s *MemStore) AppendLog(key string, lines [][]byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.FailLog != nil {
		return s.FailLog
	}
	for _, l := range lines {
		s.logs[key] = append(s.logs[key], append([]byte(nil), l...))
	}
	return nil
}

// LoadLog answers an area's log.
func (s *MemStore) LoadLog(key string) ([][]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.FailLog != nil {
		return nil, s.FailLog
	}
	return append([][]byte(nil), s.logs[key]...), nil
}

// State answers the generations kept for an area: the newest first.
func (s *MemStore) State(key string) [2][]byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.states[key]
}

// SetState puts bytes in place of an area's newest state: a file damaged on the card.
func (s *MemStore) SetState(key string, generation int, data []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.states[key]
	g[generation] = data
	s.states[key] = g
}
