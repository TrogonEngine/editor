package studio

import (
	"fmt"
	"image"
	"slices"

	theme "github.com/trogonengine/ui/style/studio"
)

func (e *studio) toggleSettings() {
	if e.apply == nil || e.play != nil || e.design.live != nil || e.drag != nil || e.design.button {
		return
	}
	e.panelOpen = !e.panelOpen
	e.ctrl, e.design.mods, e.design.held = false, 0, 0
	e.buttons = e.buttons[:0]
	e.painted = image.Point{}
	if !e.prefsFailed {
		e.prefsMessage = ""
	}
}

func durationLabel(seconds int) string {
	if seconds >= 3600 {
		return fmt.Sprintf("%d h", seconds/3600)
	}
	if seconds >= 60 {
		return fmt.Sprintf("%d min", seconds/60)
	}
	return fmt.Sprintf("%d sec", seconds)
}

func (e *studio) paintSettings(p painter) {
	p.fill(image.Rectangle{Max: p.size}, theme.Edge)
	const width, height = 788, 496
	x, y := (p.size.X-width)/2, (p.size.Y-height)/2
	right, bottom, split := x+width, y+height, x+212
	p.box(image.Rect(x, y, right, bottom), 12, theme.Rail, theme.Bevel)
	p.vline(split, y+1, bottom-1, theme.Seam)
	p.icon("settings", x+31, y+35, 20, theme.Jade)
	p.text(image.Rect(x+52, y, x+200, y+70), "Settings", 18, theme.Bright, true)
	pages := []struct{ label, icon string }{
		{"Saving & recovery", "save"}, {"Studio updates", "refresh"}, {"Editing", "grid-snap"},
	}
	for i, page := range pages {
		top := y + 82 + i*46
		r := image.Rect(x+12, top, split-12, top+40)
		on := e.page == i
		tint, fg := uint32(theme.Quiet), uint32(theme.Soft)
		if on {
			p.box(r, 6, theme.Selected, theme.Selected)
			tint, fg = theme.Jade, theme.Bright
		} else if p.over(r) {
			p.box(r, 6, theme.Steel, theme.Steel)
		}
		p.icon(page.icon, r.Min.X+20, top+20, 16, tint)
		p.text(image.Rect(r.Min.X+38, top, r.Max.X-4, top+40), page.label, theme.Body, fg, on)
		p.register(r, button{field: "settings/" + page.icon, do: func() { e.page = i }})
	}
	left, edge := split+26, right-26
	p.text(image.Rect(left, y, edge-36, y+70), pages[e.page].label, 18, theme.Bright, true)
	p.hline(split+1, right-1, y+70, theme.Seam)
	close := image.Rect(edge-24, y+20, edge+6, y+50)
	if p.over(close) {
		p.box(close, 5, theme.Raised, theme.Raised)
	}
	p.icon("close", edge-9, y+35, 16, theme.Soft)
	p.register(close, button{field: "settings/close", do: e.toggleSettings})
	mid := y + 106
	row := func(name, info string, enabled bool) int {
		cy := mid
		if cy > y+106 {
			p.hline(left, edge, cy-35, theme.Seam)
		}
		mid += 70
		c := uint32(theme.Bright)
		if !enabled {
			c = theme.Quiet
		}
		p.text(image.Rect(left, cy-22, edge-144, cy), name, theme.Body, c, true)
		p.text(image.Rect(left, cy, edge-144, cy+22), info, theme.Small, theme.Quiet, false)
		return cy
	}
	opts := e.options()
	toggle := func(id, name, info string, value *bool, enabled bool) {
		cy := row(name, info, enabled)
		r := image.Rect(left, cy-24, edge, cy+24)
		bg, fg, knob := uint32(theme.Raised), uint32(theme.Soft), edge-31
		if *value {
			bg, fg, knob = theme.Jade, theme.Coal, edge-11
		}
		if !enabled {
			bg, fg = theme.Steel, theme.Quiet
		} else {
			if p.over(r) {
				p.box(image.Rect(edge-46, cy-15, edge+4, cy+15), 14, theme.Bevel, theme.Bevel)
			}
			p.register(r, button{field: "settings/" + id, do: func() { *value = !*value; e.change(opts) }})
		}
		p.box(image.Rect(edge-42, cy-11, edge, cy+11), 11, bg, bg)
		p.box(image.Rect(knob-8, cy-8, knob+8, cy+8), 8, fg, fg)
	}
	step := func(id, name, info string, value *int, allowed []int, label string, enabled bool) {
		cy := row(name, info, enabled)
		i := slices.Index(allowed, *value)
		r := image.Rect(edge-130, cy-16, edge, cy+16)
		p.box(r, 6, theme.Coal, theme.Bevel)
		c := uint32(theme.Bright)
		if !enabled {
			c = theme.Quiet
		}
		p.put(r, label, theme.Small, c, true, alignMid)
		for j, icon := range []string{"minus", "add"} {
			next := i + 2*j - 1
			b := image.Rect(r.Min.X+98*j, cy-16, r.Min.X+98*j+32, cy+16)
			tint := uint32(theme.Bevel)
			if enabled && next >= 0 && next < len(allowed) {
				tint = theme.Soft
				if p.over(b) {
					p.box(b.Inset(2), 4, theme.Raised, theme.Raised)
					tint = theme.Bright
				}
				p.register(b, button{field: "settings/" + id + "/" + icon, do: func() { *value = allowed[next]; e.change(opts) }})
			}
			p.icon(icon, b.Min.X+16, cy, 14, tint)
		}
	}
	switch e.page {
	case 0:
		toggle("autosave", "Autosave", "Save edits across all open views after a pause.", &opts.Autosave, true)
		step("save-time", "Save interval", "Start the timer with the first unsaved change.", &opts.SaveSeconds, intervals, durationLabel(opts.SaveSeconds), opts.Autosave)
		toggle("restore", "Restore session", "Reopen the active scene, selections and unsaved edits.", &opts.RestoreSession, true)
		p.box(image.Rect(left, mid-14, edge, mid+46), 6, theme.Coal, theme.Seam)
		p.icon("save", left+22, mid+16, 16, theme.Jade)
		p.text(image.Rect(left+44, mid-5, edge-8, mid+15), "Studio always saves before an automatic restart.", theme.Small, theme.Soft, true)
		p.text(image.Rect(left+44, mid+15, edge-8, mid+36), "If a file cannot be saved, the current window stays open.", theme.Small, theme.Quiet, false)
	case 1:
		toggle("update", "Automatic updates", "Check for new Studio releases and prepare them.", &opts.AutoUpdate, true)
		step("check-time", "Check interval", "Check on launch and repeat while Studio is open.", &opts.CheckMinutes, checkMinutes, durationLabel(opts.CheckMinutes*60), opts.AutoUpdate)
		toggle("restart", "Restart when idle", "Turn off to apply compiled changes on the next launch.", &opts.AutoRestart, opts.AutoUpdate)
		step("idle-time", "Idle time", "Wait for uninterrupted inactivity before restarting.", &opts.RestartSeconds, intervals, durationLabel(opts.RestartSeconds), opts.AutoUpdate && opts.AutoRestart)
		toggle("live", "Live reload", "Apply theme and tool changes without restarting.", &opts.LiveReload, true)
	case 2:
		toggle("snap", "Snap to grid", "Align markers to the grid while dragging in 2D or 3D.", &opts.GridSnap, true)
		step("move", "Move step", "Set the distance for arrow keys and grid snapping.", &opts.MoveCM, distances, fmt.Sprintf("%d cm", opts.MoveCM), true)
		step("orbit", "Orbit speed", "Adjust how quickly the camera turns in 3D.", &opts.OrbitPercent, speeds, fmt.Sprintf("%d%%", opts.OrbitPercent), true)
		toggle("hints", "Shortcut hints", "Show keyboard shortcuts in the status bar.", &opts.ShortcutHints, true)
	}
	p.hline(split+1, right-1, bottom-70, theme.Seam)
	p.button(image.Rect(x+24, bottom-52, split-24, bottom-20), action{label: "Reset all settings"}, button{field: "settings/reset", do: func() { e.change(DefaultSettings()) }})
	message, tint := e.prefsMessage, uint32(theme.Jade)
	if e.prefsFailed {
		tint = theme.Danger
	} else if message == "" {
		message, tint = "Changes are saved automatically for this user.", theme.Quiet
	}
	p.text(image.Rect(left, bottom-70, edge-106, bottom), message, theme.Small, tint, false)
	p.button(image.Rect(edge-88, bottom-52, edge, bottom-20), action{label: "Done", primary: true}, button{field: "settings/done", do: e.toggleSettings})
}
