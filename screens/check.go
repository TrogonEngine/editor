package screens

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"log/slog"
	"strings"
	"testing/fstest"

	"github.com/trogonengine/gameui"
	"github.com/trogonengine/gameui/label"
	"github.com/trogonengine/gameui/paint"
	"github.com/trogonengine/text"
	"github.com/trogonengine/ui/style"
	"github.com/trogonengine/ui/style/game"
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
// logical units, its text scaled by textScale. The style keys are those of
// the default game theme; see package game.
func Resolve(item gameui.Item, state style.State, textScale float64) style.Style {
	s := game.Default().Style(item.Style, item.Action != "", state)
	s.Text.Size *= textScale
	return s
}

// labels measures and draws the text of every screen.
var labels label.Engine

// Layout builds, compiles and lays out the screen in a viewport, with its
// text scaled by textScale. Widgets that hug their content grow with it.
func (d *Doc) Layout(v gameui.Viewport, loc Locale, textScale float64) (*gameui.Frame, error) {
	b, err := d.Build(loc.Localize)
	if err != nil {
		return nil, err
	}
	s, err := b.Compile()
	if err != nil {
		return nil, err
	}
	look := func(item gameui.Item) style.Style { return Resolve(item, 0, textScale) }
	return s.Measured(labels.Measure(look)).Layout(v, b.Values)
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
	if _, err := d.Layout(d.Viewport(1920, 1080), locales[0], 1); err != nil {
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
		for li, loc := range locales {
			for _, scale := range TextScales {
				f, err := d.Layout(v, loc, scale)
				if err != nil {
					return Report{Err: fmt.Errorf("%s, %s: %w", a.Name, loc.Name, err)}
				}
				for item := range f.Items() {
					if b := item.Bounds; b.Left < safe.Left-eps || b.Top < safe.Top-eps || b.Right > safe.Right+eps || b.Bottom > safe.Bottom+eps {
						p := Problem{Widget: item.ID, Aspect: a.Name, Kind: "outside safe area",
							Detail: fmt.Sprintf("%.0f,%.0f-%.0f,%.0f outside %.0f,%.0f-%.0f,%.0f", b.Left, b.Top, b.Right, b.Bottom, safe.Left, safe.Top, safe.Right, safe.Bottom)}
						if li > 0 || scale != 1 { // only longer or larger text does it
							p.Locale, p.Scale = loc.Name, scale
						}
						add(p)
					}
				}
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
	k := f.Viewport().Scale
	for item := range f.Items() {
		if item.Text == "" {
			continue
		}
		b, c := item.Bounds, item.Clip
		w, h := (b.Right-b.Left)/k, (b.Bottom-b.Top)/k
		if ok, needW, needH := labels.Fits(item, Resolve(item, 0, textScale), w, h); !ok {
			out = append(out, Problem{Widget: item.ID, Kind: "text overflow",
				Detail: fmt.Sprintf("%q needs %.0f×%.0f, has %.0f×%.0f", item.Text, max(needW, w), needH, w, h)})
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
		f, err := d.Layout(d.Viewport(a.Width, a.Height), loc, 1)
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
// gameui/paint and gameui/label. It returns the frame for hit tests.
func Render(d *Doc, p Preview) (*image.RGBA, *gameui.Frame, error) {
	if p.TextScale == 0 {
		p.TextScale = 1
	}
	f, err := d.Layout(d.Viewport(float64(p.Width), float64(p.Height)), p.Locale, p.TextScale)
	if err != nil {
		return nil, nil, err
	}
	img := image.NewRGBA(image.Rect(0, 0, p.Width, p.Height))
	painter := paint.Painter{
		Resolve: func(item gameui.Item, state style.State, _ style.Style) style.Style {
			return Resolve(item, state, p.TextScale)
		},
		Text: labels.Draw,
	}
	if err := painter.Draw(img, f, p.Input); err != nil {
		return nil, nil, err
	}
	return img, f, nil
}

// LocaleDir is where a project keeps its catalogues.
const LocaleDir = "locale"
