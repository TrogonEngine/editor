package studio

import (
	"cmp"
	"fmt"
	"image"
	"slices"
	"strings"

	"github.com/trogonengine/core/contracts/platform"
	theme "github.com/trogonengine/ui/style/studio"
)

// AccessibilitySnapshot describes the visible Studio window and its
// controls in keyboard order, followed by embedded Screen widgets in tree
// order. Coordinates use logical points. The recipient
// owns Controls and may retain the snapshot after the callback returns.
type AccessibilitySnapshot struct {
	// Revision identifies this paint for an optional activation request.
	Revision      uint64
	Title, Status string
	Size          image.Point
	Controls      []AccessibleControl
}

// AccessibleControl describes a visible control. ID remains stable
// when a control moves. Name is the full label before any ellipsis.
type AccessibleControl struct {
	ID, Role, Name, Value, Shortcut string
	Bounds                          image.Rectangle
	Disabled, Selected, Focused     bool
	// ReadOnly controls describe local widgets and accept no remote actions.
	ReadOnly bool
}

type accessibility struct {
	publish  func(AccessibilitySnapshot)
	actions  *AccessibilityActions
	revision uint64
	inactive bool
	focus    string
	shift    bool
	order    []int
}

// controlID identifies actions independently of scroll position, scale,
// changing values and the order in which controls were painted.
func (e *studio) controlID(b button) string {
	switch {
	case b.field != "" && b.role == "listitem":
		return "row/" + b.field
	case b.field != "":
		if b.step != 0 {
			return fmt.Sprintf("%s/%d", b.field, b.step)
		}
		return b.field
	case b.extend != nil:
		return "extension/" + b.extend.ID
	case b.key != 0:
		return fmt.Sprintf("key/%d/%t/%s", b.key, b.ctrl, b.name)
	case b.do == nil && b.index >= 0 && b.index < len(e.nodes):
		return "node/" + e.nodes[b.index].id.String()
	}
	return "row/" + b.name
}

// Sort by visual position without changing the pointer's hit priority.
// The toolbar is drawn last and receives keyboard focus first.
func (e *studio) controlOrder() {
	a := &e.access
	a.order = a.order[:0]
	if e.conflict != nil {
		return
	}
	for i, b := range e.buttons {
		if e.recording != nil && b.key != keyPlay && b.key != platform.KeyEscape {
			continue
		}
		if e.char.draft != nil && !strings.HasPrefix(b.field, "dialogue/") {
			continue
		}
		if !b.bounds.Empty() && b.bounds.In(image.Rectangle{Max: e.size}) {
			a.order = append(a.order, i)
		}
	}
	slices.SortStableFunc(a.order, func(i, j int) int {
		x, y := e.buttons[i].bounds, e.buttons[j].bounds
		return cmp.Or(cmp.Compare(x.Min.Y+x.Max.Y, y.Min.Y+y.Max.Y), cmp.Compare(x.Min.X, y.Min.X))
	})
}

func (e *studio) focusedControl() int {
	return slices.IndexFunc(e.access.order, func(i int) bool {
		b := e.buttons[i]
		return !b.disabled && e.controlID(b) == e.access.focus
	})
}

func (e *studio) moveFocus(from, dir int) {
	a := &e.access
	a.focus = ""
	n := len(a.order)
	for range n {
		from = (from + dir + n) % n
		b := e.buttons[a.order[from]]
		if !b.disabled {
			a.focus = e.controlID(b)
			break
		}
	}
	e.painted = image.Point{}
}

func (e *studio) leaveControls() {
	if e.access.focus != "" {
		e.access.focus = ""
		e.painted = image.Point{}
	}
}

// Ctrl+Enter enters control navigation. Elsewhere Tab still selects the
// next entity, and the arrows keep their scene and text editing meanings.
func (e *studio) controlKey(key platform.Key, ctrl, shift bool) bool {
	enter := key == platform.KeyEnter || key == platform.KeyNumpadEnter
	if e.access.focus == "" && !(ctrl && enter) {
		return false
	}
	if e.drag != nil || e.recording != nil || e.conflict != nil || e.char.draft != nil ||
		e.panelOpen && (e.draft != nil && e.draft.input != nil || e.searching && !e.picking()) ||
		e.design.on && !e.panelOpen && (e.design.button || e.design.live != nil || e.design.shown().App.Window().TextInputFocused()) {
		e.leaveControls()
		return false
	}
	if ctrl && enter {
		if e.access.focus != "" {
			e.leaveControls()
		} else {
			if e.picking() {
				e.searching = false
			}
			e.controlOrder()
			e.moveFocus(-1, 1)
		}
		return true
	}
	if ctrl || key == keyPlay {
		e.leaveControls()
		return false
	}
	e.controlOrder()
	at := e.focusedControl()
	if at < 0 {
		e.leaveControls()
		return true
	}
	switch {
	case key == platform.KeyEscape:
		e.leaveControls()
	case key == platform.KeyUp || key == platform.KeyLeft || key == platform.KeyTab && shift:
		e.moveFocus(at, -1)
	case key == platform.KeyDown || key == platform.KeyRight || key == platform.KeyTab:
		e.moveFocus(at, 1)
	case enter:
		// A queued repeat must never invoke an old closure after a
		// different action has changed the view or document.
		if e.painted.X == 0 {
			return true
		}
		e.invokeControl(e.buttons[e.access.order[at]], e.access.focus)
	}
	// Other unmodified keys, especially Delete, must not edit the
	// underlying scene while focus belongs to a control.
	return true
}

func (e *studio) paintAccess(p painter) {
	a := &e.access
	if a.focus == "" && a.publish == nil {
		return
	}
	e.controlOrder()
	if a.focus != "" {
		if at := e.focusedControl(); at >= 0 {
			b := e.buttons[a.order[at]]
			outline(p.fill, b.bounds, theme.Coal, 3)
			outline(p.fill, b.bounds.Inset(1), theme.Jade, 2)
		} else {
			a.focus = ""
		}
	}
	if a.publish == nil {
		return
	}
	e.publishAccess(p.size)
}

// Also used after a partial repaint of the embedded Screen window.
func (e *studio) publishAccess(size image.Point) {
	a := &e.access
	a.revision++
	s := AccessibilitySnapshot{Revision: a.revision, Size: size, Status: e.status}
	var designer bool
	switch {
	case e.panelOpen && e.draft != nil:
		s.Title, s.Status = "Project settings", e.draft.message
	case e.panelOpen:
		s.Title, s.Status = "Studio settings", e.prefsMessage
	case e.char.draft != nil:
		s.Title, s.Status = "Edit dialogue", e.char.draft.problem
		if e.char.draft.index < 0 {
			s.Title = "New dialogue"
		}
	case e.conflict != nil:
		s.Title = "Resolve scene conflict"
	case e.recording != nil:
		s.Title = "Record route"
	case e.design.on:
		designer = true
		s.Title, s.Status = "Screen", ""
		if e.design.live != nil {
			s.Title = "Screen preview"
		}
	case e.char.on && e.play == nil && e.char.rig != nil:
		s.Title = "Edit rig / " + e.char.slotID() + " / " + e.char.rig.joint
	case e.char.on && e.play == nil && e.char.pose != nil:
		v := e.char.pose
		s.Title = v.title() + " / " + v.sample.Line().ID + " / " + v.name()
	case e.char.on && e.play == nil && e.char.clips != nil:
		s.Title = "Motion clips"
	default:
		s.Title = views[e.viewIndex()].name
	}
	s.Controls = make([]AccessibleControl, 0, len(a.order))
	for _, i := range a.order {
		b := e.buttons[i]
		id := e.controlID(b)
		role := b.role
		if role == "" {
			role = "button"
		}
		s.Controls = append(s.Controls, AccessibleControl{ID: id, Name: b.name, Role: role, Value: b.value, Shortcut: b.shortcut, Bounds: b.bounds, Disabled: b.disabled, Selected: b.selected, Focused: id == a.focus || b.editing})
	}
	if designer {
		e.appendDesignerAccess(&s)
	}
	a.publish(s)
}

var fieldWords = strings.NewReplacer("/", " ", "-", " ")

func stepName(axis, field string, i int) string {
	name := "Position " + axis
	if axis == "" {
		name = humanize(fieldWords.Replace(field))
	}
	return stepLabel(name, i)
}

func stepLabel(name string, i int) string {
	return []string{"Decrease ", "Increase "}[i] + name
}
