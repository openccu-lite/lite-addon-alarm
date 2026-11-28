package store

import (
	"os"
	"path/filepath"
	"sync"
)

// LogMax is how many entries an area's log keeps.
const LogMax = 500

// States keeps each area's state (<key>.state, in two generations) and its log (<key>.log, a
// ring of LogMax lines) in one directory, outside the tree of the areas' files: the state is
// not part of the history. It is what the engine's Store is in the daemon.
type States struct {
	// FS is the file system for the state files; OS when nil.
	FS  FS
	Dir string

	mu    sync.Mutex
	rings map[string]*Ring
}

// OpenStates makes the directory (0700: the state is nobody else's) and removes what a write
// that was cut off left in it.
func OpenStates(dir string) (*States, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if _, err := RemoveStale(dir); err != nil {
		return nil, err
	}
	return &States{Dir: dir}, nil
}

func (s *States) file(key string) StateFile {
	return StateFile{FS: s.FS, Path: filepath.Join(s.Dir, key+".state")}
}

// LoadState answers the newest generation of an area's state that valid takes.
func (s *States) LoadState(key string, valid func([]byte) bool) ([]byte, bool) {
	data, _, damaged := s.file(key).Load(valid)
	return data, damaged
}

// SaveState writes an area's state and keeps the one before.
func (s *States) SaveState(key string, data []byte) error { return s.file(key).Save(data) }

// RemoveState removes both generations of an area's state.
func (s *States) RemoveState(key string) error { return s.file(key).Remove() }

func (s *States) ring(key string) (*Ring, error) {
	if r := s.rings[key]; r != nil {
		return r, nil
	}
	r := &Ring{Path: filepath.Join(s.Dir, key+".log"), Max: LogMax}
	if _, err := r.Load(); err != nil {
		return nil, err
	}
	if s.rings == nil {
		s.rings = map[string]*Ring{}
	}
	s.rings[key] = r
	return r, nil
}

// AppendLog adds lines to an area's log.
func (s *States) AppendLog(key string, lines [][]byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.ring(key)
	if err != nil {
		return err
	}
	return r.Append(lines)
}

// LoadLog answers the lines an area's log keeps, oldest first.
func (s *States) LoadLog(key string) ([][]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return (&Ring{Path: filepath.Join(s.Dir, key+".log"), Max: LogMax}).Load()
}
