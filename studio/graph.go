package studio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"uuid"

	"github.com/trogonengine/core/contracts/platform"
	"github.com/trogonengine/core/contracts/world"
	"github.com/trogonengine/editor/document"
	"github.com/trogonengine/editor/map2d"
	"github.com/trogonengine/editor/procgraph"
)

// graphWidth is the width of the graph panel between the viewport and the
// inspector, shown when the scene in front has a graph.
const graphWidth = 250

// graphPanel is the procedural graph a scene attaches (see procgraph). The
// generator's last good run is the preview: instances shown in the
// hierarchy and viewport but not part of the scene until a bake. Hand
// edits of preview instances are scene edits of the host's overrides.
type graphPanel struct {
	host    uuid.UUID
	source  string
	seed    uint64
	file    *procgraph.File // as last read
	gen     *procgraph.Generator
	issue   *procgraph.Issue // first problem of file
	problem string           // why the graph could not be read or run
	node    string           // selected top-level node: the branch root
	report  procgraph.Report
	placed  []procgraph.Placed
	// Where paint drew the issue and the node rows, for clicks.
	issueAt image.Rectangle
	rows    map[string]image.Rectangle
}

var errNoGraph = errors.New("no procedural graph in this scene")

// graphFor loads the graph of the scene's first host, by ID, once per
// scene, or returns nil for a scene without one.
func (e *studio) graphFor(doc *document.Document, name string) *graphPanel {
	if g, ok := e.graphs[name]; ok {
		return g
	}
	if e.graphs == nil {
		e.graphs = map[string]*graphPanel{}
	}
	ids := doc.OpaqueEntities(procgraph.Component)
	if len(ids) == 0 {
		e.graphs[name] = nil
		return nil
	}
	g := &graphPanel{host: ids[0]}
	e.graphs[name] = g
	data, err := doc.Opaque(g.host, procgraph.Component)
	if err != nil {
		g.problem = err.Error()
		return g
	}
	a, err := procgraph.ParseAttachment(data)
	if err != nil {
		g.problem = err.Error()
		return g
	}
	g.source, g.seed = a.Source, a.Seed
	f, err := g.read(e.root)
	if err != nil {
		return g
	}
	if g.gen, g.report, err = procgraph.New(context.Background(), f, g.seed); err != nil {
		g.problem = err.Error()
	}
	return g
}

// read reads and checks the graph file. A graph with an issue is kept for
// the panel and returned with the issue as the error.
func (g *graphPanel) read(root string) (*procgraph.File, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(g.source)))
	if err == nil {
		g.file, err = procgraph.Parse(data)
	}
	if err != nil {
		g.file, g.issue, g.problem = nil, nil, err.Error()
		return nil, err
	}
	g.problem = ""
	g.issue = procgraph.Check(g.file)
	if !slices.ContainsFunc(g.file.Nodes, func(n procgraph.Node) bool { return n.ID == g.node }) {
		g.node = ""
		if len(g.file.Nodes) > 0 {
			g.node = g.file.Nodes[0].ID
		}
	}
	if g.issue != nil {
		return g.file, g.issue
	}
	return g.file, nil
}

// compose rebuilds the preview from the last run, the host's overrides and
// the keys already baked into the scene.
func (g *graphPanel) compose(doc *document.Document) {
	g.placed = nil
	if g.gen == nil {
		return
	}
	data, err := doc.Opaque(g.host, procgraph.Component)
	if err != nil {
		g.problem = err.Error()
		return
	}
	a, err := procgraph.ParseAttachment(data)
	if err != nil {
		g.problem = err.Error()
		return
	}
	baked := map[string]bool{}
	for _, id := range doc.OpaqueEntities(procgraph.BakedComponent) {
		raw, _ := doc.Opaque(id, procgraph.BakedComponent)
		var b procgraph.Baked
		if json.Unmarshal(raw, &b) == nil && b.Graph == g.host.String() {
			baked[b.Key] = true
		}
	}
	g.placed = procgraph.Compose(g.gen.Instances(), a, baked)
}

func (g *graphPanel) find(key string) (procgraph.Placed, bool) {
	i := slices.IndexFunc(g.placed, func(p procgraph.Placed) bool { return p.Key == key })
	if i < 0 {
		return procgraph.Placed{}, false
	}
	return g.placed[i], true
}

// edit changes the host's payload as one undo step.
func (g *graphPanel) edit(doc *document.Document, label string, change func(*procgraph.Attachment)) error {
	data, err := doc.Opaque(g.host, procgraph.Component)
	if err != nil {
		return err
	}
	a, err := procgraph.ParseAttachment(data)
	if err != nil {
		return err
	}
	if a.Overrides == nil {
		a.Overrides = map[string]procgraph.Override{}
	}
	change(&a)
	out, err := a.Marshal()
	if err != nil {
		return err
	}
	return doc.SetOpaque(label, g.host, procgraph.Component, out)
}

// handEdit records the position of a preview instance as an override.
func (g *graphPanel) handEdit(doc *document.Document, key string, at vec) error {
	p, ok := g.find(key)
	if !ok {
		return fmt.Errorf("no preview instance %s", key)
	}
	return g.edit(doc, "Move generated "+p.Asset, func(a *procgraph.Attachment) {
		a.Overrides[key] = procgraph.Override{Asset: p.Asset, Position: at, Yaw: p.Yaw}
	})
}

func previewNode(host uuid.UUID, p procgraph.Placed) node {
	pos := vec(p.Position)
	k := generated
	switch {
	case p.Orphan:
		k = orphan
	case p.Overridden:
		k = handEdited
	}
	_, at, _ := strings.Cut(p.Key, "/")
	return node{
		id:    procgraph.PreviewID(host, p.Key),
		name:  fmt.Sprintf("%c %s  %s", " ~*!"[k], p.Asset, at),
		local: pos,
		pose:  world.GlobalTransform{Position: pos, Rotation: procgraph.Rotation(p.Yaw), Scale: vec{1, 1, 1}},
		key:   p.Key,
		kind:  k,
		box:   map2d.Box{MinX: pos[0] - .25, MinY: pos[1] - .25, MaxX: pos[0] + .25, MaxY: pos[1] + .25},
	}
}

// rerun reads the graph file again and regenerates the outputs downstream
// of the selected node. It never edits the scene.
func (e *studio) rerun() error {
	g := e.graph
	if g == nil {
		return errNoGraph
	}
	if e.play != nil {
		return errors.New("stop Play before re-running the graph")
	}
	if g.source == "" {
		return errors.New(g.problem)
	}
	f, err := g.read(e.root)
	if err != nil {
		return err
	}
	if g.gen == nil {
		g.gen, g.report, err = procgraph.New(context.Background(), f, g.seed)
	} else {
		g.report, err = g.gen.Rerun(context.Background(), f, g.node)
	}
	if err != nil {
		g.problem = err.Error()
		return err
	}
	what := g.node
	if g.report.Node == "" {
		what = "all outputs"
	}
	e.status = "Re-ran " + what + "    /    " + g.report.String()
	return nil
}

// bake adds the preview to the scene as one undo step and returns the
// entity baked from the selected instance, if it was one.
func (e *studio) bake() (uuid.UUID, error) {
	id := e.current().id
	g := e.graph
	if g == nil {
		return id, errNoGraph
	}
	if e.play != nil {
		return id, errors.New("stop Play before baking")
	}
	doc := e.scene.Document
	g.compose(doc)
	if len(g.placed) == 0 {
		return id, errors.New("nothing to bake: the preview is empty")
	}
	spawns, err := procgraph.Spawns(g.host, g.placed)
	if err != nil {
		return id, err
	}
	ids, err := doc.SpawnAll("Bake "+path.Base(g.source), spawns)
	if len(ids) == 0 {
		return id, err
	}
	if i := slices.IndexFunc(g.placed, func(p procgraph.Placed) bool { return p.Key == e.current().key }); i >= 0 {
		id = ids[i]
	}
	e.status = fmt.Sprintf("Baked %d entities    /    Ctrl+Z removes the whole bake", len(ids))
	return id, err
}

// releaseEdit drops the hand edit of the selected instance: it returns to
// where the graph puts it, or leaves the preview if it is an orphan.
func (e *studio) releaseEdit() error {
	n := e.current()
	switch {
	case e.graph == nil:
		return errNoGraph
	case e.play != nil:
		return errors.New("stop Play before editing the document")
	case n.kind != handEdited && n.kind != orphan:
		return errors.New("select a hand-edited instance")
	}
	e.status = "Released hand edit    /    " + n.key
	return e.graph.edit(e.scene.Document, "Release hand edit", func(a *procgraph.Attachment) { delete(a.Overrides, n.key) })
}

// pickNode selects the next or previous top-level node of the graph.
func (e *studio) pickNode(step int) {
	g := e.graph
	if g == nil || g.file == nil || len(g.file.Nodes) == 0 {
		return
	}
	n := len(g.file.Nodes)
	i := slices.IndexFunc(g.file.Nodes, func(x procgraph.Node) bool { return x.ID == g.node })
	g.node = g.file.Nodes[((i+step)%n+n)%n].ID
	e.status = "Branch    /    " + g.node + "    /    R re-runs it"
}

// selectIssue selects the node that takes the invalid edge, or the first
// call of the subgraph that holds it.
func (e *studio) selectIssue() {
	g := e.graph
	if g == nil || g.issue == nil || g.file == nil {
		return
	}
	owner, _, inside := strings.Cut(g.issue.To, "/")
	for _, n := range g.file.Nodes {
		if !inside && n.ID == owner || inside && n.Op == owner {
			g.node = n.ID
			break
		}
	}
	e.status = "Invalid    /    " + g.issue.Error()
}

// viewRect is the viewport, narrowed by the graph panel when one shows.
func (e *studio) viewRect(size image.Point) image.Rectangle {
	r := viewportRect(size)
	if e.graph != nil || e.layout != nil || e.ui.on || e.char.on {
		r.Max.X -= graphWidth
	}
	return r
}

type painter struct {
	fill    func(image.Rectangle, uint32)
	text    func(r image.Rectangle, str string, size int, fg, bg uint32, bold bool)
	heading func(x, y int, name string)
	button  func(x, y, width int, label string, key platform.Key, ctrl bool, fg, bg uint32)
	image   func(r image.Rectangle, img *image.RGBA) // at most once per paint
}

func (e *studio) paintGraph(p painter, size image.Point) {
	g := e.graph
	w, h := size.X, size.Y
	x0 := e.viewRect(size).Max.X
	p.fill(image.Rect(x0, 57, w-233, h-56), rail)
	p.fill(image.Rect(x0, 57, x0+1, h-56), line)
	x, x1 := x0+12, w-245
	p.heading(x, 77, "GRAPH    /    "+path.Base(g.source))
	g.rows = map[string]image.Rectangle{}
	g.issueAt = image.Rectangle{}
	bottom := h - 336
	if g.file != nil {
		p.text(image.Rect(x, 104, x1, 126), fmt.Sprintf("Seed %d    Cell %d    [ / ] branch", g.seed, g.file.Cell), 11, muted, rail, false)
		nrows := max(1, (bottom-134)/28)
		sel := max(0, slices.IndexFunc(g.file.Nodes, func(n procgraph.Node) bool { return n.ID == g.node }))
		start := sel / nrows * nrows
		for i := start; i < min(len(g.file.Nodes), start+nrows); i++ {
			n := g.file.Nodes[i]
			y := 134 + 28*(i-start)
			r := image.Rect(x, y, x1, y+26)
			what := n.Op
			if what == "" {
				what = fmt.Sprint(procgraphType(n))
			}
			fg, bg := uint32(white), uint32(rail)
			if n.ID == g.node {
				fg, bg = cyan, 0x14393e
			}
			if g.issue != nil && (g.issue.From == n.ID || g.issue.To == n.ID) {
				p.fill(image.Rect(x-4, y, x-1, y+26), orange)
			}
			p.text(r, n.ID+"    "+what, 13, fg, bg, n.ID == g.node)
			g.rows[n.ID] = r
			e.buttons = append(e.buttons, button{bounds: r, do: func() {
				g.node = n.ID
				e.status = "Branch    /    " + n.ID + "    /    R re-runs it"
			}})
		}
	}
	y := bottom
	switch {
	case g.issue != nil:
		p.text(image.Rect(x, y, x1, y+24), "FIRST INVALID EDGE", 12, orange, rail, true)
		line1, line2 := g.issue.To, g.issue.Reason
		if g.issue.Edge() {
			line1 = fmt.Sprintf("%s -> %s.%s", g.issue.From, g.issue.To, g.issue.Pin)
			if g.issue.Got == 0 || g.issue.Got == g.issue.Want {
				line2 = fmt.Sprintf("%s, pin wants %s", g.issue.Reason, g.issue.Want)
			}
		}
		g.issueAt = image.Rect(x, y+26, x1, y+76)
		p.fill(g.issueAt, field)
		p.text(image.Rect(x, y+26, x1, y+50).Inset(1), line1, 13, white, field, true)
		p.text(image.Rect(x, y+50, x1, y+76).Inset(1), line2, 11, muted, field, false)
		e.buttons = append(e.buttons, button{bounds: g.issueAt, do: e.selectIssue})
	case g.problem != "":
		p.text(image.Rect(x, y, x1, y+24), "GRAPH NOT RUN", 12, orange, rail, true)
		p.text(image.Rect(x, y+26, x1, y+50), g.problem, 11, muted, rail, false)
	default:
		p.text(image.Rect(x, y, x1, y+24), "GRAPH VALID", 12, cyan, rail, true)
	}
	y += 80
	if g.report.Changes != nil {
		label := "LAST RUN    /    all"
		if g.report.Node != "" {
			label = "LAST RUN    /    " + g.report.Node
		}
		p.heading(x, y, label)
		for i, c := range g.report.Changes[:min(2, len(g.report.Changes))] {
			p.text(image.Rect(x, y+26+20*i, x1, y+46+20*i), fmt.Sprintf("%s    %d / %d cells    +%d  -%d  ~%d", c.Output, len(c.Cells), c.Total, c.Added, c.Removed, c.Moved), 11, white, rail, false)
		}
	}
	var edited, orphans int
	for _, pl := range g.placed {
		if pl.Overridden {
			edited++
		}
		if pl.Orphan {
			orphans++
		}
	}
	summary := fmt.Sprintf("Preview %d    Hand edits %d    Orphans %d", len(g.placed), edited, orphans)
	if e.play != nil {
		summary = "Preview hidden during Play"
	}
	p.text(image.Rect(x, h-176, x1, h-150), summary, 11, muted, rail, false)
	if e.play == nil {
		p.button(x, h-140, x1-x, "Re-run branch          R", platform.KeyR, false, white, field)
		p.button(x, h-100, x1-x, "Bake preview     Ctrl+B", platform.KeyB, true, cyan, field)
	}
}

func procgraphType(n procgraph.Node) string {
	switch {
	case n.Scalar != nil:
		return fmt.Sprintf("scalar %d", *n.Scalar)
	case n.Bounds != nil:
		return "bounds"
	}
	return "constant"
}
