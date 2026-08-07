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

func boolPtr(b bool) *bool { return &b }

// The CLI resolves this too, and the two must agree. The bug worth guarding is
// an explicit false being treated as "unset" — jq's `//` did exactly that.
func TestShuffleForResolution(t *testing.T) {
	cases := []struct {
		name  string
		pack  *bool
		scene *bool
		want  bool
	}{
		{"both unset defaults to shuffle", nil, nil, true},
		{"pack off, scene unset", boolPtr(false), nil, false},
		{"pack on, scene unset", boolPtr(true), nil, true},
		{"scene off beats pack on", boolPtr(true), boolPtr(false), false},
		{"scene on beats pack off", boolPtr(false), boolPtr(true), true},
		{"scene off, pack unset", nil, boolPtr(false), false},
		{"scene on, pack unset", nil, boolPtr(true), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := &Pack{
				Name:    "p",
				Shuffle: tc.pack,
				Scenes:  []Scene{{Name: "s", Shuffle: tc.scene}},
			}
			if got := p.ShuffleFor("s"); got != tc.want {
				t.Errorf("ShuffleFor = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestShuffleForUnknownSceneUsesPack(t *testing.T) {
	p := &Pack{Name: "p", Shuffle: boolPtr(false)}
	if p.ShuffleFor("nope") {
		t.Error("unknown scene should fall back to the pack default")
	}
}

func TestSetPackShuffleClearsSceneOverrides(t *testing.T) {
	s := newTestService(t)
	if _, err := s.Create("p", []string{"DP-1"}, ""); err != nil {
		t.Fatalf("Create: %v", err)
	}
	_ = s.AddScene("p", "a")
	_ = s.AddScene("p", "b")
	if err := s.SetSceneShuffle("p", "a", false, false); err != nil {
		t.Fatalf("SetSceneShuffle: %v", err)
	}

	if err := s.SetPackShuffle("p", true); err != nil {
		t.Fatalf("SetPackShuffle: %v", err)
	}
	got, _ := s.Get("p")
	for _, sc := range got.Scenes {
		if sc.Shuffle != nil {
			t.Errorf("scene %q kept an override after setting the pack default", sc.Name)
		}
	}
	if !got.ShuffleFor("a") {
		t.Error("scene should follow the pack default after the override was cleared")
	}
}

func TestSetSceneShuffleInheritDropsOverride(t *testing.T) {
	s := newTestService(t)
	if _, err := s.Create("p", []string{"DP-1"}, ""); err != nil {
		t.Fatalf("Create: %v", err)
	}
	_ = s.AddScene("p", "a")
	_ = s.SetPackShuffle("p", false)
	_ = s.SetSceneShuffle("p", "a", true, false)
	if got, _ := s.Get("p"); !got.ShuffleFor("a") {
		t.Fatal("override did not take")
	}

	if err := s.SetSceneShuffle("p", "a", false, true); err != nil {
		t.Fatalf("inherit: %v", err)
	}
	got, _ := s.Get("p")
	if got.Scenes[0].Shuffle != nil {
		t.Error("inherit should remove the override")
	}
	if got.ShuffleFor("a") {
		t.Error("scene should follow the pack default (false) after inheriting")
	}
}

// An explicit false must survive a write/read cycle rather than being dropped
// as a zero value.
func TestShuffleFalseSurvivesRoundTrip(t *testing.T) {
	s := newTestService(t)
	if _, err := s.Create("p", []string{"DP-1"}, ""); err != nil {
		t.Fatalf("Create: %v", err)
	}
	_ = s.AddScene("p", "a")
	_ = s.SetPackShuffle("p", false)
	_ = s.SetSceneShuffle("p", "a", false, false)

	got, err := s.Get("p")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Shuffle == nil || *got.Shuffle {
		t.Errorf("pack shuffle = %v, want explicit false", got.Shuffle)
	}
	if got.Scenes[0].Shuffle == nil || *got.Scenes[0].Shuffle {
		t.Errorf("scene shuffle = %v, want explicit false", got.Scenes[0].Shuffle)
	}
}

func TestRenamePack(t *testing.T) {
	s := newTestService(t)
	if _, err := s.Create("old", []string{"DP-1"}, ""); err != nil {
		t.Fatalf("Create: %v", err)
	}
	_ = s.AddScene("old", "a")

	if err := s.Rename("old", "new"); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if _, err := s.Get("old"); err == nil {
		t.Error("old name still resolves")
	}
	got, err := s.Get("new")
	if err != nil {
		t.Fatalf("Get(new): %v", err)
	}
	// The name inside the file must follow the directory, or the CLI and the
	// GUI disagree about what the pack is called.
	if got.Name != "new" {
		t.Errorf("pack.json name = %q, want new", got.Name)
	}
	if len(got.Scenes) != 1 {
		t.Errorf("scenes lost in rename: %v", got.Scenes)
	}
}

func TestRenamePackRefusesExisting(t *testing.T) {
	s := newTestService(t)
	_, _ = s.Create("a", []string{"DP-1"}, "")
	_, _ = s.Create("b", []string{"DP-1"}, "")
	if err := s.Rename("a", "b"); err == nil {
		t.Error("rename onto an existing pack succeeded, want error")
	}
	if _, err := s.Get("a"); err != nil {
		t.Error("failed rename should leave the source intact")
	}
}

func TestRenamePackRejectsTraversal(t *testing.T) {
	s := newTestService(t)
	_, _ = s.Create("a", []string{"DP-1"}, "")
	for _, bad := range []string{"../evil", "x/y", ""} {
		if err := s.Rename("a", bad); err == nil {
			t.Errorf("Rename to %q succeeded, want error", bad)
		}
	}
}

// Cycling walks the scene array in order, so a rename must not reorder it.
func TestRenameScenePreservesOrder(t *testing.T) {
	s := newTestService(t)
	_, _ = s.Create("p", []string{"DP-1"}, "")
	for _, n := range []string{"a", "b", "c"} {
		_ = s.AddScene("p", n)
	}

	if err := s.RenameScene("p", "b", "zzz"); err != nil {
		t.Fatalf("RenameScene: %v", err)
	}
	got, _ := s.Get("p")
	names := []string{got.Scenes[0].Name, got.Scenes[1].Name, got.Scenes[2].Name}
	want := []string{"a", "zzz", "c"}
	if !slices.Equal(names, want) {
		t.Errorf("scenes = %v, want %v", names, want)
	}
}

func TestRenameSceneRefusesDuplicate(t *testing.T) {
	s := newTestService(t)
	_, _ = s.Create("p", []string{"DP-1"}, "")
	_ = s.AddScene("p", "a")
	_ = s.AddScene("p", "b")
	if err := s.RenameScene("p", "a", "b"); err == nil {
		t.Error("rename onto an existing scene succeeded, want error")
	}
}

// A scene override must survive being renamed, or turning shuffle off for one
// set silently reverts when you rename it.
func TestRenameSceneKeepsShuffleOverride(t *testing.T) {
	s := newTestService(t)
	_, _ = s.Create("p", []string{"DP-1"}, "")
	_ = s.AddScene("p", "a")
	_ = s.SetSceneShuffle("p", "a", false, false)

	if err := s.RenameScene("p", "a", "b"); err != nil {
		t.Fatalf("RenameScene: %v", err)
	}
	got, _ := s.Get("p")
	if got.Scenes[0].Shuffle == nil || *got.Scenes[0].Shuffle {
		t.Errorf("shuffle override lost in rename: %v", got.Scenes[0].Shuffle)
	}
}
