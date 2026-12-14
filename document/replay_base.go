package document

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/trogonengine/core"
)

// Keep one immutable preimage for the active journal tail. It must reach
// disk before any record referencing it, including after segment rotation.
// Only the journal I/O thread touches preimage while the writer runs.
func (j *journal) persistBase() error {
	if j.preimage == nil {
		return nil
	}
	if err := core.WriteFileAtomic(j.path+".snapshot", j.preimage); err != nil {
		return err
	}
	j.preimage = nil
	return nil
}

// A changed checkout is never the input to replay. If an unsaved tail
// exists, restore its exact base in the edit world and defer publication
// to the same three-way merge used by a live document.
func replayBase(path string, disk []byte, recovery Recovery) ([]byte, bool, error) {
	if recovery.From != "" {
		return disk, false, nil
	}
	raw, err := os.ReadFile(path + ".base")
	if errors.Is(err, os.ErrNotExist) {
		return disk, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var m marker
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, false, err
	}
	if err := m.validate(); err != nil {
		return nil, false, err
	}
	if m.Base == sha256.Sum256(disk) {
		return disk, false, nil
	}
	if len(m.Segments) == 0 && m.Count != 0 {
		// Legacy unsegmented saves have no separately identifiable tail.
		return disk, false, nil
	}
	var offset int64
	if n := len(m.Segments); n != 0 {
		offset = m.Segments[n-1].End
	}
	info, err := os.Stat(path + partSuffix(offset))
	if errors.Is(err, os.ErrNotExist) || err == nil && info.Size() == 0 {
		return disk, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !recovery.Replay && !recovery.Safe {
		return nil, false, fmt.Errorf("%w: %w", ErrExternal, ErrRecovery)
	}
	original, err := os.ReadFile(path + ".snapshot")
	if err != nil {
		return nil, false, fmt.Errorf("%w: missing journal base: %w", ErrExternal, err)
	}
	if sha256.Sum256(original) != m.Base {
		return nil, false, fmt.Errorf("%w: journal base checksum mismatch", ErrExternal)
	}
	return original, true, nil
}

// finishSave completes a Save All that ended after replacing this scene
// but before its save marker: the scene on disk then holds exactly the
// replayed edits. Merging it as an external change would take the
// document's own publication for someone else's, losing whatever the
// edits removed and the undo history. Any other disk change stays
// pending for the three-way merge.
func (d *Document) finishSave(disk []byte) error {
	ours, err := d.Snapshot()
	if err != nil || !bytes.Equal(ours, disk) {
		return err
	}
	if err := d.journal.flush(); err != nil {
		return err
	}
	write, next, err := d.markerWrite(sha256.Sum256(disk), false)
	if err != nil {
		return err
	}
	if err := write.publish(); err != nil {
		return err
	}
	d.accept(next, disk, nil)
	return nil
}

// PendingMerge reports an isolated replay awaiting a checked save.
func (d *Document) PendingMerge() bool { return d.pendingMerge }
