package document

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/trogonengine/core"
	"github.com/trogonengine/core/contracts/world/worldtest"
	store "github.com/trogonengine/core/world"
)

func TestDeleteLeaf(t *testing.T) {
	app := core.NewApp(store.New(), arraysPlugin{})
	must(t, app.Start())
	defer app.Shutdown()
	root := t.TempDir()
	id, other := worldtest.ID(1), worldtest.ID(2)
	put := func(name, contents string) { must(t, os.WriteFile(filepath.Join(root, name), []byte(contents), 0600)) }
	put("main.scene", fmt.Sprintf(`{"schema_version":1,"entities":[{"id":"%s","components":{"world.transform":{"position":[1,2,3]}}}]}`, id))
	put("other.scene", fmt.Sprintf(`{"schema_version":1,"entities":[{"id":"%s","components":{"worldtest.arrays":{"targets":["%s"]}}}]}`, other, id))
	d, err := Open(app, root, "main.scene", false)
	must(t, err)
	if d.DeleteLeaf(id) == nil {
		t.Fatal("unloaded referrer ignored")
	}
	put("other.scene", `{"schema_version":1,"entities":[]}`)
	must(t, d.DeleteLeaf(id))
	must(t, d.Undo())
	must(t, d.Redo())
	must(t, d.Close())
	d, err = Open(app, root, "main.scene", true)
	must(t, err)
	if d.DeleteLeaf(id) == nil {
		t.Fatal("journal lost deletion")
	}
	must(t, d.Undo())
	must(t, d.DeleteLeaf(id))
}
