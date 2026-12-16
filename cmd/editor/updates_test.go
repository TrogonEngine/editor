package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/trogonengine/editor/studio"
)

func TestWatchStudioSettings(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	changes := make(chan studio.LiveChange, 1)
	done := make(chan struct{})
	go func() { defer close(done); watch(ctx, dir, changes, 5*time.Millisecond) }()
	expect := func(data []byte) {
		t.Helper()
		select {
		case c := <-changes:
			if c.Version != "" || !bytes.Equal(c.Data, data) || (c.Data == nil) != (data == nil) {
				t.Fatal("unexpected settings", c)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no change delivered")
		}
	}
	name := filepath.Join(dir, "studio.live.json")
	for _, text := range []string{`{"theme":{"status":"#f3c047"}}`, `{"theme":{"status":"#113344"}}`} {
		if err := os.WriteFile(name+".next", []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(name+".next", name); err != nil {
			t.Fatal(err)
		}
		expect([]byte(text))
	}
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	expect(nil)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("watcher did not stop")
	}
}
