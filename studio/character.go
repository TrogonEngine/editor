package studio

import (
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/trogonengine/characters"
	"github.com/trogonengine/core"
	"github.com/trogonengine/core/contracts/platform"
	"github.com/trogonengine/core/contracts/world"
	"github.com/trogonengine/editor/character"
	"github.com/trogonengine/editor/document"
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
		e.status = err.Error()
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
	return fmt.Sprintf("%s %s    /    %s / %s    /    Space pause   Left / Right one frame   Home restart   F5 stop",
		state, a.Line().ID, clock(a.Cursor()), clock(a.Line().Length))
}

func clock(d time.Duration) string { return fmt.Sprintf("%.3f s", d.Seconds()) }

// partTint colours a part by its ID, so a swap shows.
func partTint(id string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(id))
	palette := []uint32{0x8fd19e, 0xf2c94c, 0xb3a8f0, 0x92baff, 0xff9988, 0x56e0cf, 0xd9a066}
	return palette[h.Sum32()%uint32(len(palette))]
}

// paintCharacter draws the slots, the figure, the inspector and the
// dialogue panel.
func (e *studio) paintCharacter(p painter, size image.Point) {
	c := &e.char
	w, h := size.X, size.Y
	pre := c.ed.Preset()
	asm := c.ed.Assembly()

	// Slots, then the selected slot's library parts.
	p.fill(image.Rect(0, 57, 221, h-56), rail)
	p.heading(6, 77, fmt.Sprintf("SLOTS    /    %s", pre.ID))
	slot := c.slotID()
	y := 108
	for i, s := range pre.Rig.Slots {
		r := image.Rect(10, y, 211, y+28)
		name := "none"
		if asm != nil {
			if part, ok := asm.Slot(s.ID); ok {
				_, name, _ = character.SplitPart(part.ID)
			}
		}
		fg, bg := uint32(white), uint32(rail)
		if i == c.slot {
			fg, bg = cyan, 0x14393e
			p.fill(image.Rect(7, y, 10, y+28), cyan)
		}
		p.text(r, fmt.Sprintf("%-9s %s", s.ID, name), 13, fg, bg, i == c.slot)
		e.buttons = append(e.buttons, button{bounds: r, field: "slot/" + s.ID, do: func() { c.slot, c.problem = i, "" }})
		y += 30
	}
	y += 10
	p.heading(6, y, "PARTS    /    [ ]   Del none")
	y += 30
	cands, err := c.ed.Candidates(slot)
	if err != nil {
		p.text(image.Rect(10, y, 211, y+22), err.Error(), 10, orange, rail, false)
	}
	current := ""
	if asm != nil {
		if part, ok := asm.Slot(slot); ok {
			current = part.ID
		}
	}
	for i, cand := range cands {
		if y > h-120 {
			break
		}
		label := "none"
		if cand.ID != "" {
			label = strings.TrimPrefix(cand.ID, pre.Library+"/")
		}
		fg := uint32(muted)
		switch {
		case cand.ID == current:
			fg, label = cyan, "> "+label
		case c.problem != "" && c.pick[slot] == i:
			fg = 0xff6b6b
		}
		r := image.Rect(10, y, 211, y+24)
		p.text(r, label, 11, fg, rail, cand.ID == current)
		if e.play == nil {
			e.buttons = append(e.buttons, button{bounds: r, field: "part/" + cand.ID, do: func() {
				c.pick[slot] = i
				if err := e.swapPart(slot, cand.ID); err != nil {
					e.status = err.Error()
				}
			}})
		}
		y += 26
	}
	if e.play == nil {
		p.button(13, h-98, 194, "Next part           ]", platform.KeyRightBracket, false, cyan, field)
	}

	e.paintFigure(p, e.viewRect(size))

	// Inspector: the selected slot's part and the morph controls.
	x := w - 221
	p.fill(image.Rect(x-12, 57, w, h-56), rail)
	p.heading(x, 77, "INSPECTOR")
	if asm == nil {
		p.text(image.Rect(x, 104, w-12, 126), "NOT ASSEMBLED", 12, orange, rail, true)
		lines := wrap(fmt.Sprint(c.ed.Problem()), 30)
		for i, part := range lines[:min(6, len(lines))] {
			p.text(image.Rect(x, 128+18*i, w-12, 146+18*i), part, 10, muted, rail, false)
		}
		return
	}
	attach := "skinned"
	for _, s := range pre.Rig.Slots {
		if s.ID == slot && s.Attach != "" {
			attach = "on " + s.Attach
		}
	}
	part, worn := asm.Slot(slot)
	p.text(image.Rect(x, 104, w-12, 130), slot+"    "+attach, 14, white, rail, true)
	info := "empty"
	if worn {
		info = part.ID
	}
	p.text(image.Rect(x, 130, w-12, 152), info, 10, muted, rail, false)
	if worn {
		p.text(image.Rect(x, 150, w-12, 172), part.Rights, 10, muted, rail, false)
	}
	p.heading(x, 180, "MORPHS    /    M   - / +")
	ws := e.controls()
	c.morph = max(0, min(c.morph, len(ws)-1))
	for i, wt := range ws {
		y := 210 + 28*i
		if y > h-150 {
			break
		}
		fg := uint32(white)
		if i == c.morph {
			fg = cyan
		}
		p.text(image.Rect(x, y, x+140, y+26), fmt.Sprintf("%-11s %.2f", wt.Morph, wt.Value), 12, fg, rail, i == c.morph)
		if e.play == nil {
			for j, dir := range []float64{-1, 1} {
				b := image.Rect(x+144+30*j, y, x+170+30*j, y+26)
				p.fill(b, line)
				p.text(b.Inset(1), []string{"-", "+"}[j], 13, white, field, true)
				e.buttons = append(e.buttons, button{bounds: b, field: "morph/" + wt.Morph, step: int(dir), do: func() {
					c.morph = i
					if err := e.nudgeMorph(dir); err != nil {
						e.status = err.Error()
					}
				}})
			}
		}
	}

	e.paintDialogue(p, size)
}

// paintDialogue draws the lines and the running audition beside the view.
func (e *studio) paintDialogue(p painter, size image.Point) {
	c := &e.char
	pre := c.ed.Preset()
	h := size.Y
	x0 := e.viewRect(size).Max.X
	p.fill(image.Rect(x0, 57, size.X-233, h-56), rail)
	p.fill(image.Rect(x0, 57, x0+1, h-56), line)
	x, x1 := x0+12, size.X-245
	p.heading(x, 77, fmt.Sprintf("DIALOGUE    /    %d", len(pre.Lines)))
	y := 104
	for i, l := range pre.Lines {
		r := image.Rect(x, y, x1, y+24)
		fg := uint32(white)
		if i == c.line {
			fg = cyan
		}
		p.text(r, l.ID+"    "+clock(l.Length), 12, fg, rail, i == c.line)
		if e.play == nil {
			e.buttons = append(e.buttons, button{bounds: r, field: "line/" + l.ID, do: func() { c.line = i }})
		}
		y += 26
	}
	if len(pre.Lines) > 0 {
		l := pre.Lines[min(c.line, len(pre.Lines)-1)]
		text := wrap(`"`+l.Text+`"`, 34)
		for _, part := range text[:min(3, len(text))] {
			p.text(image.Rect(x, y, x1, y+20), part, 11, muted, rail, false)
			y += 20
		}
	}
	y += 10
	if a := c.aud; a != nil {
		p.heading(x, y, "AUDITION    /    a copy")
		rows := []string{
			fmt.Sprintf("cursor   %s / %s", clock(a.Cursor()), clock(a.Line().Length)),
			fmt.Sprintf("frame    %d at %d fps", a.Cursor()/a.FrameTime(), a.Line().FPS),
			"viseme   " + orElse(a.Viseme(), "rest"),
			fmt.Sprintf("eyes     %+.2f  %+.2f", a.Face.Eyes.Yaw, a.Face.Eyes.Pitch),
			fmt.Sprintf("head     %+.2f  %+.2f    body + gaze", a.Head().Yaw, a.Head().Pitch),
		}
		for i, j := range a.Line().Body {
			if i < len(a.Body) {
				rows = append(rows, fmt.Sprintf("body %s    %+.2f  %+.2f  %+.2f", j.Joint, a.Body[i].Yaw, a.Body[i].Pitch, a.Body[i].Roll))
			}
		}
		for i, r := range rows {
			p.text(image.Rect(x, y+26+20*i, x1, y+46+20*i), r, 11, white, rail, false)
		}
	} else if c.problem != "" {
		p.text(image.Rect(x, y, x1, y+22), "SWAP REFUSED", 12, orange, rail, true)
		lines := wrap(c.problem, 34)
		for i, part := range lines[:min(6, len(lines))] {
			p.text(image.Rect(x, y+24+18*i, x1, y+42+18*i), part, 10, muted, rail, false)
		}
	}
	if e.play == nil {
		p.button(x, h-100, x1-x, "Audition line      F5", keyPlay, false, ink, orange)
	}
}

func orElse(s, empty string) string {
	if s == "" {
		return empty
	}
	return s
}

// paintFigure draws a front view of the character: its parts as blocks
// in their colours, eyes and head turned by the gaze, lids, brows and
// mouth from the morph values.
func (e *studio) paintFigure(p painter, r image.Rectangle) {
	c := &e.char
	p.fill(r, ink)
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
	u := max(4, min(r.Dx()/16, r.Dy()/22))
	cx, top := (r.Min.X+r.Max.X)/2, r.Min.Y+r.Dy()/2-11*u
	hx := cx - int(math.Round(math.Sin(head.Yaw)*float64(2*u)))
	hy := top + 2*u - int(math.Round(math.Sin(head.Pitch)*float64(2*u)))
	slot := c.slotID()
	tint := func(s string) (uint32, bool) {
		part, ok := asm.Slot(s)
		col := partTint(part.ID)
		if s == slot && !ok {
			return line, true
		}
		return col, ok
	}
	outline := func(b image.Rectangle, s string) {
		if s == slot {
			p.fill(b.Inset(-2), cyan)
		}
	}
	if col, ok := tint("body"); ok {
		b := image.Rect(cx-3*u, top+8*u, cx+3*u, top+20*u)
		outline(b, "body")
		p.fill(b, col)
	}
	if col, ok := tint("clothing"); ok {
		b := image.Rect(cx-3*u-u/2, top+8*u, cx+3*u+u/2, top+15*u)
		outline(b, "clothing")
		p.fill(b, col)
	}
	face := image.Rect(hx-2*u, hy, hx+2*u, hy+5*u)
	skin, ok := tint("head")
	if ok {
		outline(face, "head")
		p.fill(face, skin)
	}
	if col, ok := tint("hair"); ok {
		b := image.Rect(hx-2*u-u/3, hy-u-int(weight["hair_volume"]*float64(u)), hx+2*u+u/3, hy+u/2)
		outline(b, "hair")
		p.fill(b, col)
	}
	// Eyes turn within the head; lids close with blink.
	ex, ey := int(math.Round(eyes.Yaw/1.2*float64(u)/2)), -int(math.Round(eyes.Pitch/1.2*float64(u)/2))
	brow := int(math.Round(weight["brow_up"] * float64(u) / 2))
	for _, side := range []int{-1, 1} {
		eye := image.Rect(hx+side*u-u/2, hy+3*u/2, hx+side*u+u/2, hy+5*u/2)
		p.fill(eye, white)
		p.fill(image.Rect(eye.Min.X+u/3+ex, eye.Min.Y+u/3+ey, eye.Min.X+2*u/3+ex, eye.Min.Y+2*u/3+ey), ink)
		if lid := int(math.Round(weight["blink"] * float64(u))); lid > 0 {
			p.fill(image.Rect(eye.Min.X, eye.Min.Y, eye.Max.X, eye.Min.Y+lid), skin)
		}
		p.fill(image.Rect(eye.Min.X, eye.Min.Y-u/3-brow, eye.Max.X, eye.Min.Y-u/6-brow), ink)
	}
	if col, ok := tint("glasses"); ok {
		b := image.Rect(hx-2*u, hy+2*u-1, hx+2*u, hy+2*u+2)
		outline(b, "glasses")
		p.fill(b, col)
	}
	// The mouth opens with aa and oh, narrows with oh and mm and widens
	// with a smile.
	open := max(weight["viseme.aa"], weight["viseme.oh"]*0.8)
	width := float64(u) * (1 + weight["smile"]*0.6 - weight["viseme.oh"]*0.4 - weight["viseme.mm"]*0.2)
	mh := 2 + int(math.Round(open*float64(u)))
	p.fill(image.Rect(hx-int(width), hy+7*u/2, hx+int(width), hy+7*u/2+mh), 0x6b1f2a)
}

// characterTitle is the preset's file name for the title bar.
func (c *characterView) title() string {
	t := filepath.Base(c.ed.Path())
	if c.ed.Dirty() {
		t = "*  " + t
	}
	return t
}
