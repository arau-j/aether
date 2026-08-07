// Package packs manages wallpaper packs: named collections of scenes, where a
// scene assigns one wallpaper per display output.
//
// A pack lives in its own directory under the packs root:
//
//	~/.config/omarchy/wallpaper-packs/<pack>/pack.json
//
// This package owns pack *content* only. Applying a pack to the live desktop is
// the job of the omarchy-wallpaper-pack CLI, which also owns the per-output
// symlink state. Two behaviours make that separation worth keeping: a pack's
// theme blueprint must be applied before its scene, and applying a blueprint
// triggers an asynchronous clear of the live pack state that has to be waited
// out. Reimplementing either here would duplicate that ordering.
package packs

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
)

// Scene holds the images for one step of a pack. The map is keyed by output
// name, but when the scene shuffles those keys are only slots — the images are
// a pool that the CLI deals out across the connected displays on each apply.
//
// Shuffle is a *bool so that "not set" (inherit the pack) stays distinct from
// an explicit false.
type Scene struct {
	Name    string            `json:"name"`
	Images  map[string]string `json:"images"`
	Shuffle *bool             `json:"shuffle,omitempty"`
}

// Pack is the on-disk pack.json shape. Field names and JSON tags match what the
// omarchy-wallpaper-pack CLI reads and writes — both tools edit these files.
type Pack struct {
	Name      string   `json:"name"`
	Blueprint string   `json:"blueprint,omitempty"`
	Primary   string   `json:"primary,omitempty"`
	Outputs   []string `json:"outputs"`
	Scenes    []Scene  `json:"scenes"`
	Shuffle   *bool    `json:"shuffle,omitempty"`
}

// ShuffleFor reports whether a scene randomises which display gets which
// image. Scene setting wins, then the pack's, then true — the same resolution
// the omarchy-wallpaper-pack CLI applies, and it must stay in step with it.
func (p *Pack) ShuffleFor(scene string) bool {
	if i := p.sceneIndex(scene); i >= 0 && p.Scenes[i].Shuffle != nil {
		return *p.Scenes[i].Shuffle
	}
	if p.Shuffle != nil {
		return *p.Shuffle
	}
	return true
}

// Service reads and writes packs under a root directory.
type Service struct {
	mu   sync.RWMutex
	root string
}

// NewService creates a service rooted at the default packs directory.
func NewService() *Service {
	home, _ := os.UserHomeDir()
	return NewServiceWithRoot(filepath.Join(home, ".config", "omarchy", "wallpaper-packs"))
}

// NewServiceWithRoot creates a service rooted at an explicit directory.
func NewServiceWithRoot(root string) *Service {
	return &Service{root: root}
}

// Root returns the packs directory.
func (s *Service) Root() string { return s.root }

// validName rejects anything that could escape the packs root or produce a
// surprising path. Names arrive from the frontend, so this is a boundary check,
// not a formality.
func validName(name string) error {
	if name == "" {
		return fmt.Errorf("name is empty")
	}
	if name != filepath.Base(name) || name == "." || name == ".." {
		return fmt.Errorf("invalid name %q", name)
	}
	if strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("invalid name %q", name)
	}
	return nil
}

func (s *Service) packFile(name string) string {
	return filepath.Join(s.root, name, "pack.json")
}

// List returns every readable pack, sorted by name.
func (s *Service) List() []Pack {
	s.mu.RLock()
	defer s.mu.RUnlock()

	entries, err := os.ReadDir(s.root)
	if err != nil {
		return nil
	}

	var result []Pack
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		p, err := s.read(e.Name())
		if err != nil {
			continue // a malformed pack should not hide the rest
		}
		result = append(result, *p)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}

// Get returns a single pack.
func (s *Service) Get(name string) (*Pack, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.read(name)
}

func (s *Service) read(name string) (*Pack, error) {
	if err := validName(name); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(s.packFile(name))
	if err != nil {
		return nil, err
	}
	var p Pack
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("parse %s: %w", s.packFile(name), err)
	}
	if p.Name == "" {
		p.Name = name // directory name is authoritative if the file omits it
	}
	if p.Scenes == nil {
		p.Scenes = []Scene{}
	}
	return &p, nil
}

// write persists a pack atomically. The CLI and the cycle timer read these files
// concurrently, so a partially written pack.json must never be observable.
func (s *Service) write(p *Pack) error {
	if err := validName(p.Name); err != nil {
		return err
	}
	dir := filepath.Join(s.root, p.Name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".pack-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op once the rename succeeds

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpName, s.packFile(p.Name))
}

// Create makes an empty pack. It refuses to clobber an existing one.
func (s *Service) Create(name string, outputs []string, primary string) (*Pack, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := validName(name); err != nil {
		return nil, err
	}
	if _, err := os.Stat(s.packFile(name)); err == nil {
		return nil, fmt.Errorf("pack %q already exists", name)
	}
	if len(outputs) == 0 {
		return nil, fmt.Errorf("pack %q needs at least one output", name)
	}
	if primary == "" {
		primary = outputs[0]
	}

	p := &Pack{Name: name, Outputs: outputs, Primary: primary, Scenes: []Scene{}}
	if err := s.write(p); err != nil {
		return nil, err
	}
	return p, nil
}

// Rename moves a pack's directory and rewrites its name. The directory name is
// the pack's identity — the CLI and the live `pack` symlink both address it
// that way — so the caller must re-point live state; ApplyPack does that on the
// next apply.
func (s *Service) Rename(oldName, newName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := validName(oldName); err != nil {
		return err
	}
	if err := validName(newName); err != nil {
		return err
	}
	if oldName == newName {
		return nil
	}
	if _, err := os.Stat(s.packFile(newName)); err == nil {
		return fmt.Errorf("pack %q already exists", newName)
	}

	p, err := s.read(oldName)
	if err != nil {
		return err
	}
	if err := os.Rename(filepath.Join(s.root, oldName), filepath.Join(s.root, newName)); err != nil {
		return err
	}
	p.Name = newName
	return s.write(p)
}

// RenameScene renames one scene in place, preserving its position so cycling
// order is unchanged.
func (s *Service) RenameScene(pack, oldName, newName string) error {
	return s.mutate(pack, func(p *Pack) error {
		if newName == "" {
			return fmt.Errorf("scene name is empty")
		}
		if oldName == newName {
			return nil
		}
		i := p.sceneIndex(oldName)
		if i < 0 {
			return fmt.Errorf("no scene %q in pack %q", oldName, pack)
		}
		if p.sceneIndex(newName) >= 0 {
			return fmt.Errorf("scene %q already exists", newName)
		}
		p.Scenes[i].Name = newName
		return nil
	})
}

// Delete removes a pack directory.
func (s *Service) Delete(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := validName(name); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(s.root, name))
}

// SetBlueprint sets (or clears, with "") the Aether blueprint applied when the
// pack is activated.
func (s *Service) SetBlueprint(pack, blueprint string) error {
	return s.mutate(pack, func(p *Pack) error {
		p.Blueprint = blueprint
		return nil
	})
}

// SetPackShuffle sets the pack default and clears every per-scene override, so
// the default actually takes effect everywhere (matching the CLI's behaviour).
func (s *Service) SetPackShuffle(pack string, shuffle bool) error {
	return s.mutate(pack, func(p *Pack) error {
		p.Shuffle = &shuffle
		for i := range p.Scenes {
			p.Scenes[i].Shuffle = nil
		}
		return nil
	})
}

// SetSceneShuffle overrides one scene. Passing inherit=true drops the override
// so the scene follows the pack again.
func (s *Service) SetSceneShuffle(pack, scene string, shuffle, inherit bool) error {
	return s.mutate(pack, func(p *Pack) error {
		i := p.sceneIndex(scene)
		if i < 0 {
			return fmt.Errorf("no scene %q in pack %q", scene, pack)
		}
		if inherit {
			p.Scenes[i].Shuffle = nil
			return nil
		}
		v := shuffle
		p.Scenes[i].Shuffle = &v
		return nil
	})
}

// AddScene appends an empty scene.
func (s *Service) AddScene(pack, scene string) error {
	return s.mutate(pack, func(p *Pack) error {
		if scene == "" {
			return fmt.Errorf("scene name is empty")
		}
		if p.sceneIndex(scene) >= 0 {
			return fmt.Errorf("scene %q already exists", scene)
		}
		p.Scenes = append(p.Scenes, Scene{Name: scene, Images: map[string]string{}})
		return nil
	})
}

// RemoveScene drops a scene. Images on disk are left alone.
func (s *Service) RemoveScene(pack, scene string) error {
	return s.mutate(pack, func(p *Pack) error {
		i := p.sceneIndex(scene)
		if i < 0 {
			return fmt.Errorf("no scene %q in pack %q", scene, pack)
		}
		p.Scenes = append(p.Scenes[:i], p.Scenes[i+1:]...)
		return nil
	})
}

// AssignImage points one output of one scene at an image. An empty image path
// clears the assignment, which makes that output fall back to the shared
// background when the scene is applied.
func (s *Service) AssignImage(pack, scene, output, image string) error {
	return s.mutate(pack, func(p *Pack) error {
		if output == "" {
			return fmt.Errorf("output is empty")
		}
		i := p.sceneIndex(scene)
		if i < 0 {
			return fmt.Errorf("no scene %q in pack %q", scene, pack)
		}
		if p.Scenes[i].Images == nil {
			p.Scenes[i].Images = map[string]string{}
		}
		if image == "" {
			delete(p.Scenes[i].Images, output)
			return nil
		}
		abs, err := filepath.Abs(image)
		if err != nil {
			return err
		}
		p.Scenes[i].Images[output] = abs
		if !slices.Contains(p.Outputs, output) {
			p.Outputs = append(p.Outputs, output)
		}
		return nil
	})
}

// mutate applies fn to a pack and persists the result under one lock, so
// concurrent frontend calls cannot interleave read-modify-write cycles.
func (s *Service) mutate(pack string, fn func(*Pack) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	p, err := s.read(pack)
	if err != nil {
		return err
	}
	if err := fn(p); err != nil {
		return err
	}
	return s.write(p)
}

func (p *Pack) sceneIndex(name string) int {
	for i, sc := range p.Scenes {
		if sc.Name == name {
			return i
		}
	}
	return -1
}
