package studio

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"os"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/qmuntal/gltf"
	"github.com/qmuntal/gltf/modeler"
	"github.com/trogonengine/characters"
	"github.com/trogonengine/editor/character"
)

// A source keeps the whole joint hierarchy, including non-joint parents.
// Only mesh nodes worn by this preset contribute triangles.
type meshSource struct {
	nodes []meshNode
	order []int
	parts []meshPart
}
type meshNode struct {
	joint       bool
	name        string
	parent      int
	bind, world mgl32.Mat4
}
type meshPart struct {
	node    int
	color   uint32
	texture *meshTexture
	hidden  bool
	unlit   bool
	blend   bool
	alpha   float32
	base    [][3]float32
	posed   []vec
	indices []uint32
	targets []meshMorph
	joints  [][4]uint16
	weights [][4]float32
	skin    []meshJoint
}
type meshJoint struct {
	node            int
	inverse, matrix mgl32.Mat4
}
type meshMorph struct {
	name  string
	delta [][3]float32
}

// Embedded buffers only. The assembly also checked the hierarchy, rig,
// inverse bind matrices and morph names. Recheck the source digest so a
// changed asset cannot be previewed against the old assembly.
type meshNoFS struct{}

func (meshNoFS) Open(string) (fs.File, error) { return nil, fs.ErrPermission }

func readCharacterMesh(root string, a *character.Assembly) ([]*meshSource, error) {
	files := make(map[string]*meshSource)
	var sources []*meshSource
	budget := meshBudget{nodes: 16384, vertices: 500000, indices: 1500000, deltas: 4000000}
	for _, part := range a.Parts {
		file, _, err := character.SplitPart(part.ID)
		if err != nil {
			return nil, err
		}
		if files[file] != nil {
			continue
		}
		data, err := fs.ReadFile(os.DirFS(root), file)
		if err != nil {
			return nil, err
		}
		if sha256.Sum256(data) != a.Sources[file] {
			return nil, fmt.Errorf("%s changed", file)
		}
		doc := new(gltf.Document)
		if err := gltf.NewDecoderFS(bytes.NewReader(data), meshNoFS{}).Decode(doc); err != nil {
			return nil, err
		}
		src, err := budget.source(doc, file, a.Parts)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		sources = append(sources, src)
		files[file] = src
	}
	return sources, nil
}

type meshBudget struct {
	nodes, vertices, indices, deltas int
	pixels, compressed               int
	images                           map[*gltf.Image]*image.NRGBA
}

func (b *meshBudget) source(d *gltf.Document, file string, parts []characters.Part) (*meshSource, error) {
	if len(d.Nodes) > b.nodes {
		return nil, errors.New("too many preview nodes")
	}
	b.nodes -= len(d.Nodes)
	s := &meshSource{nodes: make([]meshNode, len(d.Nodes))}
	for i, n := range d.Nodes {
		s.nodes[i] = meshNode{name: n.Name, parent: -1, bind: meshTransform(n)}
	}
	for _, skin := range d.Skins {
		for _, j := range skin.Joints {
			if j < 0 || j >= len(s.nodes) {
				return nil, errors.New("invalid skeleton joint")
			}
			s.nodes[j].joint = true
		}
	}
	for i, n := range d.Nodes {
		for _, child := range n.Children {
			s.nodes[child].parent = i
		}
	}
	for i, n := range s.nodes {
		if n.parent < 0 {
			s.order = append(s.order, i)
		}
	}
	for i := 0; i < len(s.order); i++ {
		s.order = append(s.order, d.Nodes[s.order[i]].Children...)
	}
	if len(s.order) != len(s.nodes) {
		return nil, errors.New("cyclic preview hierarchy")
	}
	for _, part := range parts {
		if part.Source != file {
			continue
		}
		_, name, _ := character.SplitPart(part.ID)
		for i, n := range d.Nodes {
			if n.Mesh == nil || n.Name != name {
				continue
			}
			var skin []meshJoint
			if n.Skin != nil {
				if *n.Skin < 0 || *n.Skin >= len(d.Skins) {
					return nil, errors.New("invalid skin")
				}
				sk := d.Skins[*n.Skin]
				if len(sk.Joints) > 4096 {
					return nil, errors.New("too many preview joints")
				}
				skin = make([]meshJoint, len(sk.Joints))
				for j, node := range sk.Joints {
					skin[j] = meshJoint{node: node, inverse: mgl32.Ident4()}
				}
				if sk.InverseBindMatrices != nil {
					matrices, err := modeler.ReadInverseBindMatrices(d, d.Accessors[*sk.InverseBindMatrices], nil)
					if err != nil {
						return nil, err
					}
					for j, m := range matrices {
						for k := range 16 {
							skin[j].inverse[k] = m[k%4][k/4] // modeler rows to mgl32 columns
						}
					}
				}
			}
			for _, primitive := range d.Meshes[*n.Mesh].Primitives {
				p := meshPart{node: i, color: partTint(part.ID), skin: skin}
				if err := b.primitive(d, primitive, part.Morphs, &p); err != nil {
					return nil, fmt.Errorf("%s: %w", name, err)
				}
				s.parts = append(s.parts, p)
			}
		}
	}
	if len(s.parts) == 0 {
		return nil, errors.New("no preview triangles")
	}
	return s, nil
}

func meshTransform(n *gltf.Node) mgl32.Mat4 {
	if n.Matrix != ([16]float64{}) && n.Matrix != gltf.DefaultMatrix {
		var m mgl32.Mat4
		for i, v := range n.Matrix {
			m[i] = float32(v)
		}
		return m
	}
	t, r, s := n.TranslationOrDefault(), n.RotationOrDefault(), n.ScaleOrDefault()
	q := mgl32.Quat{W: float32(r[3]), V: vec{float32(r[0]), float32(r[1]), float32(r[2])}}
	return mgl32.Translate3D(float32(t[0]), float32(t[1]), float32(t[2])).Mul4(q.Mat4()).Mul4(mgl32.Scale3D(float32(s[0]), float32(s[1]), float32(s[2])))
}

func meshAccessor(d *gltf.Document, i, limit int) (*gltf.Accessor, error) {
	if i < 0 || i >= len(d.Accessors) || d.Accessors[i] == nil || d.Accessors[i].Count <= 0 || d.Accessors[i].Count > limit {
		return nil, fmt.Errorf("invalid or oversized accessor %d", i)
	}
	return d.Accessors[i], nil
}

func (b *meshBudget) primitive(d *gltf.Document, pr *gltf.Primitive, names []string, p *meshPart) error {
	if pr.Mode != gltf.PrimitiveTriangles {
		return errors.New("preview needs triangles")
	}
	id, ok := pr.Attributes[gltf.POSITION]
	if !ok {
		return errors.New("missing positions")
	}
	a, err := meshAccessor(d, id, b.vertices)
	if err != nil {
		return err
	}
	n := a.Count
	b.vertices -= n
	if p.base, err = modeler.ReadPosition(d, a, nil); err != nil {
		return err
	}
	p.posed = make([]vec, n)
	if pr.Indices != nil {
		a, err = meshAccessor(d, *pr.Indices, b.indices)
		if err != nil {
			return err
		}
		if p.indices, err = modeler.ReadIndices(d, a, nil); err != nil {
			return err
		}
		for _, v := range p.indices {
			if v >= uint32(n) {
				return errors.New("index outside mesh")
			}
		}
	} else {
		p.indices = make([]uint32, n)
		for i := range n {
			p.indices[i] = uint32(i)
		}
	}
	b.indices -= len(p.indices)
	if len(p.indices)%3 != 0 || b.indices < 0 {
		return errors.New("invalid triangle count")
	}
	if pr.Material != nil {
		i := *pr.Material
		if i < 0 || i >= len(d.Materials) || d.Materials[i] == nil {
			return errors.New("invalid material")
		}
		if err := b.material(d, pr, d.Materials[i], p); err != nil {
			return err
		}
	}
	for j, target := range pr.Targets {
		id, ok := target[gltf.POSITION]
		if !ok {
			continue
		}
		b.deltas -= n
		a, err = meshAccessor(d, id, n)
		if b.deltas < 0 || err != nil || a.Count != n {
			return errors.New("invalid morph size")
		}
		v, err := modeler.ReadPosition(d, a, nil)
		if err != nil {
			return err
		}
		p.targets = append(p.targets, meshMorph{names[j], v})
	}
	if len(p.skin) == 0 {
		return nil
	}
	ja, j := pr.Attributes[gltf.JOINTS_0]
	wa, w := pr.Attributes[gltf.WEIGHTS_0]
	if !j || !w {
		return errors.New("missing joint weights")
	}
	a, err = meshAccessor(d, ja, n)
	if err != nil || a.Count != n {
		return errors.New("invalid joints")
	}
	if p.joints, err = modeler.ReadJoints(d, a, nil); err != nil {
		return err
	}
	a, err = meshAccessor(d, wa, n)
	if err != nil || a.Count != n {
		return errors.New("invalid weights")
	}
	if p.weights, err = modeler.ReadWeights(d, a, nil); err != nil {
		return err
	}
	for i, ws := range p.weights {
		var sum float32
		for k, v := range ws {
			if !(v >= 0 && v <= 1) || v != 0 && int(p.joints[i][k]) >= len(p.skin) {
				return errors.New("invalid joint influence")
			}
			sum += v
		}
		if sum == 0 {
			return errors.New("unweighted vertex")
		}
		for k := range ws {
			p.weights[i][k] /= sum
		}
	}
	return nil
}
