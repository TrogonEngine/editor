package studio

import (
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/trogonengine/characters"
	"github.com/trogonengine/core"
	"github.com/trogonengine/core/contracts/platform"
	"github.com/trogonengine/core/contracts/world"
	"github.com/trogonengine/editor/character"
	"github.com/trogonengine/editor/document"
	"github.com/trogonengine/ui/style"
	theme "github.com/trogonengine/ui/style/studio"
)

// The character view (C) assembles a digital human from a .character
// preset (package character): one part per rig slot from glTF sources,
// morph values, attachments and dialogue lines. A swap or a morph change
// is one undo step in the preset's journal. F5 auditions the selected
// line on a copy, as Play runs a copy of a scene.
const keyCharacter = platform.KeyC

// weightStep is the change of one morph -/+.
const weightStep = 0.05

type characterView struct {
	ed      *character.Editor
	on      bool
	slot    int            // the selected rig slot
	pick    map[string]int // the candidate each slot's [ and ] last tried
	morph   int            // the selected morph control
	line    int            // the selected dialogue line
	aud     *character.Audition
	problem string // why the last swap was refused
}

// openCharacter opens -character, if given.
func (e *studio) openCharacter(a *core.App) error {
	if e.charPath == "" {
		return nil
	}
	ed, err := character.Open(a, e.root, e.charPath, document.Recovery{Replay: e.recover})
	if err != nil {
		return fmt.Errorf("%s: %w", e.charPath, err)
	}
	e.char = characterView{ed: ed, pick: map[string]int{}}
	return nil
}

func (c *characterView) slotID() string {
	slots := c.ed.Preset().Rig.Slots
	c.slot = max(0, min(c.slot, len(slots)-1))
	return slots[c.slot].ID
}

// characterKey handles a key in the character view.
func (e *studio) characterKey(key platform.Key, ctrl bool) {
	c := &e.char
	var err error
	switch {
	case key == keyPlay || key == platform.KeyEscape && e.play != nil:
		err = e.toggleAudition()
	case key == keyCharacter:
		if e.play != nil {
			err = errors.New("stop the audition before leaving the character")
			break
		}
		c.on = false
		e.status = "3D view"
	case ctrl && e.play != nil:
		err = errors.New("stop the audition before editing the character")
	case e.play != nil:
		err = e.auditionKey(key)
	case ctrl && key == platform.KeyS:
		e.save()
		if err = c.ed.Save(); err == nil && e.conflict == nil {
			e.status = "Saved    /    " + c.ed.Path()
		}
	case ctrl && key == platform.KeyZ:
		err, e.status = c.ed.Undo(), "Undo    /    "+c.ed.Path()
		c.problem = ""
	case ctrl && key == platform.KeyY:
		err, e.status = c.ed.Redo(), "Redo    /    "+c.ed.Path()
		c.problem = ""
	case ctrl:
	case key == platform.KeyTab || key == platform.KeyDown:
		c.slot = (c.slot + 1) % len(c.ed.Preset().Rig.Slots)
		c.problem = ""
	case key == platform.KeyUp:
		n := len(c.ed.Preset().Rig.Slots)
		c.slot = (c.slot + n - 1) % n
		c.problem = ""
	case key == platform.KeyLeftBracket || key == platform.KeyRightBracket:
		dir := 1
		if key == platform.KeyLeftBracket {
			dir = -1
		}
		err = e.cyclePart(dir)
	case key == platform.KeyDelete:
		err = e.swapPart(c.slotID(), "")
	case key == platform.KeyM:
		if n := len(e.controls()); n > 0 {
			c.morph = (c.morph + 1) % n
		}
	case key == platform.KeyMinus || key == platform.KeyEqual:
		dir := 1.0
		if key == platform.KeyMinus {
			dir = -1
		}
		err = e.nudgeMorph(dir)
	case key == platform.KeyL:
		if n := len(c.ed.Preset().Lines); n > 0 {
			c.line = (c.line + 1) % n
			e.status = "Line    /    " + c.ed.Preset().Lines[c.line].ID
		}
	}
	if err != nil {
		e.fail(err)
	}
}

// controls are the morph controls shown: the audition's sample while
// one runs, otherwise the preset's values.
func (e *studio) controls() []characters.Weight {
	c := &e.char
	if c.aud != nil {
		return c.aud.Face.Weights
	}
	if asm := c.ed.Assembly(); asm != nil {
		return asm.Controls()
	}
	return nil
}

// cyclePart is [ and ]: it tries the slot's previous or next library part.
// A refused part keeps its place, so the next press moves past it.
func (e *studio) cyclePart(dir int) error {
	c := &e.char
	slot := c.slotID()
	cands, err := c.ed.Candidates(slot)
	if err != nil {
		return err
	}
	if len(cands) == 0 {
		return fmt.Errorf("no parts for %s in %s", slot, c.ed.Preset().Library)
	}
	i, ok := c.pick[slot]
	if !ok {
		i = 0
		if part, found := c.ed.Assembly().Slot(slot); found {
			for j, cand := range cands {
				if cand.ID == part.ID {
					i = j
				}
			}
		}
	}
	i = (i + dir + len(cands)) % len(cands)
	c.pick[slot] = i
	return e.swapPart(slot, cands[i].ID)
}

// swapPart puts a part in a slot as one undo step, or shows why not.
func (e *studio) swapPart(slot, id string) error {
	c := &e.char
	dropped, err := c.ed.Swap(slot, id)
	if err != nil {
		c.problem = err.Error()
		return fmt.Errorf("swap refused    /    %w", err)
	}
	c.problem = ""
	name := "none"
	if id != "" {
		_, name, _ = character.SplitPart(id)
	}
	e.status = fmt.Sprintf("%s    /    %s    /    Ctrl+Z undoes it", slot, name)
	if len(dropped) > 0 {
		e.status += "    /    dropped " + strings.Join(dropped, ", ")
	}
	return nil
}

// nudgeMorph changes the selected morph's preset value by one step.
func (e *studio) nudgeMorph(dir float64) error {
	ws := e.controls()
	if len(ws) == 0 {
		return errors.New("no morphs")
	}
	w := ws[min(e.char.morph, len(ws)-1)]
	if err := e.char.ed.SetWeight(w.Morph, w.Value+dir*weightStep); err != nil {
		return err
	}
	e.status = fmt.Sprintf("%s    /    %.2f", w.Morph, e.char.ed.Preset().Weights[w.Morph])
	return nil
}

// toggleAudition starts the selected line on a copy, or stops it. The
// audition runs as Play does (project.Preview): it steps once per tick
// under recover, a failure ends it, and document commands wait for Stop.
func (e *studio) toggleAudition() error {
	c := &e.char
	if e.play != nil {
		p := e.play
		e.play, c.aud = nil, nil
		e.status = "Stopped    /    Audition discarded"
		return p.Stop()
	}
	lines := c.ed.Preset().Lines
	if len(lines) == 0 {
		return errors.New("the preset has no dialogue lines")
	}
	c.line = max(0, min(c.line, len(lines)-1))
	aud, err := c.ed.Audition(lines[c.line].ID)
	if err != nil {
		return fmt.Errorf("cannot audition    /    %w", err)
	}
	p, err := e.scene.StartPreview(func(world.Store, uint64) error { return aud.Step() })
	if err != nil {
		return err
	}
	e.play, c.aud = p, aud
	e.status = e.auditionStatus()
	return nil
}

// auditionKey is a key while a line plays: Space pauses, Left and Right
// step one authored frame, Home restarts.
func (e *studio) auditionKey(key platform.Key) error {
	a := e.char.aud
	if a == nil {
		return nil
	}
	switch key {
	case platform.KeySpace:
		a.SetPaused(!a.Paused())
	case platform.KeyLeft:
		a.Seek(a.Cursor() - a.FrameTime())
	case platform.KeyRight:
		a.Seek(a.Cursor() + a.FrameTime())
	case platform.KeyHome:
		a.Seek(0)
	}
	e.status = e.auditionStatus()
	return nil
}

func (e *studio) auditionStatus() string {
	a := e.char.aud
	state := "Auditioning"
	switch {
	case a.Paused():
		state = "Paused"
	case a.Done():
		state = "Line done"
	}
	return fmt.Sprintf("%s %s    /    %s / %s",
		state, a.Line().ID, clock(a.Cursor()), clock(a.Line().Length))
}

func clock(d time.Duration) string { return fmt.Sprintf("%.3f s", d.Seconds()) }

// partTint colours a part by its ID, so a swap shows.
func partTint(id string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(id))
	palette := []uint32{0x8fae7a, 0xd3b069, 0x9d92c8, 0x7b9cc4, 0xc98570, 0x5fa698, 0xb8865c}
	return palette[h.Sum32()%uint32(len(palette))]
}

// paintCharacter draws the slots, the figure, the inspector and the
// dialogue panel.
func (e *studio) paintCharacter(p painter) {
	c := &e.char
	dock, mid, side := e.docks(p.size)
	pre := c.ed.Preset()
	asm := c.ed.Assembly()

	// Slots, then the selected slot's library parts.
	slot := c.slotID()
	y := p.panel(dock, "Character", pre.ID) + 6
	for i, s := range pre.Rig.Slots {
		it := entryRow{icon: "tile", label: humanize(s.ID), note: "none", selected: i == c.slot}
		if asm != nil {
			if part, ok := asm.Slot(s.ID); ok {
				_, it.note, _ = character.SplitPart(part.ID)
				it.icon, it.tint = "panel", partTint(part.ID)
			}
		}
		p.row(image.Rect(6, y, dock.Max.X-8, y+rowH-2), it, button{field: "slot/" + s.ID, do: func() { c.slot, c.problem = i, "" }})
		y += rowH
	}
	bottom := dock.Max.Y
	if e.play == nil {
		bottom -= ctlH + 2*pad
		p.button(image.Rect(pad, bottom+pad, dock.Max.X-pad, bottom+pad+ctlH), action{icon: "refresh", label: "Next part", key: "]"}, press(platform.KeyRightBracket, false))
	}
	y = p.section(dock, y+8, "Parts for "+slot, "")
	cands, err := c.ed.Candidates(slot)
	if err != nil {
		y = p.paragraph(pad, dock.Max.X-pad, y, err.Error(), theme.Danger, 4)
	}
	current := ""
	if asm != nil {
		if part, ok := asm.Slot(slot); ok {
			current = part.ID
		}
	}
	for i, cand := range cands {
		if y+rowH > bottom {
			break
		}
		it := entryRow{icon: "minus", label: "None"}
		if cand.ID != "" {
			file, name, _ := character.SplitPart(cand.ID)
			it.icon, it.label, it.note = "cube", name, strings.TrimPrefix(file, pre.Library+"/")
		}
		switch {
		case cand.ID == current:
			it.icon, it.selected = "check", true
		case c.problem != "" && c.pick[slot] == i:
			it.icon, it.tint = "warning", theme.Danger
		}
		r := image.Rect(6, y, dock.Max.X-8, y+rowH-2)
		p.row(r, it, button{field: "part/" + cand.ID, do: func() {
			if e.play != nil {
				return
			}
			c.pick[slot] = i
			if err := e.swapPart(slot, cand.ID); err != nil {
				e.fail(err)
			}
		}})
		y += rowH
	}

	e.paintFigure(p, e.viewRect(p.size))
	e.paintMorphs(p, side, slot)
	e.paintDialogue(p, mid)
}

// paintMorphs draws the selected slot's part and the morph controls.
func (e *studio) paintMorphs(p painter, dock image.Rectangle, slot string) {
	c := &e.char
	asm := c.ed.Assembly()
	x0, x1 := dock.Min.X+pad, dock.Max.X-pad
	y := p.panel(dock, "Inspector", "")
	if asm == nil {
		y = p.verdict(x0, x1, y+10, "warning", "Not assembled", theme.Danger)
		p.paragraph(x0+22, x1, y, fmt.Sprint(c.ed.Problem()), theme.Soft, 8)
		return
	}
	attach := "Skinned to the rig"
	for _, s := range c.ed.Preset().Rig.Slots {
		if s.ID == slot && s.Attach != "" {
			attach = "Attached to " + s.Attach
		}
	}
	part, worn := asm.Slot(slot)
	p.text(image.Rect(x0, y+10, x1, y+34), humanize(slot), theme.Title, theme.Bright, true)
	p.text(image.Rect(x0, y+33, x1, y+51), attach, theme.Caption, theme.Quiet, false)
	y += 58
	if worn {
		for _, s := range []string{part.ID, part.Rights} {
			p.text(image.Rect(x0, y, x1, y+17), s, theme.Caption, theme.Quiet, false)
			y += 17
		}
		y += 8
	}
	y = p.section(dock, y, "Morphs", "")
	p.keycap(x1, y-16, "M", theme.Soft, theme.Bevel)
	ws := e.controls()
	c.morph = max(0, min(c.morph, len(ws)-1))
	split := x0 + (x1-x0)*44/100
	for i, wt := range ws {
		if y+rowH > dock.Max.Y-pad {
			break
		}
		fg := uint32(theme.Quiet)
		if i == c.morph {
			// The morph that the - and + keys change.
			p.box(image.Rect(dock.Min.X+6, y-2, dock.Max.X-6, y+rowH), 4, theme.Selected, theme.Selected)
			fg = theme.Bright
		}
		name := strings.Replace(wt.Morph, "viseme.", "viseme ", 1)
		p.text(image.Rect(x0, y, split-6, y+26), humanize(name), theme.Small, fg, i == c.morph)
		var pair *[2]button
		if e.play == nil {
			pair = new([2]button)
			for j, dir := range []float64{-1, 1} {
				pair[j] = button{field: "morph/" + wt.Morph, step: int(dir), do: func() {
					c.morph = i
					if err := e.nudgeMorph(dir); err != nil {
						e.fail(err)
					}
				}}
			}
		}
		p.stepper(image.Rect(split, y, x1, y+26), "", fmt.Sprintf("%.2f", wt.Value), 0, pair)
		y += 31
	}
}

// paintDialogue draws the lines and the running audition beside the view.
func (e *studio) paintDialogue(p painter, dock image.Rectangle) {
	c := &e.char
	pre := c.ed.Preset()
	x0, x1 := dock.Min.X+pad, dock.Max.X-pad
	y := p.panel(dock, "Dialogue", fmt.Sprint(len(pre.Lines))) + 6
	for i, l := range pre.Lines {
		r := image.Rect(dock.Min.X+6, y, dock.Max.X-8, y+rowH-2)
		p.row(r, entryRow{icon: "speech", label: humanize(l.ID), note: clock(l.Length), selected: i == c.line}, button{field: "line/" + l.ID, do: func() {
			if e.play == nil {
				c.line = i
			}
		}})
		y += rowH
	}
	if len(pre.Lines) > 0 {
		l := pre.Lines[min(c.line, len(pre.Lines)-1)]
		y = p.paragraph(x0+16, x1, y+6, "“"+l.Text+"”", theme.Soft, 4)
	}
	if e.play == nil {
		p.button(image.Rect(x0, dock.Max.Y-pad-ctlH, x1, dock.Max.Y-pad), action{icon: "play", label: "Audition line", key: "F5"}, press(keyPlay, false))
	}
	y += 12
	if a := c.aud; a != nil {
		y = p.section(dock, y, "Audition", "on a copy")
		// How far the line has played.
		bar := image.Rect(x0, y+2, x1, y+8)
		p.box(bar, 3, theme.Coal, theme.Coal)
		if n := a.Line().Length; n > 0 {
			done := bar
			done.Max.X = bar.Min.X + int(float64(bar.Dx())*min(1, float64(a.Cursor())/float64(n)))
			if done.Dx() >= 6 {
				p.box(done, 3, theme.Orange, theme.Orange)
			}
		}
		y += 16
		rows := [][2]string{
			{"Time", clock(a.Cursor()) + " of " + clock(a.Line().Length)},
			{"Frame", fmt.Sprintf("%d at %d fps", a.Cursor()/a.FrameTime(), a.Line().FPS)},
			{"Viseme", orElse(a.Viseme(), "rest")},
			{"Eyes", fmt.Sprintf("%+.2f  %+.2f", a.Face.Eyes.Yaw, a.Face.Eyes.Pitch)},
			{"Head", fmt.Sprintf("%+.2f  %+.2f", a.Head().Yaw, a.Head().Pitch)},
		}
		for i, j := range a.Line().Body {
			if i < len(a.Body) {
				rows = append(rows, [2]string{humanize(j.Joint), fmt.Sprintf("%+.2f  %+.2f  %+.2f", a.Body[i].Yaw, a.Body[i].Pitch, a.Body[i].Roll)})
			}
		}
		for _, r := range rows {
			y = p.pair(x0, x1, y, r[0], r[1], theme.Bright)
		}
	} else if c.problem != "" {
		p.hline(dock.Min.X, dock.Max.X, y, theme.Seam)
		y = p.verdict(x0, x1, y+10, "warning", "Swap refused", theme.Danger)
		p.paragraph(x0+22, x1, y, c.problem, theme.Soft, 8)
	}
}

func orElse(s, empty string) string {
	if s == "" {
		return empty
	}
	return s
}

// shade scales a packed colour: below 1 darker, above 1 towards white.
func shade(c uint32, k float64) color.NRGBA {
	f := func(v uint32) uint8 {
		x := float64(v & 255)
		if k > 1 {
			return uint8(x + (255-x)*(k-1))
		}
		return uint8(x * k)
	}
	return color.NRGBA{R: f(c >> 16), G: f(c >> 8), B: f(c), A: 255}
}

// paintFigure draws a front view of the character: its parts as rounded
// volumes in their colours, eyes and head turned by the gaze, lids, brows
// and mouth from the morph values.
func (e *studio) paintFigure(p painter, r image.Rectangle) {
	c := &e.char
	p.styled(r, style.Style{Fill: style.Brush{Top: style.RGB(0x2a2e32), Bottom: style.RGB(0x1b1e21)}})
	asm := c.ed.Assembly()
	if asm == nil {
		return
	}
	weight := map[string]float64{}
	for _, w := range e.controls() {
		weight[w.Morph] = w.Value
	}
	var head characters.Angles
	var eyes characters.Angles
	if a := c.aud; a != nil {
		head, eyes = a.Head(), a.Face.Eyes
	}
	u := max(4, min(r.Dx()/16, r.Dy()/23))
	cx, top := (r.Min.X+r.Max.X)/2, r.Min.Y+r.Dy()/2-10*u
	hx := cx - int(math.Round(math.Sin(head.Yaw)*float64(2*u)))
	hy := top + u - int(math.Round(math.Sin(head.Pitch)*float64(2*u)))
	slot := c.slotID()
	// part draws a volume lit from above if its slot is worn. The selected
	// slot gets a jade line around it.
	part := func(s string, b image.Rectangle, radius int) {
		worn, ok := asm.Slot(s)
		if !ok && s != slot {
			return
		}
		if s == slot {
			p.box(b.Inset(-3), radius+3, theme.Jade, theme.Jade)
			p.box(b.Inset(-1), radius+1, theme.Coal, theme.Coal)
		}
		if ok {
			tint := partTint(worn.ID)
			p.styled(b, style.Style{Fill: style.Brush{Top: shade(tint, 1.12), Bottom: shade(tint, .82)}, Radius: float64(radius)})
		}
	}
	dot := func(b image.Rectangle, col uint32) { p.box(b, min(b.Dx(), b.Dy())/2, col, col) }

	f := func(v int) float64 { return float64(v) }

	// A soft contact shadow, then the body from the feet up.
	// A box casts no shadow under itself, so this one stands well above it.
	away := image.Pt(0, 40*u)
	p.styled(image.Rect(cx-5*u/2, top+20*u-u/4, cx+5*u/2, top+20*u+u/4).Sub(away), style.Style{Radius: f(u) / 4, Shadow: style.Shadow{Color: color.NRGBA{A: 150}, Offset: away, Blur: f(u)}})
	part("body", image.Rect(cx-3*u, top+7*u, cx+3*u, top+20*u), u)
	if worn, ok := asm.Slot("head"); ok { // the neck
		p.styled(image.Rect(cx-u*3/4, top+5*u, cx+u*3/4, top+8*u), style.Style{Fill: style.Solid(shade(partTint(worn.ID), .72)), Radius: f(u) / 2})
	}
	part("clothing", image.Rect(cx-4*u, top+7*u, cx+4*u, top+15*u), u*3/2)
	hair := int(weight["hair_volume"] * float64(u))
	back := image.Rect(hx-2*u-u/2, hy-u-hair/2, hx+2*u+u/2, hy+3*u)
	part("hair", back, u*2)
	face := image.Rect(hx-2*u, hy, hx+2*u, hy+5*u)
	part("head", face, u*3/2)
	if worn, ok := asm.Slot("hair"); ok { // the fringe, over the forehead
		tint := partTint(worn.ID)
		p.styled(image.Rect(hx-2*u-u/4, hy-u/2-hair/2, hx+2*u+u/4, hy+u), style.Style{Fill: style.Brush{Top: shade(tint, 1.12), Bottom: shade(tint, .95)}, Radius: f(u) * 3 / 4})
	}
	skin := uint32(theme.Steel)
	if worn, ok := asm.Slot("head"); ok {
		skin = partTint(worn.ID)
	}

	// Eyes turn within the head; lids close with blink.
	ex, ey := int(math.Round(eyes.Yaw/1.2*float64(u)/3)), -int(math.Round(eyes.Pitch/1.2*float64(u)/3))
	brow := int(math.Round(weight["brow_up"] * float64(u) / 2))
	blink := weight["blink"]
	for _, side := range []int{-1, 1} {
		at := image.Pt(hx+side*u, hy+u*9/4)
		open := max(1, int(math.Round(float64(u)*(1-blink))))
		eye := image.Rect(at.X-u/2, at.Y-open/2, at.X+u/2, at.Y-open/2+open)
		dot(eye, 0xf5f3ee)
		if open > u/3 {
			d := min(u/2, open)
			dot(image.Rect(at.X-d/2+ex, at.Y-d/2+ey, at.X-d/2+ex+d, at.Y-d/2+ey+d), theme.Coal)
		}
		line := shade(skin, .42)
		p.styled(image.Rect(at.X-u*5/8, at.Y-u-brow, at.X+u*5/8, at.Y-u-brow+max(2, u/6)), style.Style{Fill: style.Solid(line), Radius: max(1, f(u)/12)})
	}
	if worn, ok := asm.Slot("glasses"); ok {
		col := partTint(worn.ID)
		if slot == "glasses" {
			col = theme.Jade
		}
		w := max(2, u/8)
		for _, side := range []int{-1, 1} {
			lens := image.Rect(hx+side*u-u*3/4, hy+u*3/2, hx+side*u+u*3/4, hy+3*u)
			p.styled(lens, style.Style{Border: style.Stroke{Color: style.RGB(col), Width: f(w)}, Radius: f(u) / 2})
		}
		p.fill(image.Rect(hx-u/4, hy+u*9/4-w/2, hx+u/4, hy+u*9/4-w/2+w), col)
	}
	// The mouth opens with aa and oh, narrows with oh and mm and widens
	// with a smile.
	open := max(weight["viseme.aa"], weight["viseme.oh"]*0.8)
	width := float64(u) * (.8 + weight["smile"]*0.5 - weight["viseme.oh"]*0.35 - weight["viseme.mm"]*0.2)
	mh := max(2, u/6) + int(math.Round(open*float64(u)*.8))
	mouth := image.Rect(hx-int(width), hy+u*15/4, hx+int(width), hy+u*15/4+mh)
	p.box(mouth, min(mouth.Dx(), mouth.Dy())/2, 0x5a2526, 0x5a2526)
}
