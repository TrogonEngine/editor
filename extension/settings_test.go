package extension_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/trogonengine/core"
	"github.com/trogonengine/editor/extension"
	"github.com/trogonengine/editor/project/launch"
	"github.com/trogonengine/editor/project/module"
)

type provider struct {
	core.BasePlugin
	page module.Page
}

func (p provider) ID() string                { return p.page.ID }
func (p provider) Build(app *core.App) error { return extension.Settings(app).Register(p.page) }

func TestSettingsRegistration(t *testing.T) {
	for _, order := range [][2]int{{0, 1}, {1, 0}} {
		pages := launch.RendererPages()
		a := core.NewApp(provider{page: pages[order[0]]}, provider{page: pages[order[1]]})
		if err := a.Start(); err != nil {
			t.Fatal(err)
		}
		register := extension.Settings(a)
		if err := register.Register(pages[0]); err == nil || !strings.Contains(err.Error(), pages[0].ID) {
			t.Fatal("duplicate not attributed", err)
		}
		pages[0].Fields[0].Options[0].Label = "edited"
		register.List()[1].Fields[0].ID = "broken"
		if !reflect.DeepEqual(register.List(), launch.RendererPages()) {
			t.Fatal("unstable or mutable registration")
		}
		if err := a.Shutdown(); err != nil {
			t.Fatal(err)
		}
	}
}
