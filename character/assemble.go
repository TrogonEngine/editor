package character

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/qmuntal/gltf"
	"github.com/trogonengine/characters"
)

// Assembly is a preset resolved against its sources: the rig with its
// bind pose, the assembled character and what it was built from.
type Assembly struct {
	Rig       characters.Rig
	Character *characters.Character
	// Parts are the selected parts in rig slot order.
	Parts []characters.Part
	// Sources are the SHA-256 digests of the source files as read.
	Sources map[string][32]byte
	// Joints are the skeleton's joint names, for body tracks.
	Joints  []string
	Offsets map[string]JointOffset
}

// Controls are the character's morph controls with the preset's values,
// in name order.
func (a *Assembly) Controls() []characters.Weight {
	clip, err := a.Character.Compile(nil)
	if err != nil {
		panic(err) // no tracks cannot fail
	}
	return clip.Sample(0, nil)
}

// Slot returns the part in a slot, if any.
func (a *Assembly) Slot(slot string) (characters.Part, bool) {
	i := slices.IndexFunc(a.Parts, func(p characters.Part) bool { return p.Slot == slot })
	if i < 0 {
		return characters.Part{}, false
	}
	return a.Parts[i], true
}

// source is one part file as read.
type source struct {
	data   []byte
	rights string   // the glTF asset copyright
	joints []string // every skin joint name
	nodes  []node   // mesh nodes in file order
}

type node struct{ name, slot string }

// readSource reads and inspects a project-relative part source. Rights
// come from the file's asset copyright.
func readSource(fsys fs.FS, name string) (*source, error) {
	if !IsSource(name) || !fs.ValidPath(name) {
		return nil, fmt.Errorf("%s: not a project-relative glTF or GLB file", name)
	}
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, err
	}
	doc := new(gltf.Document)
	if err := gltf.NewDecoderFS(bytes.NewReader(data), noFS{}).Decode(doc); err != nil {
		return nil, fmt.Errorf("%s: decode glTF: %w", name, err)
	}
	s := &source{data: data, rights: doc.Asset.Copyright}
	if strings.TrimSpace(s.rights) == "" {
		return nil, fmt.Errorf("%s: no asset copyright to record as the part's rights", name)
	}
	joints := map[string]bool{}
	for _, skin := range doc.Skins {
		for _, j := range skin.Joints {
			if j >= 0 && j < len(doc.Nodes) {
				joints[doc.Nodes[j].Name] = true
			}
		}
	}
	s.joints = slices.Sorted(maps.Keys(joints))
	for _, n := range doc.Nodes {
		if n.Mesh != nil {
			slot, _ := n.Extras.(map[string]any)["slot"].(string)
			s.nodes = append(s.nodes, node{name: n.Name, slot: slot})
		}
	}
	return s, nil
}

// importSource imports a source with the characters module against rig.
func importSource(fsys fs.FS, rig characters.Rig, name string) (characters.Import, *source, error) {
	s, err := readSource(fsys, name)
	if err != nil {
		return characters.Import{}, nil, err
	}
	imp, err := characters.ImportGLTF(s.data, characters.ImportOptions{Rig: rig, Source: name, Rights: s.rights})
	return imp, s, err
}

// Assemble imports the preset's sources from fsys, the project root, and
// assembles the character. Every source must share the rig's bind pose,
// every part must meet its slot's attachment, and every dialogue line
// must perform on the result. Errors are the characters module's
// diagnostics.
func Assemble(fsys fs.FS, p *Preset) (*Assembly, error) {
	a := &Assembly{Rig: p.Rig, Sources: map[string][32]byte{}}
	var catalog []characters.Part
	joints := map[string]bool{}
	for _, name := range p.sources() {
		imp, s, err := importSource(fsys, a.Rig, name)
		if err != nil {
			return nil, err
		}
		a.Rig = imp.Rig
		catalog = append(catalog, imp.Parts...)
		a.Sources[name] = sha256.Sum256(s.data)
		for _, j := range s.joints {
			joints[j] = true
		}
	}
	a.Joints = slices.Sorted(maps.Keys(joints))
	for _, name := range slices.Sorted(maps.Keys(p.Offsets)) {
		if _, ok := slices.BinarySearch(a.Joints, name); !ok || name == "" {
			return nil, fmt.Errorf("base pose: joint %q is not in the skeleton", name)
		}
		if !p.Offsets[name].valid() {
			return nil, fmt.Errorf("base pose: invalid offset for joint %q", name)
		}
	}
	a.Offsets = maps.Clone(p.Offsets)
	actor, err := characters.Assemble(a.Rig, catalog, characters.Preset{ID: p.ID, Parts: p.Parts, Weights: p.Weights})
	if err != nil {
		return nil, err
	}
	a.Character, a.Parts = actor, actor.Parts()
	for _, l := range p.Lines {
		if _, err := l.Clip.compile(a.Joints); err != nil {
			return nil, fmt.Errorf("line %q: %w", l.ID, err)
		}
		if _, err := a.perform(l); err != nil {
			return nil, err
		}
	}
	return a, nil
}

// perform compiles a line for the character, face and body.
func (a *Assembly) perform(l Line) (characters.Performer[Pose], error) {
	face, err := a.Character.Perform(l.Script)
	if err != nil {
		return characters.Performer[Pose]{}, fmt.Errorf("line %q: %w", l.ID, err)
	}
	for _, tr := range l.Body {
		if _, ok := slices.BinarySearch(a.Joints, tr.Joint); !ok {
			return characters.Performer[Pose]{}, fmt.Errorf("line %q: body track joint %q is not in the skeleton", l.ID, tr.Joint)
		}
	}
	return characters.Performer[Pose]{Face: face, Body: Motion(l.Body)}, nil
}

// Candidate is a part a slot can take, from the preset's library.
type Candidate struct {
	ID     string // empty for no part, in an optional slot
	Source string
}

// Candidates lists the library's parts for a slot by their glTF slot
// extra, in part ID order, after "none" when the slot is optional. A
// listed part is not checked: [Editor.Swap] checks it.
func Candidates(fsys fs.FS, p *Preset, slot string) ([]Candidate, error) {
	i := slices.IndexFunc(p.Rig.Slots, func(s characters.Slot) bool { return s.ID == slot })
	if i < 0 {
		return nil, fmt.Errorf("no slot %q", slot)
	}
	var out []Candidate
	if p.Rig.Slots[i].Optional {
		out = append(out, Candidate{})
	}
	err := visitLibrary(fsys, p, func(name string, n node) {
		if n.slot == slot {
			out = append(out, Candidate{ID: name + "#" + n.name, Source: name})
		}
	})
	if err != nil {
		return nil, err
	}
	// "none" has the empty ID, so it stays first.
	slices.SortFunc(out, func(a, b Candidate) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

func visitLibrary(fsys fs.FS, p *Preset, visit func(string, node)) error {
	dir := p.Library
	if dir == "" {
		dir = "."
	}
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return err
	}
	for _, en := range entries {
		name := path.Join(dir, en.Name())
		if en.IsDir() || !IsSource(name) {
			continue
		}
		s, err := readSource(fsys, name)
		if err != nil {
			continue // a broken file offers no parts
		}
		for _, n := range s.nodes {
			visit(name, n)
		}
	}
	return nil
}

// noFS refuses external buffers: sources must be self-contained.
type noFS struct{}

func (noFS) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
}
