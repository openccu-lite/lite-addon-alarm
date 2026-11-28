// Package store keeps the alarm system's files: the areas (areas/<key>.yaml below one directory,
// which is also a git working tree, package repo), and beside them each area's state in two
// generations and its log as a ring of lines.
package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

// FS is what the state files need of a file system. The daemon gives OS; the tests give one
// that forgets, at a power cut, what was not synced.
type FS interface {
	ReadFile(name string) ([]byte, error)
	// CreateTemp makes a new file in dir and answers it and its name.
	CreateTemp(dir string) (File, string, error)
	Rename(old, new string) error
	Link(old, new string) error
	Remove(name string) error
	// SyncDir makes the directory's entries - a rename, a link, a removal - durable.
	SyncDir(dir string) error
}

// File is a file being written.
type File interface {
	Write(b []byte) (int, error)
	Chmod(mode os.FileMode) error
	Sync() error
	Close() error
}

// OS is the system's file system.
type OS struct{}

// ReadFile is os.ReadFile.
func (OS) ReadFile(name string) ([]byte, error) { return os.ReadFile(name) }

// CreateTemp makes ".tmp-<digits>" in dir.
func (OS) CreateTemp(dir string) (File, string, error) {
	f, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return nil, "", err
	}
	return f, f.Name(), nil
}

// Rename is os.Rename.
func (OS) Rename(old, new string) error { return os.Rename(old, new) }

// Link is os.Link.
func (OS) Link(old, new string) error { return os.Link(old, new) }

// Remove is os.Remove.
func (OS) Remove(name string) error { return os.Remove(name) }

// SyncDir opens the directory and syncs it.
func (OS) SyncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	err = d.Sync()
	if cerr := d.Close(); err == nil {
		err = cerr
	}
	return err
}

// writeAtomic replaces a file atomically and durably: a temporary file beside it, written and
// synced, renamed over it, and the directory synced. A power cut at any point leaves the file
// as it was or as it is to be, never a part of it.
func writeAtomic(fsys FS, full string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(full)
	tmp, name, err := fsys.CreateTemp(dir)
	if err != nil {
		return err
	}
	fail := func(err error) error {
		tmp.Close()
		_ = fsys.Remove(name)
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(err)
	}
	if err := tmp.Chmod(mode); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		_ = fsys.Remove(name)
		return err
	}
	if err := fsys.Rename(name, full); err != nil {
		_ = fsys.Remove(name)
		return err
	}
	return fsys.SyncDir(dir)
}

// WriteFile replaces a file atomically and durably on the system's file system.
func WriteFile(full string, data []byte, mode os.FileMode) error {
	return writeAtomic(OS{}, full, data, mode)
}

// RemoveStale removes what a write that was cut off - a power cut between writing the
// temporary file and renaming it over the real one - left below root: the files WriteFile
// makes (".tmp-" and digits) in root and its folders, not below a ".git". Such a file is never
// the newest whole state of anything. It answers the files removed, relative to root; a root
// that is not there has none.
func RemoveStale(root string) ([]string, error) {
	var removed []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == root && errors.Is(err, fs.ErrNotExist) {
				return filepath.SkipAll
			}
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !staleName.MatchString(d.Name()) {
			return nil
		}
		if err := os.Remove(path); err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		removed = append(removed, filepath.ToSlash(rel))
		return nil
	})
	return removed, err
}

// staleName is the name os.CreateTemp gives a temporary file.
var staleName = regexp.MustCompile(`^\.tmp-[0-9]+$`)
