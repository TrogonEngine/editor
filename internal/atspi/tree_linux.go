package atspi

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"github.com/godbus/dbus/v5"
	"github.com/trogonengine/editor/studio"
)

// Wire layouts from at-spi2-core's Accessible and Cache interfaces.
type ref struct {
	Name string
	Path dbus.ObjectPath
}
type item struct {
	Ref, App, Parent ref
	Index, Count     int32
	Interfaces       []string
	Name             string
	Role             uint32
	Description      string
	State            []uint32
}

// The exported subtree also covers read-only widgets. Only objects that
// advertised Action in this snapshot may accept its calls or properties.
func (x item) hasAction() bool {
	return x.Parent.Path == window && slices.Contains(x.Interfaces, action)
}

type tree struct {
	revision uint64
	items    []item
	controls []studio.AccessibleControl
	index    map[dbus.ObjectPath]int
}

func same(a, b studio.AccessibilitySnapshot) bool {
	return a.Title == b.Title && a.Status == b.Status && slices.Equal(a.Controls, b.Controls)
}

func clean(s string) string { return strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), "�") }

var roles = map[string]uint32{"slider": 51, "switch": 7, "combobox": 11, "listitem": 32, "option": 32, "tab": 37, "textbox": 79, "searchbox": 79}
var roleNames = map[uint32]string{51: "slider", 7: "check box", 11: "combo box", 23: "frame", 32: "list item", 37: "page tab", 43: "push button", 75: "application", 79: "entry"}

// AT-SPI states are indexed by bit number in an array of 32-bit words.
const (
	active     = 1 << 1
	checked    = 1 << 4
	editable   = 1 << 7
	enabled    = 1 << 8
	focusable  = 1 << 11
	focused    = 1 << 12
	selectable = 1 << 22
	selected   = 1 << 23
	sensitive  = 1 << 24
	showing    = 1 << 25
	visible    = 1 << 30
)

func (b *bridge) build(s studio.AccessibilitySnapshot) *tree {
	app := ref{b.name, root}
	frame := ref{b.name, window}
	t := &tree{revision: s.Revision, controls: s.Controls, index: map[dbus.ObjectPath]int{root: 0, window: 1}}
	t.items = make([]item, 2, 2+len(s.Controls))
	t.items[0] = item{app, app, b.desktop, -1, 1, []string{accessible, application}, "Trogon Studio", 75, "", []uint32{enabled | sensitive | showing | visible, 0}}
	t.items[1] = item{frame, app, app, 0, int32(len(s.Controls)), []string{accessible}, clean("Trogon Studio " + s.Title), 23, clean(s.Status), []uint32{enabled | sensitive | showing | visible, 0}}
	for i, c := range s.Controls {
		// Hash arbitrary user IDs into fixed-size, valid, stable object paths.
		path := base + dbus.ObjectPath(fmt.Sprintf("/ctrl_%x", sha256.Sum256([]byte(c.ID))))
		role := roles[c.Role]
		if role == 0 {
			role = 43
		}
		state := uint32(showing | visible)
		if !c.Disabled {
			state |= enabled | sensitive | focusable
		}
		if c.Focused {
			state |= focused
			t.items[1].State[0] |= active
		}
		if role == 79 {
			state |= editable
		}
		if role == 37 || role == 32 {
			state |= selectable
		}
		if c.Selected {
			if role == 7 {
				state |= checked
			} else {
				state |= selected
			}
		}
		description := clean(strings.TrimSpace(c.Value + " " + c.Shortcut))
		t.index[path] = len(t.items)
		interfaces := []string{accessible}
		if b.activate != nil && !c.ReadOnly {
			interfaces = append(interfaces, action)
		}
		t.items = append(t.items, item{ref{b.name, path}, app, frame, int32(i), 0, interfaces, clean(c.Name), role, description, []uint32{state, 0}})
	}
	return t
}

func (t *tree) children(path dbus.ObjectPath) []ref {
	switch path {
	case root:
		return []ref{t.items[1].Ref}
	case window:
		r := make([]ref, len(t.controls))
		for i := range r {
			r[i] = t.items[i+2].Ref
		}
		return r
	}
	return nil
}

func (b *bridge) event(path dbus.ObjectPath, kind, detail string, n int32, v any) {
	_ = b.conn.Emit(path, prefix+"Event."+kind, detail, n, int32(0), dbus.MakeVariant(v), map[string]dbus.Variant{})
}

func (b *bridge) publish(t *tree) {
	old := b.current.Swap(t)
	// Remove in descending index order so cached siblings keep their indices.
	for i := len(old.items) - 1; i >= 2; i-- {
		x := old.items[i]
		j, exists := t.index[x.Ref.Path]
		if x.State[0]&focused != 0 && (!exists || t.items[j].State[0]&focused == 0) {
			b.event(x.Ref.Path, "Object.StateChanged", "focused", 0, int32(0))
		}
		if !exists || i != j {
			b.event(window, "Object.ChildrenChanged", "remove", x.Index, x.Ref)
			_ = b.conn.Emit(cachePath, cache+".RemoveAccessible", x.Ref)
		}
	}
	for i, x := range t.items {
		path := x.Ref.Path
		j, exists := old.index[path]
		before := old.items[j]
		if !exists || i != j {
			_ = b.conn.Emit(cachePath, cache+".AddAccessible", x)
			b.event(window, "Object.ChildrenChanged", "add", x.Index, x.Ref)
		} else {
			if x.Name != before.Name {
				b.event(path, "Object.PropertyChange", "accessible-name", 0, x.Name)
			}
			if x.Description != before.Description {
				b.event(path, "Object.PropertyChange", "accessible-description", 0, x.Description)
			}
		}
		var prior uint32
		if exists {
			prior = before.State[0]
		}
		for _, change := range []struct {
			mask uint32
			name string
		}{{active, "active"}, {enabled, "enabled"}, {sensitive, "sensitive"}, {focusable, "focusable"}, {checked, "checked"}, {selected, "selected"}, {focused, "focused"}} {
			if (prior^x.State[0])&change.mask == 0 || (!exists && change.mask != focused) || (change.mask == focused && x.State[0]&focused == 0) {
				continue
			}
			var on int32
			if x.State[0]&change.mask != 0 {
				on = 1
			}
			if change.mask == active && on == 1 {
				b.event(window, "Window.Activate", "", 0, x.Name)
			}
			b.event(path, "Object.StateChanged", change.name, on, int32(0))
		}
	}
}
