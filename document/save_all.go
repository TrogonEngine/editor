package document

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/trogonengine/core"
	"github.com/trogonengine/editor/checkout"
	"github.com/trogonengine/editor/merge"
)

// Undo and redo reuse the original order. Crossing the same move twice
// cancels its dependency, including after recovery from the last save.
func (d *Document) trackMove(r record) {
	if r.Peer == "" {
		return
	}
	if d.pendingMoves == nil {
		d.pendingMoves = map[int64]string{}
	}
	if _, ok := d.pendingMoves[r.Order]; ok {
		delete(d.pendingMoves, r.Order)
	} else {
		d.pendingMoves[r.Order] = r.Peer
	}
}

type sceneWrite struct {
	path          string
	before, after []byte
}

func (w sceneWrite) publish() error { return w.publishChecked(nil) }
func (w sceneWrite) publishChecked(guard func(string) error) error {
	return core.WriteFileAtomicChecked(w.path, w.after, func() error {
		if err := checkout.Check(filepath.Dir(w.path), false); err != nil {
			return err
		}
		if guard != nil {
			if err := guard(w.path); err != nil {
				return err
			}
		}
		disk, err := os.ReadFile(w.path)
		if errors.Is(err, os.ErrNotExist) || err == nil && !bytes.Equal(disk, w.before) {
			return ErrExternal
		}
		return err
	})
}

// SaveAll preflights every base before replacing anything. Keep the
// previous bytes until both scenes and save markers have been published.
// Rollback never overwrites a concurrent edit. Individual renames are
// atomic, but the filesystem cannot commit multiple files in one rename.
func SaveAll(docs []*Document) error { return saveDocuments(docs, false, nil) }

// Undoing back to the saved value leaves a clean scene but still appends
// records. Seal those on Save All without rewriting the scene bytes.
func saveDocuments(docs []*Document, checkClean bool, decisions map[*Document]Resolution) error {
	open := make(map[string]*Document, len(docs))
	for _, d := range docs {
		name := d.w.Name()
		if open[name] != nil {
			return fmt.Errorf("duplicate document %s", name)
		}
		open[name] = d
	}
	var writes, markers []sceneWrite
	replacements := map[*Document]*replacement{}
	bases := map[*Document][]byte{}
	saved := map[*Document]marker{}
	companions := map[string][]byte{}
	for _, d := range docs {
		sidecar, err := readSidecar(d.path + merge.GitSidecarSuffix)
		if err != nil {
			return err
		}
		if sidecar == nil && decisions[d].git != ([32]byte{}) {
			return ErrExternal
		}
		if sidecar == nil && !checkClean && !d.Dirty() && d.journal.end == d.journal.tail() {
			continue
		}
		if err := checkout.Check(filepath.Dir(d.path), false); err != nil {
			return err
		}
		if d.files != nil {
			files, err := d.readPrefabs()
			if err != nil {
				return err
			}
			if err := d.checkSources(files); err != nil {
				return err
			}
			for _, w := range d.prefabWrites {
				if sidecar != nil {
					return ErrExternal
				}
				if err := checkSidecar(w.path+merge.GitSidecarSuffix, nil); err != nil {
					return err
				}
				companions[w.path] = nil
				writes = append(writes, w)
			}
		}
		for order, name := range d.pendingMoves {
			if err := d.checkPaired(open[name], order); err != nil {
				return fmt.Errorf("%w: %s", err, name)
			}
		}
		if err := d.journal.flush(); err != nil {
			return err
		}
		var disk []byte
		if sidecar != nil {
			disk, err = readConflictFile(d.path, merge.MaxGitSceneBytes, false)
		} else {
			disk, err = os.ReadFile(d.path)
		}
		if errors.Is(err, os.ErrNotExist) || err == nil && sidecar == nil && !d.Dirty() && sha256.Sum256(disk) != d.base {
			return fmt.Errorf("%s: %w", d.w.Name(), ErrExternal)
		}
		if err != nil {
			return err
		}
		if len(d.prefabWrites) > 0 && sha256.Sum256(disk) != d.base {
			return ErrExternal
		}
		base := d.base
		if d.Dirty() || sidecar != nil {
			data, err := d.Snapshot()
			if err != nil {
				return err
			}
			companions[d.path] = sidecar
			if sidecar != nil {
				data, replacements[d], err = d.resolveGit(data, disk, sidecar, decisions[d])
				if err != nil {
					return err
				}
			} else if sha256.Sum256(disk) != d.base {
				data, replacements[d], err = d.reconcile(data, disk, decisions[d])
				if err != nil {
					return err
				}
			}
			bases[d] = data
			base = sha256.Sum256(data)
			writes = append(writes, sceneWrite{d.path, disk, data})
		}
		write, prepared, err := d.markerWrite(base, replacements[d] != nil)
		if err != nil {
			return err
		}
		saved[d] = prepared
		markers = append(markers, write)
	}
	guard := func(path string) error {
		if companion, ok := companions[path]; ok {
			return checkSidecar(path+merge.GitSidecarSuffix, companion)
		}
		return nil
	}
	if err := publishChecked(append(writes, markers...), guard); err != nil {
		return err
	}
	var archiveErr error
	for d, m := range saved {
		d.accept(m, bases[d], replacements[d])
		d.prefabWrites = nil
		if companion := companions[d.path]; companion != nil {
			if err := d.archiveSidecar(companion); err != nil {
				archiveErr = errors.Join(archiveErr, fmt.Errorf("saved %s but could not archive conflict: %w", d.path, err))
			}
		}
	}
	return archiveErr
}

// beforePublish lets a test end the process, in effect, just before a
// file of a save is replaced: no rollback runs and nothing else is written.
var beforePublish func(path string)

// checkPaired lets a room with a pending move save only together with
// the room on the other side. Normally both rooms are dirty with the same
// move pending. A Save All that ended part way can leave the peer saved,
// by its own marker or by finishSave on reopen, with its side of the move
// already on disk: then both rooms must agree on whether it is applied.
func (d *Document) checkPaired(peer *Document, order int64) error {
	if peer == nil {
		return ErrPaired
	}
	if peer.Dirty() && peer.pendingMoves[order] == d.w.Name() {
		return nil
	}
	if _, pending := peer.pendingMoves[order]; pending {
		return ErrPaired
	}
	ours, err := d.holdsMove(order, peer.w.Name())
	if err != nil {
		return err
	}
	theirs, err := peer.holdsMove(order, d.w.Name())
	if err != nil {
		return err
	}
	if ours != theirs {
		return ErrPaired
	}
	return nil
}

// holdsMove reports whether the room move with this order and peer is
// among the steps applied to d. Steps are in commit order, so the search
// stops at the first older one.
func (d *Document) holdsMove(order int64, peer string) (bool, error) {
	for i := d.history.cursor - 1; i >= 0; i-- {
		s, err := d.at(i)
		if err != nil {
			return false, err
		}
		r, err := d.journal.read(s)
		if err != nil {
			return false, err
		}
		if r.Order == order && r.Peer == peer {
			return true, nil
		}
		if r.Order != 0 && r.Order < order {
			break
		}
	}
	return false, nil
}

func publishScenes(writes []sceneWrite) error { return publishChecked(writes, nil) }
func publishChecked(writes []sceneWrite, guard func(string) error) error {
	for i, w := range writes {
		if beforePublish != nil {
			beforePublish(w.path)
		}
		if err := w.publishChecked(guard); err != nil {
			failure := fmt.Errorf("save %s: %w", w.path, err)
			// A directory sync failure can occur after a successful rename.
			if data, readErr := os.ReadFile(w.path); !errors.Is(err, ErrExternal) && readErr == nil && bytes.Equal(data, w.after) {
				i++
			}
			for j := i - 1; j >= 0; j-- {
				prev := writes[j]
				rollback := sceneWrite{prev.path, prev.after, prev.before}
				if err := rollback.publish(); err != nil {
					failure = errors.Join(failure, fmt.Errorf("restore %s: %w", prev.path, err))
				}
			}
			return failure
		}
	}
	return nil
}

func (d *Document) markerWrite(base [32]byte, barrier bool) (sceneWrite, marker, error) {
	j := &d.journal
	w := sceneWrite{path: j.path + ".base"}
	var m marker
	old, err := os.ReadFile(w.path)
	if err != nil {
		return w, m, err
	}
	if err := json.Unmarshal(old, &m); err != nil {
		return w, m, err
	}
	if m.validate() != nil || m.Base != d.base || m.Barrier != j.barrier || !slices.Equal(m.Segments, j.segments) {
		return w, m, ErrExternal
	}
	rev := d.current
	if barrier {
		rev = 0
	}
	next, err := j.prepareMarker(base, rev)
	if err != nil {
		return w, m, err
	}
	if barrier {
		next.Barrier = next.Count
	}
	w.before = old
	w.after, err = json.Marshal(next)
	return w, next, err
}
