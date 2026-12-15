package studio

import (
	"context"
	"image"
	"image/color"
	"os"
	"slices"
	"testing"
	"unsafe"

	"github.com/gogpu/gpucontext"
	"github.com/gogpu/gputypes"
	"github.com/trogonengine/core"
	"github.com/trogonengine/core/contracts/platform"
	store "github.com/trogonengine/core/world"
	wgpu "github.com/trogonengine/gpu"
	"github.com/trogonengine/render/window"
	"github.com/trogonengine/ui/offscreen"
	"github.com/trogonengine/ui/widget"
)

// view is Studio showing one of its views.
type view struct {
	name string
	s    *studio
	open bool // the 3D scene shows through
}

// hudViews opens the example project in the 3D, 2D and screen views.
func hudViews(t testing.TB) []view {
	t.Helper()
	views := []view{{name: "3D", open: true}, {name: "2D"}, {name: "Screen"}}
	for i, key := range []platform.Key{0, keyFlat, keyCanvas} {
		s, err := screenStudio(t, t.TempDir(), "screens/hud.screen", "../examples/minimal/screens/hud.screen", false)
		if err != nil {
			t.Fatal(err)
		}
		if key != 0 {
			s.execute(key, false)
		}
		views[i].s = s
	}
	return views
}

// eachView runs check with Studio in each of its views.
func eachView(t *testing.T, check func(t *testing.T, s *studio, open bool)) {
	t.Helper()
	_, graph := newGrove(t, nil)
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../character/testdata")); err != nil {
		t.Fatal(err)
	}
	a := core.NewApp(store.New(), previewTypes{})
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Shutdown() })
	char := &studio{root: root, path: "level.scene", charPath: "guide.character"}
	if err := char.Init(a); err != nil {
		t.Fatal(err)
	}
	char.execute(keyCharacter, false)
	if !char.char.on {
		t.Fatal(char.status)
	}
	for _, v := range append(hudViews(t), view{"Graph", graph, true}, view{"Character", char, false}) {
		t.Run(v.name, func(t *testing.T) { check(t, v.s, v.open) })
	}
}

// paintOn paints on the CPU layer, or on g if it is set, and returns the
// buttons.
func paintOn(t *testing.T, s *studio, g *gpuUI, size image.Point) []button {
	t.Helper()
	s.gpu = g
	s.paint(size)
	if g != nil {
		g.size = size
		if err := g.commit(); err != nil {
			t.Fatal(err)
		}
	}
	s.gpu = nil
	return slices.Clone(s.buttons)
}

// sameButton compares all of a button but its action.
func sameButton(a, b button) bool {
	return a.bounds == b.bounds && a.key == b.key && a.ctrl == b.ctrl && a.index == b.index &&
		a.field == b.field && a.step == b.step && a.extend == b.extend && (a.do == nil) == (b.do == nil)
}

// differing returns the share of got's pixels with a channel more than 32
// off want's.
func differing(got, want *image.RGBA) float64 {
	n := 0
	for i := 0; i < len(want.Pix); i += 4 {
		for c := range 4 {
			if d := int(got.Pix[i+c]) - int(want.Pix[i+c]); d < -32 || d > 32 {
				n++
				break
			}
		}
	}
	return float64(n) / float64(len(want.Pix)/4)
}

// TestUIPaths paints each view on the CPU layer and through the widgets
// that the GPU renderer draws. Both lay out the same buttons and show the
// same picture, and nothing is drawn where the 3D scene shows through. The
// canvas here is the software one, so the pictures are the same but for
// the rounding of a few glyphs.
func TestUIPaths(t *testing.T) {
	for _, size := range []image.Point{{1280, 800}, {960, 600}, {1707, 960}} {
		eachView(t, func(t *testing.T, s *studio, open bool) {
			want := paintOn(t, s, nil, size)
			g := newUI()
			if got := paintOn(t, s, g, size); !slices.EqualFunc(got, want, sameButton) || len(want) == 0 {
				t.Errorf("buttons at %v: %v, the layer has %v", size, got, want)
			}
			// Boundaries record scenes, whose text is spaced differently.
			g.root.SetRepaintBoundary(false)
			g.root.shot.SetRepaintBoundary(false)
			g.root.over.SetRepaintBoundary(false)
			out := offscreen.NewRenderer(size.X, size.Y, offscreen.WithBackground(widget.ColorTransparent))
			out.Render(g.root)
			if d := differing(out.Image(), s.layer); d > 0.001 {
				t.Errorf("%.3f%% of the pixels differ at %v", 100*d, size)
			}
			v := s.viewRect(size)
			for _, o := range g.ops {
				if open && o.r.Overlaps(v) {
					t.Errorf("%v %q painted over the viewport %v", o.r, o.str, v)
				}
			}
			for y := v.Min.Y; y < v.Max.Y; y++ {
				for x := v.Min.X; x < v.Max.X; x++ {
					if a, b := out.Image().RGBAAt(x, y).A, s.layer.RGBAAt(x, y).A; (a == 0) != open || (b == 0) != open {
						t.Fatalf("alpha %d on the canvas and %d on the layer at %d,%d, open viewport %v", a, b, x, y, open)
					}
				}
			}
		})
	}
}

// TestUnchangedUI repaints without a change: no layer is recorded again and
// the screen preview is not uploaded. A change repaints.
func TestUnchangedUI(t *testing.T) {
	size := image.Pt(1280, 800)
	eachView(t, func(t *testing.T, s *studio, _ bool) {
		g := newUI()
		dirty := func() bool {
			w := g.app.Window()
			defer w.ClearDirtyBoundaries()
			return w.HasDirtyBoundaries()
		}
		paintOn(t, s, g, size)
		if !dirty() {
			t.Fatal("the first paint has nothing to draw")
		}
		paintOn(t, s, g, size)
		if dirty() {
			t.Error("an unchanged paint is drawn again")
		}
		s.status += " changed"
		paintOn(t, s, g, size)
		if !dirty() {
			t.Error("a change is not drawn")
		}
	})
}

// TestUIMapping checks that a window's pixels and Studio's points agree for
// drawing, the 3D panel and hit testing, at any window size and scale.
func TestUIMapping(t *testing.T) {
	for _, scale := range []float64{1, 1.25, 1.5, 1.75, 2} {
		for _, win := range []image.Point{{1280, 800}, {800, 500}, {640, 900}, {1366, 768}, {1921, 1081}, {2560, 1440}} {
			size := logical(win.X, win.Y, scale)
			for _, g := range []*gpuUI{nil, newUI()} {
				s := &studio{gpu: g}
				points, pixels := s.mapping(win.X, win.Y, size)
				// The far corner of the UI reaches the window's, and
				// only rounding puts it past.
				far := image.Pt(size.X*pixels.X/points.X, size.Y*pixels.Y/points.Y)
				if over := far.Sub(win); over.X < 0 || over.Y < 0 || over.X > 2 || over.Y > 2 {
					t.Errorf("window %v at %v, gpu %v: the UI ends at %v", win, scale, g != nil, far)
				}
			}
		}
	}
}

// gpuHost hands a wgpu device to newGPU the way the window does.
type gpuHost struct {
	adapter *wgpu.Adapter
	device  *wgpu.Device
}

func (h *gpuHost) Device() gpucontext.Device             { return wgpu.DeviceToHandle(h.device) }
func (h *gpuHost) Queue() gpucontext.Queue               { return wgpu.QueueToHandle(h.device.Queue()) }
func (h *gpuHost) Adapter() gpucontext.Adapter           { return wgpu.AdapterToHandle(h.adapter) }
func (h *gpuHost) AdapterInfo() gpucontext.AdapterInfo   { return gpucontext.AdapterInfo{} }
func (h *gpuHost) Features() gputypes.Features           { return 0 }
func (h *gpuHost) SurfaceFormat() gputypes.TextureFormat { return gputypes.TextureFormatBGRA8Unorm }
func (h *gpuHost) DownlevelCapabilities() gputypes.DownlevelCapabilities {
	return gputypes.DownlevelCapabilities{}
}

// hardwareGPU opens a hardware adapter, or skips the test.
func hardwareGPU(t testing.TB) *gpuHost {
	t.Helper()
	instance, err := wgpu.CreateInstance(&wgpu.InstanceDescriptor{Backends: wgpu.BackendsVulkan | wgpu.BackendsMetal})
	if err != nil {
		t.Skip("no GPU instance:", err)
	}
	t.Cleanup(instance.Release)
	adapter, err := instance.RequestAdapter(&wgpu.RequestAdapterOptions{PowerPreference: wgpu.PowerPreferenceHighPerformance})
	if err != nil {
		t.Skip("no GPU adapter:", err)
	}
	t.Cleanup(adapter.Release)
	if adapter.Info().DeviceType == gputypes.DeviceTypeCPU {
		t.Skip("software rasterizer:", adapter.Info().Name)
	}
	device, err := adapter.RequestDevice(nil)
	if err != nil {
		t.Skip("no GPU device:", err)
	}
	t.Cleanup(device.Release)
	return &gpuHost{adapter, device}
}

// frame is an image of the window, cleared to the colour of a scene.
type frame struct {
	t    testing.TB
	dev  *wgpu.Device
	size image.Point
	tex  *wgpu.Texture
	view *wgpu.TextureView
}

func newFrame(t testing.TB, dev *wgpu.Device, size image.Point) *frame {
	t.Helper()
	tex, err := dev.CreateTexture(&wgpu.TextureDescriptor{
		Size: wgpu.Extent3D{Width: uint32(size.X), Height: uint32(size.Y), DepthOrArrayLayers: 1}, MipLevelCount: 1, SampleCount: 1,
		Dimension: gputypes.TextureDimension2D, Format: gputypes.TextureFormatBGRA8Unorm,
		Usage: gputypes.TextureUsageRenderAttachment | gputypes.TextureUsageCopySrc,
	})
	if err != nil {
		t.Fatal(err)
	}
	view, err := dev.CreateTextureView(tex, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { view.Release(); tex.Release() })
	return &frame{t, dev, size, tex, view}
}

// draw clears the frame to magenta and draws g over it, in one command
// buffer like the window's.
func (f *frame) draw(g *gpuUI) {
	f.t.Helper()
	enc, err := f.dev.CreateCommandEncoder(nil)
	if err != nil {
		f.t.Fatal(err)
	}
	pass, err := enc.BeginRenderPass(&wgpu.RenderPassDescriptor{ColorAttachments: []wgpu.RenderPassColorAttachment{{
		View: f.view, LoadOp: gputypes.LoadOpClear, StoreOp: gputypes.StoreOpStore, ClearValue: gputypes.Color{R: 1, B: 1, A: 1},
	}}})
	if err != nil {
		f.t.Fatal(err)
	}
	if err := pass.End(); err != nil {
		f.t.Fatal(err)
	}
	if err := g.draw(window.FrameTarget{
		View: gpucontext.NewTextureView(unsafe.Pointer(f.view)), Width: uint32(f.size.X), Height: uint32(f.size.Y),
		ScaleFactor: 1, Encoder: gpucontext.NewCommandEncoder(unsafe.Pointer(enc)),
	}); err != nil {
		f.t.Fatal(err)
	}
	f.submit(enc)
}

func (f *frame) submit(enc *wgpu.CommandEncoder) {
	f.t.Helper()
	cmd, err := enc.Finish()
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.dev.Queue().Submit(cmd); err != nil {
		f.t.Fatal(err)
	}
}

// read returns the frame's pixels.
func (f *frame) read() *image.RGBA {
	f.t.Helper()
	row := (uint32(f.size.X)*4 + 255) &^ 255
	n := uint64(row) * uint64(f.size.Y)
	buf, err := f.dev.CreateBuffer(&wgpu.BufferDescriptor{Size: n, Usage: gputypes.BufferUsageCopyDst | gputypes.BufferUsageMapRead})
	if err != nil {
		f.t.Fatal(err)
	}
	defer buf.Release()
	enc, err := f.dev.CreateCommandEncoder(nil)
	if err != nil {
		f.t.Fatal(err)
	}
	enc.CopyTextureToBuffer(f.tex, buf, []wgpu.BufferTextureCopy{{
		TextureBase: wgpu.ImageCopyTexture{Texture: f.tex}, BufferLayout: wgpu.ImageDataLayout{BytesPerRow: row, RowsPerImage: uint32(f.size.Y)},
		Size: wgpu.Extent3D{Width: uint32(f.size.X), Height: uint32(f.size.Y), DepthOrArrayLayers: 1},
	}})
	f.submit(enc)
	if err := buf.Map(context.Background(), wgpu.MapModeRead, 0, n); err != nil {
		f.t.Fatal(err)
	}
	m, err := buf.MappedRange(0, n)
	if err != nil {
		f.t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: f.size})
	for y := range f.size.Y {
		line := m.Bytes()[y*int(row):]
		for x := range f.size.X {
			img.Pix[y*img.Stride+x*4], img.Pix[y*img.Stride+x*4+1] = line[x*4+2], line[x*4+1]
			img.Pix[y*img.Stride+x*4+2], img.Pix[y*img.Stride+x*4+3] = line[x*4], line[x*4+3]
		}
	}
	m.Release()
	_ = buf.Unmap()
	return img
}

// TestGPUFrame draws each view over a frame with the GPU. The scene shows
// through the 3D viewport untouched, and elsewhere the frame is the CPU
// layer but for the text, whose glyphs the GPU places at fractions of a
// pixel: fewer than 2% of the pixels differ.
func TestGPUFrame(t *testing.T) {
	host := hardwareGPU(t)
	g, err := newGPU(host)
	if err != nil {
		t.Skip(err)
	}
	defer func() {
		_ = host.device.WaitIdle()
		g.close()
	}()
	size := image.Pt(1280, 800)
	f := newFrame(t, host.device, size)
	eachView(t, func(t *testing.T, s *studio, open bool) {
		f.t = t
		paintOn(t, s, nil, size)
		paintOn(t, s, g, size)
		f.draw(g)
		first := f.read()
		v := s.viewRect(size)
		want := image.NewRGBA(s.layer.Rect)
		copy(want.Pix, s.layer.Pix)
		for y := v.Min.Y; open && y < v.Max.Y; y++ {
			for x := v.Min.X; x < v.Max.X; x++ {
				if c := first.RGBAAt(x, y); c.R != 255 || c.G != 0 || c.B != 255 || c.A != 255 {
					t.Fatalf("the viewport has %v at %d,%d", c, x, y)
				}
				want.SetRGBA(x, y, first.RGBAAt(x, y))
			}
		}
		if d := differing(first, want); d > 0.02 {
			t.Errorf("%.2f%% of the pixels differ", 100*d)
		}
		// The next frame has the whole UI too, without a repaint.
		f.draw(g)
		if !slices.Equal(f.read().Pix, first.Pix) {
			t.Error("the second frame differs")
		}
	})
}

// TestGPUFrameScaled draws the 3D view at window sizes and scales whose
// points are not pixels. The viewport and the orange Play button are drawn
// where the 3D panel and the hit test place them, to the pixel.
func TestGPUFrameScaled(t *testing.T) {
	host := hardwareGPU(t)
	g, err := newGPU(host)
	if err != nil {
		t.Skip(err)
	}
	defer func() {
		_ = host.device.WaitIdle()
		g.close()
	}()
	s := hudViews(t)[0].s
	for _, c := range []struct {
		win   image.Point
		scale float64
	}{{image.Pt(800, 500), 1}, {image.Pt(1366, 768), 1}, {image.Pt(1921, 1081), 1.25}, {image.Pt(1920, 1200), 1.5}, {image.Pt(2560, 1440), 2}} {
		size := logical(c.win.X, c.win.Y, c.scale)
		buttons := paintOn(t, s, g, size)
		s.gpu = g
		points, pixels := s.mapping(c.win.X, c.win.Y, size)
		s.gpu = nil
		g.scale = float64(pixels.X) / float64(points.X)
		f := newFrame(t, host.device, c.win)
		f.draw(g)
		img := f.read()
		play := buttons[slices.IndexFunc(buttons, func(b button) bool { return b.key == keyPlay })]
		for _, part := range []struct {
			name   string
			points image.Rectangle
			color  color.RGBA
		}{{"viewport", s.viewRect(size), color.RGBA{255, 0, 255, 255}}, {"Play", play.bounds.Inset(1), color.RGBA{0xff, 0x90, 0x3e, 255}}} {
			var got image.Rectangle
			at := image.Rect(int(float64(part.points.Min.X)*g.scale)-4, int(float64(part.points.Min.Y)*g.scale)-4,
				int(float64(part.points.Max.X)*g.scale)+4, int(float64(part.points.Max.Y)*g.scale)+4).Intersect(img.Rect)
			for y := at.Min.Y; y < at.Max.Y; y++ {
				for x := at.Min.X; x < at.Max.X; x++ {
					if img.RGBAAt(x, y) == part.color {
						got = got.Union(image.Rect(x, y, x+1, y+1))
					}
				}
			}
			for i, edge := range [4][2]int{{got.Min.X, part.points.Min.X}, {got.Min.Y, part.points.Min.Y}, {got.Max.X, part.points.Max.X}, {got.Max.Y, part.points.Max.Y}} {
				if d := float64(edge[0]) - float64(edge[1])*g.scale; d <= -1.01 || d >= 1.01 {
					t.Errorf("window %v at %v: edge %d of %s is %d, want %.2f", c.win, c.scale, i, part.name, edge[0], float64(edge[1])*g.scale)
				}
			}
		}
	}
}

// BenchmarkPaint times one repaint of each view at 1280 by 800: on the CPU
// layer without its upload, and on the GPU until the device is idle. The
// frames are drawn again without a repaint too.
func BenchmarkPaint(b *testing.B) {
	size := image.Pt(1280, 800)
	host := hardwareGPU(b)
	g, err := newGPU(host)
	if err != nil {
		b.Skip(err)
	}
	defer g.close()
	f := newFrame(b, host.device, size)
	for _, v := range hudViews(b) {
		s := v.s
		b.Run(v.name+"/CPU", func(b *testing.B) {
			for b.Loop() {
				s.paint(size)
			}
		})
		status := s.status
		for _, c := range []struct {
			name    string
			repaint bool
		}{{"GPU", true}, {"GPUUnchanged", false}} {
			b.Run(v.name+"/"+c.name, func(b *testing.B) {
				s.gpu = g
				defer func() { s.gpu, s.status = nil, status }()
				for i := 0; b.Loop(); i++ {
					if c.repaint {
						s.status = []string{"one", "two"}[i%2] // else nothing is drawn again
						s.paint(size)
						if err := g.commit(); err != nil {
							b.Fatal(err)
						}
					}
					f.draw(g)
					if err := host.device.WaitIdle(); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
