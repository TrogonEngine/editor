package main

import (
	"fmt"
	"image"
	"math"
	"uuid"
)

// gridStep is the snap interval of a drag, and the step of a key move.
const gridStep = .25

// A drag moves the picked marker across its horizontal plane, snapped to
// the grid. Until release it shows only in the hierarchy, inspector and
// viewport. Release commits one edit, so one undo returns the marker to
// exactly where it was picked, never to a position in between.
type drag struct {
	id     uuid.UUID
	from   vec // local position when picked
	pose   vec // world position when picked
	anchor vec // where the pointer met the marker's plane
	to     vec // snapped local position
}

func snap(v float32) float32 {
	return float32(math.Round(float64(v/gridStep))) * gridStep
}

// grab starts a drag of the selected marker from pt in the viewport.
func (e *studio) grab(pt, size image.Point) {
	if len(e.nodes) == 0 {
		return
	}
	n := e.current()
	anchor, ok := e.view.ground(viewportRect(size), pt, n.pose.Position[1])
	if ok {
		e.drag = &drag{id: n.id, from: n.local, pose: n.pose.Position, anchor: anchor, to: n.local}
	}
}

// dragTo previews the drag with the pointer at pt.
func (e *studio) dragTo(pt, size image.Point) {
	d := e.drag
	if d == nil {
		return
	}
	at, ok := e.view.ground(viewportRect(size), pt, d.pose[1])
	if !ok {
		return
	}
	to := d.from.Add(at.Sub(d.anchor))
	to[0], to[1], to[2] = snap(to[0]), d.from[1], snap(to[2])
	if to == d.to {
		return
	}
	d.to = to
	for i := range e.nodes {
		if n := &e.nodes[i]; n.id == d.id {
			n.local = to
			n.pose.Position = d.pose.Add(to.Sub(d.from))
		}
	}
	e.status = fmt.Sprintf("Moving    /    X %.2f   Z %.2f    /    Snap %.2f m    /    Esc cancels", to[0], to[2], gridStep)
	e.redraw()
}

// release ends the drag with one edit, or none if the marker is back where
// it started.
func (e *studio) release() {
	d := e.drag
	if d == nil {
		return
	}
	e.drag = nil
	var err error
	if d.to != d.from {
		err = e.place(d.id, d.to)
		e.status = fmt.Sprintf("Moved marker    /    X %.2f   Z %.2f", d.to[0], d.to[2])
	}
	if err != nil {
		e.status = err.Error()
	}
	e.refresh(d.id)
	e.remember()
	e.redraw()
}
