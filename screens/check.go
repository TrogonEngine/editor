package screens

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io/fs"
	"log/slog"
	"math"
	"strings"
	"sync"
	"testing/fstest"

	"github.com/trogonengine/gameui"
	"github.com/trogonengine/gameui/paint"
	"github.com/trogonengine/text"
	"github.com/trogonengine/text/shape"
	"github.com/trogonengine/ui/style"
	"github.com/trogonengine/ui/style/studio"
)

// Aspect is a reference viewport, ReferenceHeight pixels tall.
type Aspect struct {
	Name          string
	Width, Height float64
}

// Aspects are the viewports every screen is checked at.
var Aspects = []Aspect{{"16:9", 1920, 1080}, {"21:9", 2520, 1080}, {"4:3", 1440, 1080}}

// TextScales are the text sizes every screen is checked at.
var TextScales = []float64{1, 1.5}

// Viewport returns a viewport of w × h pixels with the screen's safe area.
func (d *Doc) Viewport(w, h float64) gameui.Viewport {
	s := d.Safe
	return gameui.Viewport{Width: w, Height: h, Scale: h / ReferenceHeight,
		Safe: gameui.Insets{Left: s.Left * w, Top: s.Top * h, Right: s.Right * w, Bottom: s.Bottom * h}}
}

// Locale translates message keys for a preview or a check.
type Locale struct {
	Name     string
	Localize func(string) string
}

// Locales reads the catalogues of dir in files, such as a project's
// locale directory: English (en.json, or the keys themselves without one),
// the pseudo-locale, which brackets every English string and pads it by
// about 40%, then every other <locale>.json in name order.
func Locales(files fs.FS) ([]Locale, error) {
	if files == nil {
		files = fstest.MapFS{}
	}
	entries, err := fs.ReadDir(files, ".")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if _, err := fs.Stat(files, "en.json"); err != nil {
		files = fstest.MapFS{"en.json": {Data: []byte("{}")}}
		entries = nil
	}
	quiet := slog.New(slog.DiscardHandler)
	load := func(name string, pseudo bool) (Locale, error) {
		c, err := text.Load(files, name, pseudo, quiet)
		if err != nil {
			return Locale{}, err
		}
		label := name
		if pseudo {
			label = "pseudo"
		}
		return Locale{label, func(key string) string { return c.Format(key, 0, nil) }}, nil
	}
	var out []Locale
	for _, l := range []struct {
		name   string
		pseudo bool
	}{{"en", false}, {"en", true}} {
		loc, err := load(l.name, l.pseudo)
		if err != nil {
			return nil, err
		}
		out = append(out, loc)
	}
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || e.IsDir() || name == "en" {
			continue
		}
		loc, err := load(name, false)
		if err != nil {
			return nil, fmt.Errorf("locale %s: %w", e.Name(), err)
		}
		loc.Name = name
		out = append(out, loc)
	}
	return out, nil
}

// Resolve returns the style a widget is drawn and measured with, in
// logical units, its text scaled by textScale. Style keys:
//
//	""         a caption, or a button when the widget has an action
//	primary    the primary button
//	title      a large bold caption
//	value      a bold caption for numbers
//	panel      a framed background
//	meter      a meter's track; meter.fill its filled part
//	slot       an inventory cell with centred text
func Resolve(item gameui.Item, state style.State, base style.Style, textScale float64) style.Style {
	t := studio.Default()
	solid := func(c uint32) style.Brush { return style.Solid(style.RGB(c)) }
	s := base
	switch item.Style {
	case "title":
		s = t.Caption()
		s.Text.Size, s.Text.Bold = 22, true
	case "value":
		s = t.Caption()
		s.Text.Size, s.Text.Bold = 16, true
		s.Padding = image.Pt(8, 0)
	case "panel":
		s = style.Style{Fill: solid(0x121820), Border: style.Stroke{Color: style.RGB(0x2d3949), Width: 1}, Radius: 6,
			Text: t.Caption().Text, Padding: image.Pt(8, 4)}
	case "meter":
		s = style.Style{Fill: solid(0x070a0f), Radius: 3, Text: t.Caption().Text}
	case "meter.fill":
		s = style.Style{Fill: style.Brush{Top: style.RGB(0xff6b5b), Bottom: style.RGB(0xc8342a)}, Radius: 3, Text: t.Caption().Text}
	case "slot":
		s = style.Style{Fill: solid(0x19212b), Border: style.Stroke{Color: style.RGB(0x2d3949), Width: 1}, Radius: 4,
			Text: style.Text{Color: style.RGB(0xe7ecf2), Size: 13}, Padding: image.Pt(4, 2)}
	}
	s.Text.Size = int(math.Round(float64(s.Text.Size) * textScale))
	return s
}

// centred reports whether a style centres its text.
func centred(item gameui.Item) bool { return item.Style == "slot" || item.Action != "" }

var (
	shaperMu sync.Mutex
	shaper   shape.Shaper
)

// measure returns the advance and line height of s in pixels.
func measure(s string, size float64, bold bool) (w, h, ascent float64) {
	shaperMu.Lock()
	defer shaperMu.Unlock()
	line := shaper.Layout(s, size, bold).(*shape.Line)
	a, d, _, _ := line.Box()
	return line.Width(), a + d, a
}

// Layout builds, compiles and lays out the screen in a viewport.
func (d *Doc) Layout(v gameui.Viewport, loc Locale) (*gameui.Frame, error) {
	b, err := d.Build(loc.Localize)
	if err != nil {
		return nil, err
	}
	s, err := b.Compile()
	if err != nil {
		return nil, err
	}
	return s.Layout(v, b.Values)
}

// Problem is a widget that breaks a rule in one variant.
type Problem struct {
	Widget gameui.ID
	Aspect string
	Locale string
	Scale  float64
	Kind   string // "outside safe area", "text overflow" or "text clipped"
	Detail string
}

func (p Problem) String() string {
	where := p.Aspect
	if p.Locale != "" {
		where += fmt.Sprintf(", %s, %g×", p.Locale, p.Scale)
	}
	return fmt.Sprintf("%s: %s at %s (%s)", p.Widget, p.Kind, where, p.Detail)
}

// Report is the result of checking a screen.
type Report struct {
	Err      error // the screen does not build or compile
	Problems []Problem
}

// OK reports a screen that compiles without problems.
func (r Report) OK() bool { return r.Err == nil && len(r.Problems) == 0 }

const eps = .5 // pixels

// Check compiles the screen and lays it out at every aspect, text scale
// and locale. Every widget must stay inside the safe area, and every text
// must fit its widget, padding included, without a parent clipping it.
// A widget is reported once per kind, at the first variant that fails.
func Check(d *Doc, locales []Locale) Report {
	if len(locales) == 0 {
		locales = []Locale{{Name: "en"}}
	}
	if _, err := d.Layout(d.Viewport(1920, 1080), locales[0]); err != nil {
		return Report{Err: err}
	}
	var r Report
	seen := map[[2]string]bool{}
	add := func(p Problem) {
		key := [2]string{string(p.Widget), p.Kind}
		if !seen[key] {
			seen[key] = true
			r.Problems = append(r.Problems, p)
		}
	}
	for _, a := range Aspects {
		v := d.Viewport(a.Width, a.Height)
		safe := gameui.Rect{Left: v.Safe.Left, Top: v.Safe.Top, Right: v.Width - v.Safe.Right, Bottom: v.Height - v.Safe.Bottom}
		for _, loc := range locales {
			f, err := d.Layout(v, loc)
			if err != nil {
				return Report{Err: fmt.Errorf("%s, %s: %w", a.Name, loc.Name, err)}
			}
			if loc.Name == locales[0].Name {
				for item := range f.Items() {
					if b := item.Bounds; b.Left < safe.Left-eps || b.Top < safe.Top-eps || b.Right > safe.Right+eps || b.Bottom > safe.Bottom+eps {
						add(Problem{Widget: item.ID, Aspect: a.Name, Kind: "outside safe area",
							Detail: fmt.Sprintf("%.0f,%.0f-%.0f,%.0f outside %.0f,%.0f-%.0f,%.0f", b.Left, b.Top, b.Right, b.Bottom, safe.Left, safe.Top, safe.Right, safe.Bottom)})
					}
				}
			}
			for _, scale := range TextScales {
				for _, p := range textProblems(f, scale) {
					p.Aspect, p.Locale, p.Scale = a.Name, loc.Name, scale
					add(p)
				}
			}
		}
	}
	return r
}

func textProblems(f *gameui.Frame, textScale float64) []Problem {
	var out []Problem
	theme := studio.Default()
	for item := range f.Items() {
		if item.Text == "" {
			continue
		}
		base := theme.Caption()
		if item.Action != "" {
			base = theme.Button(item.Style == "primary", 0)
		}
		s := Resolve(item, 0, base, textScale).Scale(f.Viewport().Scale)
		w, h, _ := measure(item.Text, float64(s.Text.Size), s.Text.Bold)
		b, c := item.Bounds, item.Clip
		needW, needH := w+2*float64(s.Padding.X), h+2*float64(s.Padding.Y)
		hasW, hasH := b.Right-b.Left, b.Bottom-b.Top
		if needW > hasW+eps || needH > hasH+eps {
			out = append(out, Problem{Widget: item.ID, Kind: "text overflow",
				Detail: fmt.Sprintf("%q needs %.0f×%.0f px, has %.0f×%.0f", item.Text, needW, needH, hasW, hasH)})
			continue
		}
		if c.Left > b.Left+eps || c.Top > b.Top+eps || c.Right < b.Right-eps || c.Bottom < b.Bottom-eps {
			out = append(out, Problem{Widget: item.ID, Kind: "text clipped",
				Detail: fmt.Sprintf("%q is cut by a parent", item.Text)})
		}
	}
	return out
}

// Digest hashes the layout at every aspect in the first locale: each
// widget's ID, bounds, clip and text. Equal digests mean equal layouts.
func Digest(d *Doc, loc Locale) (string, error) {
	h := sha256.New()
	for _, a := range Aspects {
		f, err := d.Layout(d.Viewport(a.Width, a.Height), loc)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s\n", a.Name)
		for item := range f.Items() {
			fmt.Fprintf(h, "%s %v %v %q %s %s\n", item.ID, item.Bounds, item.Clip, item.Text, item.Style, item.Action)
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Preview is what Render draws.
type Preview struct {
	Width, Height int
	Locale        Locale
	TextScale     float64
	Input         paint.Input
}

// Render lays the screen out at the preview's size and paints it with
// gameui/paint and the text shaper. It returns the frame for hit tests.
func Render(d *Doc, p Preview) (*image.RGBA, *gameui.Frame, error) {
	if p.TextScale == 0 {
		p.TextScale = 1
	}
	f, err := d.Layout(d.Viewport(float64(p.Width), float64(p.Height)), p.Locale)
	if err != nil {
		return nil, nil, err
	}
	img := image.NewRGBA(image.Rect(0, 0, p.Width, p.Height))
	painter := paint.Painter{
		Resolve: func(item gameui.Item, state style.State, base style.Style) style.Style {
			return Resolve(item, state, base, p.TextScale)
		},
		Text: drawText,
	}
	if err := painter.Draw(img, f, p.Input); err != nil {
		return nil, nil, err
	}
	return img, f, nil
}

// drawText draws a label left-aligned after the padding, or centred, and
// vertically centred.
func drawText(dst *image.RGBA, bounds image.Rectangle, item gameui.Item, s style.Style) {
	size := float64(s.Text.Size)
	w, h, ascent := measure(item.Text, size, s.Text.Bold)
	x := float64(s.Padding.X)
	if centred(item) {
		x = (float64(bounds.Dx()) - w) / 2
	}
	y := (float64(bounds.Dy())-h)/2 + ascent
	shaperMu.Lock()
	line := shaper.Layout(item.Text, size, s.Text.Bold).(*shape.Line)
	label := line.Render(bounds.Dx(), bounds.Dy(), x, y, s.Text.Color)
	shaperMu.Unlock()
	draw.Draw(dst, bounds.Intersect(dst.Rect), label, bounds.Intersect(dst.Rect).Min.Sub(bounds.Min), draw.Over)
}

// LocaleDir is where a project keeps its catalogues.
const LocaleDir = "locale"
