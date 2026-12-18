package map2d

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"hash"
	"math"

	"github.com/trogonengine/core/contracts/world"
)

// Input is one tick of the route's buttons.
type Input uint8

// Buttons. Jump starts a jump only from a floor.
const (
	Left Input = 1 << iota
	Right
	Jump
)

// Hold keeps an input for a number of ticks.
type Hold struct {
	Ticks int
	Input Input
}

// Route is a scripted input sequence, one entry per run of ticks.
type Route []Hold

// DefaultRoute runs right for five seconds, jumping whenever it lands.
// It is the route Studio plays on a 2D map.
var DefaultRoute = Route{{30, 0}, {300, Right | Jump}}

// Len returns the route's length in ticks.
func (r Route) Len() uint64 {
	var n uint64
	for _, h := range r {
		n += uint64(h.Ticks)
	}
	return n
}

// At returns the input of tick (from 1), or none past the end.
func (r Route) At(tick uint64) Input {
	for _, h := range r {
		if tick <= uint64(h.Ticks) {
			return h.Input
		}
		tick -= uint64(h.Ticks)
	}
	return 0
}

// The route's movement, in metres and seconds at the engine's 60 ticks a
// second. Every product is rounded to float32 before it is summed, so no
// platform fuses it into a different result.
const (
	TickSeconds = float32(1) / 60
	Speed       = 4  // running, m/s
	JumpSpeed   = 8  // take-off, m/s: a 1.6 m jump
	Gravity     = 20 // m/s²
	MaxFall     = 20 // m/s
	FallDepth   = 5  // metres below the lowest solid that end the route
	eps         = 1e-4
)

// Result is what a route did: when it ended and where, whether it reached
// a goal, and a hash of the player's position at every tick.
type Result struct {
	Ticks    uint64 // ticks run until the route ended
	Reached  bool
	GoalTick uint64 // the tick the player first touched a goal
	Fell     bool
	Done     bool    // the route ended: at a goal, by a fall or out of input
	X, Y     float32 // the player's feet at the last tick
	Hash     [32]byte
}

func (r Result) String() string {
	end := fmt.Sprintf("tick %d", r.Ticks)
	switch {
	case !r.Done:
	case r.Reached:
		end = fmt.Sprintf("goal at tick %d", r.GoalTick)
	case r.Fell:
		end = fmt.Sprintf("fell at tick %d", r.Ticks)
	default:
		end = fmt.Sprintf("ended at tick %d", r.Ticks)
	}
	return fmt.Sprintf("%s    /    X %.2f   Y %.2f    /    %x", end, r.X, r.Y, r.Hash[:4])
}

// Run walks a route on a Play copy. Its Step is a project.Step: it reads
// the map from the copy every tick, so edits made during Play count, and
// moves the player's world.transform.
type Run struct {
	route  Route
	m      Map
	x, y   float32 // feet
	vx, vy float32
	floor  bool
	bottom float32 // the map's floor, see Map.Floor
	done   bool
	res    Result
	h      hash.Hash
	buf    []byte
}

// NewRun returns a run of route that has not started.
func NewRun(route Route) *Run { return &Run{route: route, h: sha256.New()} }

// Done reports whether the route ended: at a goal, by falling or by
// running out of input.
func (r *Run) Done() bool { return r.done }

// Result returns the route's result so far.
func (r *Run) Result() Result {
	res := r.res
	res.Done = r.done
	r.h.Sum(res.Hash[:0])
	return res
}

// Step runs one tick on the running copy st. Once the route ends it
// changes nothing.
func (r *Run) Step(st world.Store, tick uint64) error {
	if r.done {
		return nil
	}
	// Read the map every tick: the running copy may be edited in Play.
	m, err := Read(st)
	if err != nil {
		return err
	}
	if tick > 1 && m.Player != r.m.Player {
		return fmt.Errorf("player %s left the map", r.m.Player)
	}
	if tick == 1 || len(m.Solids) > 0 {
		r.bottom = m.Floor()
	}
	r.m, r.x, r.y = m, m.Feet[0], m.Feet[1]
	e, _ := st.Lookup(m.Player)
	in := r.route.At(tick)
	r.vx = 0
	if in&Right != 0 {
		r.vx += Speed
	}
	if in&Left != 0 {
		r.vx -= Speed
	}
	if in&Jump != 0 && r.floor {
		r.vy = JumpSpeed
	}
	r.vy = max(r.vy-float32(Gravity*TickSeconds), -MaxFall)
	x0, y0 := r.x, r.y
	r.x = r.moveX(r.x + float32(r.vx*TickSeconds))
	var blocked bool
	r.y, r.floor, blocked = r.moveY(r.y + float32(r.vy*TickSeconds))
	if blocked {
		r.vy = 0
	}
	if tr, ok := st.Get(e, world.TransformComponentID).(*world.Transform); ok {
		tr.Position[0] += r.x - x0
		tr.Position[1] += r.y - y0
		st.Touch()
	}

	r.res.Ticks, r.res.X, r.res.Y = tick, r.x, r.y
	r.buf = binary.LittleEndian.AppendUint64(r.buf[:0], tick)
	r.buf = binary.LittleEndian.AppendUint32(r.buf, math.Float32bits(r.x))
	r.buf = binary.LittleEndian.AppendUint32(r.buf, math.Float32bits(r.y))
	r.h.Write(r.buf)
	body := r.body(r.x, r.y)
	for _, g := range r.m.Goals {
		if body.overlaps(g) {
			r.res.Reached, r.res.GoalTick, r.done = true, tick, true
		}
	}
	if r.y < r.bottom-FallDepth {
		r.res.Fell, r.done = true, true
	}
	if tick >= r.route.Len() {
		r.done = true
	}
	return nil
}

// body is the player's box with its feet at (x, y).
func (r *Run) body(x, y float32) Box {
	hw, h := (r.m.Body.MaxX-r.m.Body.MinX)/2, r.m.Body.MaxY-r.m.Body.MinY
	return Box{MinX: x - hw, MaxX: x + hw, MinY: y, MaxY: y + h}
}

// moveX sweeps the body from r.x to x and stops it at the first solid.
func (r *Run) moveX(x float32) float32 {
	b := r.body(r.x, r.y)
	hw := (b.MaxX - b.MinX) / 2
	for _, s := range r.m.Solids {
		if s.MinY >= b.MaxY-eps || s.MaxY <= b.MinY+eps {
			continue
		}
		if x > r.x && s.MinX >= b.MaxX-eps && x+hw > s.MinX {
			x = s.MinX - hw
		}
		if x < r.x && s.MaxX <= b.MinX+eps && x-hw < s.MaxX {
			x = s.MaxX + hw
		}
	}
	return x
}

// moveY sweeps the body from r.y to y and stops it at the first solid
// above or below. It reports a landing and any stop.
func (r *Run) moveY(y float32) (float32, bool, bool) {
	b := r.body(r.x, r.y)
	h := b.MaxY - b.MinY
	floor, blocked := false, false
	for _, s := range r.m.Solids {
		if s.MinX >= b.MaxX-eps || s.MaxX <= b.MinX+eps {
			continue
		}
		if y < r.y && s.MaxY <= b.MinY+eps && y < s.MaxY {
			y, floor, blocked = s.MaxY, true, true
		}
		if y > r.y && s.MinY >= b.MaxY-eps && y+h > s.MinY {
			y, blocked = s.MinY-h, true
		}
	}
	return y, floor, blocked
}
