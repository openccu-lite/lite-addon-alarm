package store

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// The folder of the tree and the files' ending.
const (
	AreasDir = "areas"
	ext      = ".yaml"
)

// Tree is the directory the areas' files live in. The files are the truth; nothing else is.
type Tree struct {
	Dir string
}

// Open makes the directory and its folder.
func Open(dir string) (*Tree, error) {
	for _, d := range []string{dir, filepath.Join(dir, AreasDir)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	return &Tree{Dir: dir}, nil
}

// AreaPath is an area's path inside the tree, with forward slashes (as git names it).
func AreaPath(key string) string { return AreasDir + "/" + key + ext }

// FileError is a file that was not taken: the area it holds does not exist for the engine
// until the file is put right; everything else is loaded.
type FileError struct {
	// Path is the file inside the tree.
	Path string
	Err  error
}

func (e FileError) Error() string { return e.Err.Error() }

// Load reads every area, in the order of the keys. A file the reader refuses is reported and
// left out, and so is one that does not fit beside the ones before it (a ninth area, an output
// another area has); the rest is the set.
func (t *Tree) Load() ([]*model.Area, []FileError, error) {
	keys, err := t.keys()
	if err != nil {
		return nil, nil, err
	}
	var areas []*model.Area
	var bad []FileError
	for _, k := range keys {
		p := AreaPath(k)
		data, err := os.ReadFile(filepath.Join(t.Dir, filepath.FromSlash(p)))
		if err != nil {
			bad = append(bad, FileError{Path: p, Err: err})
			continue
		}
		a, err := model.DecodeArea(p, k, data)
		if err != nil {
			bad = append(bad, FileError{Path: p, Err: err})
			continue
		}
		if err := model.CheckSet(append(areas[:len(areas):len(areas)], a)); err != nil {
			bad = append(bad, FileError{Path: p, Err: &model.Error{File: p, Msg: err.Error()}})
			continue
		}
		areas = append(areas, a)
	}
	return areas, bad, nil
}

// keys lists the keys of the folder's .yaml files, sorted; a file whose name cannot be a key is
// still listed, so the reader reports it.
func (t *Tree) keys() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(t.Dir, AreasDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ext) || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		out = append(out, strings.TrimSuffix(e.Name(), ext))
	}
	sort.Strings(out)
	return out, nil
}

// SaveArea writes an area's file and answers its path and whether the bytes changed. The area
// is held to what the reader holds a file to, and to the set of the other files.
func (t *Tree) SaveArea(a *model.Area) (string, bool, error) {
	a = a.Clone()
	if err := a.Check(); err != nil {
		return "", false, err
	}
	others, _, err := t.Load()
	if err != nil {
		return "", false, err
	}
	set := []*model.Area{a}
	for _, o := range others {
		if o.Key != a.Key {
			set = append(set, o)
		}
	}
	if err := model.CheckSet(set); err != nil {
		return "", false, err
	}
	path := AreaPath(a.Key)
	changed, err := t.write(path, model.EncodeArea(a))
	return path, changed, err
}

// DeleteArea removes an area's file; a file that is not there is no error.
func (t *Tree) DeleteArea(key string) (string, error) {
	if !model.ValidKey(key) {
		return "", fmt.Errorf("%q is not a key", key)
	}
	path := AreaPath(key)
	err := os.Remove(filepath.Join(t.Dir, filepath.FromSlash(path)))
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return path, err
}

// Read answers a file of the tree as it is.
func (t *Tree) Read(path string) ([]byte, error) {
	return os.ReadFile(filepath.Join(t.Dir, filepath.FromSlash(path)))
}

// write replaces a file atomically, unless it holds these bytes already.
func (t *Tree) write(path string, data []byte) (bool, error) {
	full := filepath.Join(t.Dir, filepath.FromSlash(path))
	if old, err := os.ReadFile(full); err == nil && bytes.Equal(old, data) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return false, err
	}
	return true, WriteFile(full, data, 0o644)
}
