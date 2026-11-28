package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// cutFS is a file system that forgets at a power cut what was not synced, the way a journalling
// file system does: a file's bytes are durable from its Sync on, a directory's entries (a new
// file, a rename, a link, a removal) from the directory's Sync on - and before that, any number
// of the entry changes since the last sync may have reached the disk, in their order, but not
// a later one without the earlier ones.
type cutFS struct {
	// inodes hold the bytes as written and as synced
	inodes map[int]*inode
	next   int
	// dir is the directory as the running system sees it, durable as of its last sync, and
	// pending the entry changes since
	dir     map[string]int
	durable map[string]int
	pending []func(dir map[string]int)
	// ops counts the operations; at cutAt the power goes
	ops   int
	cutAt int
	temp  int
}

type inode struct {
	data   []byte
	synced []byte
}

type powerCut struct{}

func newCutFS() *cutFS {
	return &cutFS{inodes: map[int]*inode{}, dir: map[string]int{}, durable: map[string]int{}, cutAt: -1}
}

// step counts an operation and cuts the power when its time has come.
func (c *cutFS) step() {
	if c.ops == c.cutAt {
		panic(powerCut{})
	}
	c.ops++
}

func (c *cutFS) change(f func(dir map[string]int)) {
	f(c.dir)
	c.pending = append(c.pending, f)
}

func (c *cutFS) ReadFile(name string) ([]byte, error) {
	ino, ok := c.dir[name]
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return append([]byte(nil), c.inodes[ino].data...), nil
}

type cutFile struct {
	c   *cutFS
	ino *inode
}

func (f *cutFile) Write(b []byte) (int, error) {
	f.c.step()
	// a write may be cut in the middle: half of it is in the file's bytes, none of it synced
	f.ino.data = append(f.ino.data, b[:len(b)/2]...)
	f.c.step()
	f.ino.data = append(f.ino.data, b[len(b)/2:]...)
	return len(b), nil
}
func (f *cutFile) Chmod(os.FileMode) error { return nil }
func (f *cutFile) Sync() error {
	f.c.step()
	f.ino.synced = append([]byte(nil), f.ino.data...)
	return nil
}
func (f *cutFile) Close() error { return nil }

func (c *cutFS) CreateTemp(dir string) (File, string, error) {
	c.step()
	c.temp++
	c.next++
	name := filepath.Join(dir, fmt.Sprintf(".tmp-%d", c.temp))
	ino := c.next
	c.inodes[ino] = &inode{}
	c.change(func(d map[string]int) { d[name] = ino })
	return &cutFile{c: c, ino: c.inodes[ino]}, name, nil
}

func (c *cutFS) Rename(old, new string) error {
	c.step()
	if _, ok := c.dir[old]; !ok {
		return &fs.PathError{Op: "rename", Path: old, Err: fs.ErrNotExist}
	}
	c.change(func(d map[string]int) {
		if ino, ok := d[old]; ok {
			d[new] = ino
			delete(d, old)
		}
	})
	return nil
}

func (c *cutFS) Link(old, new string) error {
	c.step()
	if _, ok := c.dir[old]; !ok {
		return &fs.PathError{Op: "link", Path: old, Err: fs.ErrNotExist}
	}
	if _, ok := c.dir[new]; ok {
		return &fs.PathError{Op: "link", Path: new, Err: fs.ErrExist}
	}
	c.change(func(d map[string]int) {
		if ino, ok := d[old]; ok {
			d[new] = ino
		}
	})
	return nil
}

func (c *cutFS) Remove(name string) error {
	c.step()
	if _, ok := c.dir[name]; !ok {
		return &fs.PathError{Op: "remove", Path: name, Err: fs.ErrNotExist}
	}
	c.change(func(d map[string]int) { delete(d, name) })
	return nil
}

func (c *cutFS) SyncDir(string) error {
	c.step()
	c.durable = map[string]int{}
	for k, v := range c.dir {
		c.durable[k] = v
	}
	c.pending = nil
	return nil
}

// after answers the file systems the cut can leave: one per number of pending entry changes
// that reached the disk, each with the files' bytes as they were synced - or, where torn is
// set, an unsynced file's bytes as far as they were written (a torn file).
func (c *cutFS) after(torn bool) []*cutFS {
	var out []*cutFS
	for n := 0; n <= len(c.pending); n++ {
		x := newCutFS()
		x.temp = c.temp
		for k, v := range c.durable {
			x.dir[k] = v
		}
		for _, f := range c.pending[:n] {
			f(x.dir)
		}
		for k, v := range x.dir {
			x.durable[k] = v
		}
		for id, ino := range c.inodes {
			data := ino.synced
			if torn && len(ino.data) > len(ino.synced) {
				data = ino.data
			}
			x.inodes[id] = &inode{data: append([]byte(nil), data...), synced: append([]byte(nil), data...)}
		}
		x.next = c.next
		out = append(out, x)
	}
	return out
}

func (c *cutFS) names() string {
	var n []string
	for k := range c.dir {
		n = append(n, filepath.Base(k))
	}
	sort.Strings(n)
	return strings.Join(n, " ")
}

// A state is "state <n>" with a check of its own; anything else is no state.
func stateBytes(n int) []byte { return []byte(fmt.Sprintf("state %d end", n)) }

func validState(b []byte) bool {
	var n int
	var end string
	_, err := fmt.Sscanf(string(b), "state %d %s", &n, &end)
	return err == nil && end == "end" && string(b) == string(stateBytes(n))
}

// saveUntilCut saves states 1..n on the file system and answers how many saves returned
// before the power went (n when it did not go).
func saveUntilCut(c *cutFS, n int) (acked int) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(powerCut); !ok {
				panic(r)
			}
		}
	}()
	s := StateFile{FS: c, Path: "/data/haus.state"}
	for i := 1; i <= n; i++ {
		if err := s.Save(stateBytes(i)); err != nil {
			panic(err)
		}
		acked = i
	}
	return acked
}

// The power goes at every single operation of a sequence of saves, and every file system the
// cut can leave is tried: the state that loads is a whole one - the last one whose save
// returned, or the one that was being saved - and saving goes on from there.
func TestPowerCutAtEveryStep(t *testing.T) {
	const saves = 4
	whole := newCutFS()
	if got := saveUntilCut(whole, saves); got != saves {
		t.Fatalf("without a cut %d saves returned", got)
	}
	total := whole.ops
	if total < 20 {
		t.Fatalf("only %d operations: the file system is not asked step by step", total)
	}
	cases := 0
	for cut := 0; cut <= total; cut++ {
		c := newCutFS()
		c.cutAt = cut
		acked := saveUntilCut(c, saves)
		for _, torn := range []bool{false, true} {
			for i, left := range c.after(torn) {
				cases++
				s := StateFile{FS: left, Path: "/data/haus.state"}
				data, gen, _ := s.Load(validState)
				what := fmt.Sprintf("cut at operation %d of %d, %d saves returned, %d entry changes on disk, torn=%v, files: %s", cut, total, acked, i, torn, left.names())
				if acked == 0 && data == nil {
					// the very first save did not return: no state yet is right
					continue
				}
				if data == nil {
					t.Fatalf("%s: no state loads", what)
				}
				var n int
				fmt.Sscanf(string(data), "state %d", &n)
				if n != acked && n != acked+1 {
					t.Fatalf("%s: state %d loads (generation %d)", what, n, gen)
				}
				// the system starts again and saves on
				if err := s.Save(stateBytes(99)); err != nil {
					t.Fatalf("%s: saving after the cut: %v", what, err)
				}
				if data, gen, damaged := s.Load(validState); string(data) != string(stateBytes(99)) || gen != 0 || damaged {
					t.Fatalf("%s: after the next save %q loads (generation %d, damaged %v)", what, data, gen, damaged)
				}
			}
		}
	}
	t.Logf("%d operations, %d file systems after a cut", total, cases)
}

// The fake file system refuses what the real one refuses.
func TestCutFSErrors(t *testing.T) {
	c := newCutFS()
	if _, err := c.ReadFile("/x"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if err := c.Rename("/x", "/y"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if err := c.Link("/x", "/y"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if err := c.Remove("/x"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	f, name, _ := c.CreateTemp("/d")
	f.Write([]byte("ab"))
	if err := c.Link(name, name); !errors.Is(err, fs.ErrExist) {
		t.Fatal(err)
	}
}

// failFS fails one operation by name.
type failFS struct {
	OS
	fail string
}

var errFail = errors.New("no space left on device")

func (f failFS) CreateTemp(dir string) (File, string, error) {
	if f.fail == "create" {
		return nil, "", errFail
	}
	file, name, err := f.OS.CreateTemp(dir)
	return failFile{File: file, fail: f.fail}, name, err
}
func (f failFS) Rename(old, new string) error {
	if f.fail == "rename" {
		return errFail
	}
	return f.OS.Rename(old, new)
}
func (f failFS) Link(old, new string) error {
	if f.fail == "link" {
		return errFail
	}
	return f.OS.Link(old, new)
}
func (f failFS) Remove(name string) error {
	if f.fail == "remove" && !strings.Contains(name, ".tmp-") {
		return errFail
	}
	return f.OS.Remove(name)
}
func (f failFS) SyncDir(dir string) error {
	if f.fail == "syncdir" {
		return errFail
	}
	return f.OS.SyncDir(dir)
}

type failFile struct {
	File
	fail string
}

func (f failFile) Write(b []byte) (int, error) {
	if f.fail == "write" {
		return 0, errFail
	}
	return f.File.Write(b)
}
func (f failFile) Chmod(m os.FileMode) error {
	if f.fail == "chmod" {
		return errFail
	}
	return f.File.Chmod(m)
}
func (f failFile) Sync() error {
	if f.fail == "sync" {
		return errFail
	}
	return f.File.Sync()
}
func (f failFile) Close() error {
	if f.fail == "close" {
		f.File.Close()
		return errFail
	}
	return f.File.Close()
}

// Every operation of a save can fail: the save says so, the state before it still loads, and
// no temporary file stays behind.
func TestSaveFailsAtEveryOperation(t *testing.T) {
	for _, op := range []string{"create", "write", "chmod", "sync", "close", "rename", "link", "remove", "syncdir"} {
		dir := t.TempDir()
		good := StateFile{Path: filepath.Join(dir, "haus.state")}
		for i := 1; i <= 2; i++ {
			if err := good.Save(stateBytes(i)); err != nil {
				t.Fatal(err)
			}
		}
		bad := StateFile{FS: failFS{fail: op}, Path: good.Path}
		if err := bad.Save(stateBytes(3)); !errors.Is(err, errFail) {
			t.Fatalf("%s fails and the save says %v", op, err)
		}
		data, _, damaged := good.Load(validState)
		want := stateBytes(2)
		if op == "syncdir" {
			// the new state is in place; only its durability is not known
			want = stateBytes(3)
		}
		if string(data) != string(want) || damaged {
			t.Fatalf("%s failed: %q loads (damaged %v)", op, data, damaged)
		}
		if stale, _ := RemoveStale(dir); len(stale) != 0 {
			t.Fatalf("%s failed: left behind %v", op, stale)
		}
		if op == "remove" || op == "syncdir" {
			if err := bad.Remove(); !errors.Is(err, errFail) {
				t.Fatalf("%s fails and the removal says %v", op, err)
			}
		}
	}
}
