package studio

import (
	"fmt"
	"image"
	"slices"
	"strconv"

	"github.com/trogonengine/editor/map2d"
	theme "github.com/trogonengine/ui/style/studio"
)

// Hold selection is UI state. Only changing an input, duration or list
// records a document edit. Always read the latest route before a change.
func (e *studio) editRoute(field string, dir int) {
	if !e.flat || e.play != nil || e.conflict != nil || e.current().role != map2d.Player {
		return
	}
	d := e.scene.Document
	r, err := map2d.ReadRoute(d)
	if err != nil {
		e.fail(err)
		return
	}
	at := min(e.holdIndex, len(r)-1)
	next := at
	switch field {
	case "hold":
		e.holdIndex = (at + dir + len(r)) % len(r)
		return
	case "ticks":
		r[at].Ticks += dir
	case "input":
		i := slices.Index(routeInputs, r[at].Input)
		r[at].Input = routeInputs[(i+dir+len(routeInputs))%len(routeInputs)]
	case "insert":
		if len(r) >= map2d.MaxHolds {
			return
		}
		next++
		r = slices.Insert(r, next, map2d.Hold{Ticks: 60})
	case "remove":
		if len(r) == 1 {
			return
		}
		r = slices.Delete(r, at, at+1)
		next = min(at, len(r)-1)
	default:
		return
	}
	if err := map2d.SetRoute(d, r); err != nil {
		e.fail(err)
		return
	}
	e.holdIndex = next
	e.status = fmt.Sprintf("Edited route    /    %d ticks", r.Len())
	e.remember()
}

var routeInputs = []map2d.Input{
	0, map2d.Left, map2d.Right,
	map2d.Jump, map2d.Left | map2d.Jump, map2d.Right | map2d.Jump,
	map2d.Drop, map2d.Left | map2d.Drop, map2d.Right | map2d.Drop,
}

var routeNames = [...]string{
	0: "Wait", map2d.Left: "Left", map2d.Right: "Right",
	map2d.Jump: "Jump", map2d.Left | map2d.Jump: "Left + jump", map2d.Right | map2d.Jump: "Right + jump",
	map2d.Drop: "Drop", map2d.Left | map2d.Drop: "Left + drop", map2d.Right | map2d.Drop: "Right + drop",
}

func (e *studio) paintRoute(p painter, dock image.Rectangle, y int) int {
	r, err := map2d.ReadRoute(e.scene.Document)
	if err != nil {
		p.paragraph(dock.Min.X+pad, dock.Max.X-pad, y, err.Error(), theme.Danger, 3)
		return y + 60
	}
	e.holdIndex = min(e.holdIndex, len(r)-1)
	h := r[e.holdIndex]
	y = p.section(dock, y, "Play route", fmt.Sprintf("%d ticks at 60 Hz", r.Len()))
	x0, x1 := dock.Min.X+pad, dock.Max.X-pad
	makeButton := func(field string, dir int) button {
		return button{field: "route/" + field, step: dir, do: func() { e.editRoute(field, dir) }}
	}
	row := func(field, label, value string) {
		x := x0 + (x1-x0)/3
		p.text(image.Rect(x0, y, x, y+ctlH), label, theme.Small, theme.Quiet, false)
		pair := [2]button{makeButton(field, -1), makeButton(field, 1)}
		p.stepper(image.Rect(x, y, x1, y+ctlH), "", value, 0, &pair)
		y += ctlH + 3
	}
	row("hold", "Hold", fmt.Sprintf("%d of %d", e.holdIndex+1, len(r)))
	row("input", "Input", routeNames[h.Input])
	row("ticks", "Ticks", strconv.Itoa(h.Ticks))
	mid := (x0 + x1) / 2
	p.button(image.Rect(x0, y, mid-2, y+ctlH), action{label: "Insert hold", off: len(r) == map2d.MaxHolds}, makeButton("insert", 1))
	p.button(image.Rect(mid+2, y, x1, y+ctlH), action{label: "Remove", off: len(r) == 1}, makeButton("remove", -1))
	y += ctlH + 4
	p.button(image.Rect(x0, y, x1, y+ctlH), action{icon: "play", label: "Record route"}, button{field: "route/record", do: e.recordRoute})
	y += ctlH + 4
	pinned := e.compare.scene == e.scene && e.compare.base != nil
	label := "Pin route"
	if pinned {
		label = "Replace base"
	}
	p.button(image.Rect(x0, y, mid-2, y+ctlH), action{label: label}, button{field: "route/base", do: e.pinRoute})
	p.button(image.Rect(mid+2, y, x1, y+ctlH), action{label: "Compare", off: !pinned}, button{field: "route/compare", do: e.compareRoute})
	return y + ctlH + 8
}
