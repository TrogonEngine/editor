package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/trogonengine/editor/browser"
)

func reimportMaterial(ctx context.Context, project, target, source string) error {
	root, err := os.OpenRoot(filepath.Join(project, "assets"))
	if err != nil {
		return err
	}
	defer root.Close()
	items, err := browser.ListContext(ctx, root)
	if err != nil {
		return err
	}
	for _, item := range items {
		if item.Path != filepath.ToSlash(target) {
			continue
		}
		info, err := os.Stat(source)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("expected a regular file: %s", source)
		}
		f, err := os.Open(source)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = browser.ReimportMaterial(ctx, root, item, f, func(step string) {
			fmt.Fprintln(os.Stderr, step, item.Path)
		})
		if err != nil {
			return err
		}
		fmt.Println(item.ID, item.Path)
		return nil
	}
	return fmt.Errorf("no tracked asset %q", target)
}
