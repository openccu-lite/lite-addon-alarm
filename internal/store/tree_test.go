package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

func area(key string) *model.Area {
	a := model.NewArea(key, strings.ToUpper(key))
	a.Outputs = []model.Output{{Channel: "HmIP-RF/000B00000000" + key[len(key)-1:] + ":3", Type: model.OutputSiren, On: []model.AlarmKind{model.AlarmIntrusion}}}
	return a
}

func TestTree(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tree")
	tr, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if areas, bad, err := tr.Load(); err != nil || len(areas) != 0 || len(bad) != 0 {
		t.Fatalf("an empty tree: %v %v %v", areas, bad, err)
	}
	path, changed, err := tr.SaveArea(area("haus1"))
	if err != nil || !changed || path != "areas/haus1.yaml" {
		t.Fatalf("%s %v %v", path, changed, err)
	}
	// the same bytes again: nothing is written
	if _, changed, err := tr.SaveArea(area("haus1")); err != nil || changed {
		t.Fatalf("a second save: %v %v", changed, err)
	}
	b, err := tr.Read(path)
	if err != nil || !strings.HasPrefix(string(b), "name: HAUS1\n") {
		t.Fatalf("%q %v", b, err)
	}
	if st, _ := os.Stat(filepath.Join(dir, "areas", "haus1.yaml")); st.Mode().Perm() != 0o644 {
		t.Fatalf("mode %v", st.Mode())
	}
	// an area that is none, and one whose output another area has
	bad := area("haus2")
	bad.AlarmDuration = 0
	if _, _, err := tr.SaveArea(bad); err == nil {
		t.Fatal("an area that is none was saved")
	}
	twin := area("haus2")
	twin.Outputs[0].Channel = area("haus1").Outputs[0].Channel
	if _, _, err := tr.SaveArea(twin); err == nil || !strings.Contains(err.Error(), "belongs to the area") {
		t.Fatalf("an output in two areas: %v", err)
	}
	// eight areas, and no ninth
	for i := 2; i <= model.MaxAreas; i++ {
		if _, _, err := tr.SaveArea(area(fmt.Sprintf("haus%d", i))); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := tr.SaveArea(area("haus9")); err == nil || !strings.Contains(err.Error(), "at most 8 areas") {
		t.Fatalf("a ninth area: %v", err)
	}
	areas, badFiles, err := tr.Load()
	if err != nil || len(areas) != 8 || len(badFiles) != 0 || areas[0].Key != "haus1" || areas[7].Key != "haus8" {
		t.Fatalf("the set: %d areas, %v, %v", len(areas), badFiles, err)
	}

	// files put there by hand: a broken one, one with a name that is no key, a ninth, one whose
	// output another has, a directory, a hidden file and one that is no .yaml
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, "areas", name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("broken.yaml", "name: [")
	write("Not A Key.yaml", "name: x\n")
	write("zz.yaml", "name: Z\n")
	write("haus8.yaml", string(model.EncodeArea(func() *model.Area {
		a := area("haus8")
		a.Outputs[0].Channel = area("haus1").Outputs[0].Channel
		return a
	}())))
	write(".hidden.yaml", "name: x\n")
	write("notes.txt", "x")
	if err := os.Mkdir(filepath.Join(dir, "areas", "dir.yaml"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/nonexistent", filepath.Join(dir, "areas", "gone.yaml")); err != nil {
		t.Fatal(err)
	}
	areas, badFiles, err = tr.Load()
	if err != nil || len(areas) != 8 {
		t.Fatalf("the set: %d areas, %v", len(areas), err)
	}
	got := map[string]string{}
	for _, f := range badFiles {
		got[f.Path] = f.Error()
	}
	for path, want := range map[string]string{
		"areas/broken.yaml":    "areas/broken.yaml:1: did not find expected node content",
		"areas/Not A Key.yaml": "is not a key",
		"areas/gone.yaml":      "no such file",
		"areas/haus8.yaml":     "belongs to the area",
	} {
		if !strings.Contains(got[path], want) {
			t.Errorf("%s: %q, want %q", path, got[path], want)
		}
	}
	// zz is the eighth by the order of the keys (haus8 was refused): it is taken
	if areas[7].Key != "zz" || len(badFiles) != 4 {
		t.Fatalf("the last area %s, refused %v", areas[7].Key, got)
	}

	if p, err := tr.DeleteArea("zz"); err != nil || p != "areas/zz.yaml" {
		t.Fatalf("%s %v", p, err)
	}
	if _, err := tr.DeleteArea("zz"); err != nil {
		t.Fatalf("deleting what is gone: %v", err)
	}
	if _, err := tr.DeleteArea("../x"); err == nil {
		t.Fatal("a key that is none was deleted")
	}
	if _, err := tr.Read("areas/zz.yaml"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestTreeErrors(t *testing.T) {
	dir := t.TempDir()
	// the folder is a file
	if err := os.WriteFile(filepath.Join(dir, "areas"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); err == nil {
		t.Fatal("a tree over a file")
	}
	tr := &Tree{Dir: dir}
	if _, _, err := tr.Load(); err == nil {
		t.Fatal("loading from a file")
	}
	if _, _, err := tr.SaveArea(area("haus1")); err == nil {
		t.Fatal("saving into a file")
	}
	// no folder at all: nothing to load, and a save makes it
	tr = &Tree{Dir: filepath.Join(dir, "new")}
	if areas, _, err := tr.Load(); err != nil || areas != nil {
		t.Fatalf("%v %v", areas, err)
	}
	if _, _, err := tr.SaveArea(area("haus1")); err != nil {
		t.Fatal(err)
	}
	// a folder that cannot be written
	if os.Getuid() != 0 {
		ro := filepath.Join(dir, "new", "areas")
		os.Chmod(ro, 0o555)
		defer os.Chmod(ro, 0o755)
		if _, _, err := tr.SaveArea(area("haus2")); err == nil {
			t.Fatal("saving into a read-only folder")
		}
		blocked := &Tree{Dir: filepath.Join(ro, "deeper")}
		if _, _, err := blocked.SaveArea(area("haus2")); err == nil {
			t.Fatal("making a folder in a read-only one")
		}
	}
}

func TestRemoveStale(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{".tmp-123", "areas/.tmp-9", ".git/.tmp-1", "keep.yaml", ".tmp-x", "areas/.tmp-77/inside"} {
		p := filepath.Join(dir, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
	}
	removed, err := RemoveStale(dir)
	if err != nil || strings.Join(removed, " ") != ".tmp-123 areas/.tmp-9" {
		t.Fatalf("%v %v", removed, err)
	}
	if removed, err := RemoveStale(filepath.Join(dir, "nowhere")); err != nil || removed != nil {
		t.Fatalf("%v %v", removed, err)
	}
	if os.Getuid() != 0 {
		os.WriteFile(filepath.Join(dir, "areas", ".tmp-5"), nil, 0o644)
		os.Chmod(filepath.Join(dir, "areas"), 0o555)
		if _, err := RemoveStale(dir); err == nil {
			t.Error("a file that cannot be removed")
		}
		os.Chmod(filepath.Join(dir, "areas"), 0o000)
		if _, err := RemoveStale(dir); err == nil {
			t.Error("a folder that cannot be read")
		}
		os.Chmod(filepath.Join(dir, "areas"), 0o755)
	}
}

func TestStates(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, ".tmp-1"), []byte("x"), 0o600)
	s, err := OpenStates(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".tmp-1")); err == nil {
		t.Fatal("the stale file is still there")
	}
	if st, _ := os.Stat(dir); st.Mode().Perm() != 0o700 {
		t.Fatalf("mode %v", st.Mode())
	}
	if data, damaged := s.LoadState("haus", validState); data != nil || damaged {
		t.Fatalf("a first start: %q %v", data, damaged)
	}
	for i := 1; i <= 3; i++ {
		if err := s.SaveState("haus", stateBytes(i)); err != nil {
			t.Fatal(err)
		}
	}
	if data, damaged := s.LoadState("haus", validState); string(data) != "state 3 end" || damaged {
		t.Fatalf("%q %v", data, damaged)
	}
	os.WriteFile(filepath.Join(dir, "haus.state"), []byte("torn"), 0o600)
	if data, damaged := s.LoadState("haus", validState); string(data) != "state 2 end" || !damaged {
		t.Fatalf("a torn file: %q %v", data, damaged)
	}
	// the log: a ring of LogMax lines per area
	if lines, err := s.LoadLog("haus"); err != nil || lines != nil {
		t.Fatalf("%v %v", lines, err)
	}
	for i := 0; i < 2*LogMax+10; i++ {
		if err := s.AppendLog("haus", [][]byte{[]byte(fmt.Sprintf("line %d", i))}); err != nil {
			t.Fatal(err)
		}
	}
	lines, err := s.LoadLog("haus")
	if err != nil || len(lines) != LogMax || string(lines[LogMax-1]) != fmt.Sprintf("line %d", 2*LogMax+9) {
		t.Fatalf("%d lines, %v", len(lines), err)
	}
	if err := s.AppendLog("garage", [][]byte{[]byte("x")}); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveState("haus"); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveState("haus"); err != nil {
		t.Fatalf("removing what is gone: %v", err)
	}
	if data, _ := s.LoadState("haus", validState); data != nil {
		t.Fatal("the state is still there")
	}
	// a log that is a directory
	os.Mkdir(filepath.Join(dir, "keller.log"), 0o700)
	if err := s.AppendLog("keller", [][]byte{[]byte("x")}); err == nil {
		t.Fatal("a log into a directory")
	}
	if _, err := s.LoadLog("keller"); err == nil {
		t.Fatal("a log from a directory")
	}
	if _, err := OpenStates(filepath.Join(dir, "haus.log", "x")); err == nil {
		t.Fatal("states below a file")
	}
	if os.Getuid() != 0 {
		locked := filepath.Join(t.TempDir(), "locked")
		os.MkdirAll(filepath.Join(locked, "sub"), 0o700)
		os.Chmod(filepath.Join(locked, "sub"), 0o000)
		defer os.Chmod(filepath.Join(locked, "sub"), 0o700)
		if _, err := OpenStates(locked); err == nil {
			t.Fatal("states over a folder that cannot be read")
		}
	}
}

func TestOSAndWriteFile(t *testing.T) {
	dir := t.TempDir()
	if err := (OS{}).SyncDir(filepath.Join(dir, "nowhere")); err == nil {
		t.Fatal("syncing no directory")
	}
	if err := WriteFile(filepath.Join(dir, "nowhere", "f"), []byte("x"), 0o600); err == nil {
		t.Fatal("writing into no directory")
	}
	if err := WriteFile(filepath.Join(dir, "f"), []byte("x"), 0o640); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(filepath.Join(dir, "f")); st.Mode().Perm() != 0o640 {
		t.Fatalf("mode %v", st.Mode())
	}
	// a state file whose generation before cannot be made
	s := StateFile{Path: filepath.Join(dir, "s")}
	if err := s.Save(stateBytes(1)); err != nil {
		t.Fatal(err)
	}
	os.Mkdir(s.Path+".1", 0o700)
	os.WriteFile(filepath.Join(s.Path+".1", "x"), nil, 0o600)
	if err := s.Save(stateBytes(2)); err == nil {
		t.Fatal("a generation before that is a full directory")
	}
	if err := s.Remove(); err == nil {
		t.Fatal("removing a full directory")
	}
}
