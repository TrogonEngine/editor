package studio

import (
	"fmt"
	"math"
	"time"

	"github.com/trogonengine/editor/character"
)

const (
	rotationTrack    trackKind = "rotation"
	translationTrack trackKind = "translation"
	scaleTrack       trackKind = "scale"
)

func (t timelineTrack) motionChannel() bool {
	return t.kind == translationTrack || t.kind == scaleTrack || t.kind == rotationTrack
}

// Keep imported channels distinct from the authored joint rotations
// layered over the motion clip, even when they address the same joint.
func (v *poseEditor) clipTracks() {
	clip := v.sample.Line().Clip
	if clip == nil {
		return
	}
	for _, ch := range clip.Channels {
		tr := timelineTrack{kind: trackKind(ch.Path), name: ch.Joint}
		if tr.motionChannel() {
			tr.times = keyTimes(ch.Keys, character.ClipKey.Time)
			v.tracks = append(v.tracks, tr)
		}
	}
}

// Round a new key to the clip's fractional 60 Hz tick format. Rounding
// at a line boundary must leave the key reachable from the timeline.
func clipTickAt(at, end time.Duration) float32 {
	tick := character.ClipTick(at)
	if (character.ClipKey{Tick: tick}).Time() > end {
		return math.Nextafter32(tick, 0)
	}
	return tick
}

func (v *poseEditor) clipKey() character.ClipKey {
	line, tr := v.sample.Line(), v.tracks[v.track]
	path := string(tr.kind)
	if i, on := v.selected(); on {
		// A stored tick can be more precise than its displayed time.
		return line.ClipKeys(tr.name, path)[i]
	}
	tick := clipTickAt(v.sample.Cursor(), line.Length)
	return character.ClipKey{Tick: tick, Value: line.ClipValue(tr.name, path, tick)}
}

func (v *poseEditor) lastClipKey() bool {
	return v.tracks[v.track].motionChannel() && len(v.keys()) == 1
}

func (e *studio) changeClipPose(action string, dir int) error {
	c := &e.char
	v := c.pose
	line, tr := v.sample.Line(), v.tracks[v.track]
	path := string(tr.kind)
	k := v.clipKey()
	at := v.sample.Cursor()
	var err error
	switch action {
	case "delete":
		if v.lastClipKey() {
			e.status = "Keep one key on each imported channel"
			return nil
		}
		err = c.ed.DeleteClipKey(line.ID, tr.name, path, k.Tick)
	case "move":
		to := clipTickAt(v.stepTime(dir), line.Length)
		if to == k.Tick {
			return nil
		}
		err = c.ed.MoveClipKey(line.ID, tr.name, path, k.Tick, to)
		at = (character.ClipKey{Tick: to}).Time()
	default:
		if tr.kind == rotationTrack && action != "add" {
			yaw, pitch, roll := k.RotationDegrees()
			switch action {
			case "rotation/yaw":
				yaw += float64(dir)
			case "rotation/pitch":
				pitch = max(-90, min(90, pitch+float64(dir)))
			case "rotation/roll":
				roll += float64(dir)
			default:
				return fmt.Errorf("unknown rotation operation %q", action)
			}
			k.Value = character.ClipRotation(yaw, pitch, roll)
		} else {
			step := float32(.01)
			if tr.kind == scaleTrack {
				step = .05
			}
			delta := float32(dir) * step
			switch action {
			case path + "/x":
				k.Value[0] += delta
			case path + "/y":
				k.Value[1] += delta
			case path + "/z":
				k.Value[2] += delta
			case "add":
			default:
				return fmt.Errorf("unknown clip key operation %q", action)
			}
		}
		err = c.ed.SetClipKey(line.ID, tr.name, path, k)
		at = k.Time()
	}
	if err != nil {
		return err
	}
	e.status = fmt.Sprintf("Edited %s %s at %s    /    Ctrl+Z to undo", tr.name, path, clock(at))
	return e.loadPose(line.ID, tr, at)
}

func (v *poseEditor) clipRows(row func(string, string, string)) string {
	tr := v.tracks[v.track]
	k := v.clipKey()
	if tr.kind == rotationTrack {
		yaw, pitch, roll := k.RotationDegrees()
		for i, name := range []string{"yaw", "pitch", "roll"} {
			row("rotation/"+name, humanize(name), fmt.Sprintf("%+.1f°", []float64{yaw, pitch, roll}[i]))
		}
		return "Each step changes the clip by 1°. Toggle the body layer to compare the result."
	}
	format := "%+.3f m"
	help := "Move the joint by 1 cm in parent space. Each step sets a key at the cursor."
	if tr.kind == scaleTrack {
		format = "%.3f×"
		help = "Change the bind scale multiplier by 0.05. Each step sets a key at the cursor."
	}
	for i, axis := range []string{"x", "y", "z"} {
		row(string(tr.kind)+"/"+axis, humanize(axis), fmt.Sprintf(format, k.Value[i]))
	}
	return help
}

func (v *poseEditor) clipInterpolation() string {
	tr := v.tracks[v.track]
	for _, ch := range v.sample.Line().Clip.Channels {
		if ch.Joint == tr.name && ch.Path == string(tr.kind) && ch.Step {
			return "Step"
		}
	}
	return "Linear"
}

// Select an existing embedded track or create the missing channel, leaving
// the dialogue's separate body track and the source asset unchanged.
func (e *studio) selectMotion(kind trackKind) error {
	v := e.char.pose
	line := v.sample.Line()
	tr := timelineTrack{kind: kind, name: v.name()}
	for i, t := range v.tracks {
		if t.name == tr.name && t.kind == tr.kind {
			v.track = i
			return nil
		}
	}
	if err := e.char.ed.AddClipChannel(line.ID, tr.name, string(kind)); err != nil {
		return err
	}
	e.status = "Added " + string(kind) + " from rest    /    Ctrl+Z to undo"
	return e.loadPose(line.ID, tr, v.sample.Cursor())
}
