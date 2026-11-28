package store

import (
	"errors"
	"io/fs"
	"path/filepath"
)

// StateFile is a file kept in two generations: a write keeps the file before it as <path>.1,
// so a file torn by a power cut or damaged on the card leaves the one before.
type StateFile struct {
	// FS is the file system; OS when nil.
	FS   FS
	Path string
}

func (s StateFile) fs() FS {
	if s.FS == nil {
		return OS{}
	}
	return s.FS
}

// Save replaces the file atomically and durably and keeps the one before.
func (s StateFile) Save(data []byte) error {
	fsys := s.fs()
	if _, err := fsys.ReadFile(s.Path); err == nil {
		// a link, not a rename: the current file stays in place until the new one is over it
		if err := fsys.Remove(s.Path + ".1"); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := fsys.Link(s.Path, s.Path+".1"); err != nil {
			return err
		}
	}
	return writeAtomic(fsys, s.Path, data, 0o600)
}

// Load answers the newest generation that ok takes (ok is the caller's check that the bytes
// are a state), and which one it was: 0 the file, 1 the one before; -1 with nil bytes when there
// is none - a first start, or both are damaged (damaged then says so).
func (s StateFile) Load(ok func([]byte) bool) (data []byte, generation int, damaged bool) {
	for gen, p := range []string{s.Path, s.Path + ".1"} {
		b, err := s.fs().ReadFile(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil || !ok(b) {
			damaged = true
			continue
		}
		return b, gen, damaged
	}
	return nil, -1, damaged
}

// Remove removes both generations.
func (s StateFile) Remove() error {
	fsys := s.fs()
	var first error
	for _, p := range []string{s.Path, s.Path + ".1"} {
		if err := fsys.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) && first == nil {
			first = err
		}
	}
	if err := fsys.SyncDir(filepath.Dir(s.Path)); err != nil && first == nil {
		first = err
	}
	return first
}
