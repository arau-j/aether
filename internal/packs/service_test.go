package packs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	return NewServiceWithRoot(t.TempDir())
}

func TestCreateAndGet(t *testing.T) {
	s := newTestService(t)

	p, err := s.Create("ghibli", []string{"DP-2", "DP-3"}, "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if p.Primary != "DP-2" {
		t.Errorf("Primary = %q, want DP-2 (first output)", p.Primary)
	}

	got, err := s.Get("ghibli")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "ghibli" || len(got.Outputs) != 2 {
		t.Errorf("round-trip mismatch: %+v", got)
	}
}

func TestCreateRefusesDuplicate(t *testing.T) {
	s := newTestService(t)
	if _, err := s.Create("a", []string{"DP-1"}, ""); err != nil {
		t.Fatalf("first Create: %v", err)
	}
	if _, err := s.Create("a", []string{"DP-1"}, ""); err == nil {
		t.Error("second Create succeeded, want error")
	}
}

func TestCreateRequiresOutputs(t *testing.T) {
	s := newTestService(t)
	if _, err := s.Create("a", nil, ""); err == nil {
		t.Error("Create with no outputs succeeded, want error")
	}
}

// Names come from the frontend, so traversal must not escape the packs root.
func TestInvalidNamesRejected(t *testing.T) {
	s := newTestService(t)
	for _, name := range []string{"", ".", "..", "../evil", "a/b", `a\b`} {
		if _, err := s.Create(name, []string{"DP-1"}, ""); err == nil {
			t.Errorf("Create(%q) succeeded, want error", name)
		}
		if _, err := s.Get(name); err == nil {
			t.Errorf("Get(%q) succeeded, want error", name)
		}
	}
}

func TestSceneLifecycle(t *testing.T) {
	s := newTestService(t)
	if _, err := s.Create("p", []string{"DP-1", "DP-2"}, ""); err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := s.AddScene("p", "set-01"); err != nil {
		t.Fatalf("AddScene: %v", err)
	}
	if err := s.AddScene("p", "set-01"); err == nil {
		t.Error("duplicate AddScene succeeded, want error")
	}

	if err := s.AssignImage("p", "set-01", "DP-1", "/tmp/a.png"); err != nil {
		t.Fatalf("AssignImage: %v", err)
	}
	got, _ := s.Get("p")
	if got.Scenes[0].Images["DP-1"] != "/tmp/a.png" {
		t.Errorf("images = %v", got.Scenes[0].Images)
	}

	// Empty image clears the assignment rather than storing "".
	if err := s.AssignImage("p", "set-01", "DP-1", ""); err != nil {
		t.Fatalf("AssignImage clear: %v", err)
	}
	got, _ = s.Get("p")
	if _, ok := got.Scenes[0].Images["DP-1"]; ok {
		t.Error("assignment not cleared")
	}

	if err := s.RemoveScene("p", "set-01"); err != nil {
		t.Fatalf("RemoveScene: %v", err)
	}
	got, _ = s.Get("p")
	if len(got.Scenes) != 0 {
		t.Errorf("scenes = %v, want empty", got.Scenes)
	}
}

func TestAssignUnknownSceneFails(t *testing.T) {
	s := newTestService(t)
	if _, err := s.Create("p", []string{"DP-1"}, ""); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := s.AssignImage("p", "nope", "DP-1", "/tmp/a.png"); err == nil {
		t.Error("AssignImage to unknown scene succeeded, want error")
	}
}

// Assigning to an output the pack does not yet know about should register it,
// so a newly attached monitor can be used without editing the pack by hand.
func TestAssignRegistersNewOutput(t *testing.T) {
	s := newTestService(t)
	if _, err := s.Create("p", []string{"DP-1"}, ""); err != nil {
		t.Fatalf("Create: %v", err)
	}
	_ = s.AddScene("p", "s")
	if err := s.AssignImage("p", "s", "HDMI-A-2", "/tmp/b.png"); err != nil {
		t.Fatalf("AssignImage: %v", err)
	}
	got, _ := s.Get("p")
	if !slices.Contains(got.Outputs, "HDMI-A-2") {
		t.Errorf("outputs = %v, want HDMI-A-2 registered", got.Outputs)
	}
}

func TestAssignStoresAbsolutePath(t *testing.T) {
	s := newTestService(t)
	if _, err := s.Create("p", []string{"DP-1"}, ""); err != nil {
		t.Fatalf("Create: %v", err)
	}
	_ = s.AddScene("p", "s")
	if err := s.AssignImage("p", "s", "DP-1", "relative.png"); err != nil {
		t.Fatalf("AssignImage: %v", err)
	}
	got, _ := s.Get("p")
	if !filepath.IsAbs(got.Scenes[0].Images["DP-1"]) {
		t.Errorf("stored %q, want absolute path", got.Scenes[0].Images["DP-1"])
	}
}

// The CLI reads these files; the on-disk shape must stay exactly what it expects.
func TestOnDiskShapeMatchesCLI(t *testing.T) {
	s := newTestService(t)
	if _, err := s.Create("ghibli", []string{"DP-2", "DP-3"}, "DP-2"); err != nil {
		t.Fatalf("Create: %v", err)
	}
	_ = s.AddScene("ghibli", "set-01")
	_ = s.AssignImage("ghibli", "set-01", "DP-2", "/w/a.png")
	_ = s.SetBlueprint("ghibli", "ghibli 1")

	raw, err := os.ReadFile(filepath.Join(s.Root(), "ghibli", "pack.json"))
	if err != nil {
		t.Fatalf("read pack.json: %v", err)
	}

	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("pack.json is not valid JSON: %v", err)
	}
	for _, key := range []string{"name", "blueprint", "primary", "outputs", "scenes"} {
		if _, ok := doc[key]; !ok {
			t.Errorf("pack.json missing %q key; CLI reads it", key)
		}
	}

	scenes, ok := doc["scenes"].([]any)
	if !ok || len(scenes) != 1 {
		t.Fatalf("scenes = %v", doc["scenes"])
	}
	scene := scenes[0].(map[string]any)
	if _, ok := scene["name"]; !ok {
		t.Error("scene missing name")
	}
	images, ok := scene["images"].(map[string]any)
	if !ok || images["DP-2"] != "/w/a.png" {
		t.Errorf("scene images = %v", scene["images"])
	}
}

// A malformed pack must not hide the readable ones.
func TestListSkipsBrokenPack(t *testing.T) {
	s := newTestService(t)
	if _, err := s.Create("good", []string{"DP-1"}, ""); err != nil {
		t.Fatalf("Create: %v", err)
	}
	broken := filepath.Join(s.Root(), "broken")
	if err := os.MkdirAll(broken, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, "pack.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	list := s.List()
	if len(list) != 1 || list[0].Name != "good" {
		t.Errorf("List() = %v, want just the good pack", list)
	}
}

func TestListOnMissingRoot(t *testing.T) {
	s := NewServiceWithRoot(filepath.Join(t.TempDir(), "does-not-exist"))
	if got := s.List(); got != nil {
		t.Errorf("List() = %v, want nil for a missing root", got)
	}
}

// The writer must not leave a partially written pack.json observable, and must
// not leave temp files behind for List to trip over.
func TestWriteLeavesNoTempFiles(t *testing.T) {
	s := newTestService(t)
	if _, err := s.Create("p", []string{"DP-1"}, ""); err != nil {
		t.Fatalf("Create: %v", err)
	}
	_ = s.AddScene("p", "s")

	entries, err := os.ReadDir(filepath.Join(s.Root(), "p"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != "pack.json" {
			t.Errorf("leftover file %q in pack dir", e.Name())
		}
	}
}

func TestDelete(t *testing.T) {
	s := newTestService(t)
	if _, err := s.Create("p", []string{"DP-1"}, ""); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := s.Delete("p"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := s.Get("p"); err == nil {
		t.Error("Get after Delete succeeded, want error")
	}
}
