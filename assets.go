package nlpengine

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// The bundled analyzers and engine data (copied from py-package-nlpengine's
// NLPPlus/analyzers and NLPPlus/data). "all:" keeps files whose names start
// with "." or "_".
//
//go:embed all:analyzers all:data
var assets embed.FS

// extractAssets writes the bundled analyzers/ and data/ into dir.
func extractAssets(dir string) error {
	for _, root := range []string{"analyzers", "data"} {
		if err := copyFS(root, filepath.Join(dir, root)); err != nil {
			return err
		}
	}
	return nil
}

// CopyLibraryAnalyzers copies the bundled analyzers into dst (which will
// directly contain the analyzer folders), so they can be edited without
// being replaced by a package upgrade. Use the result with WithAnalyzersDir.
//
// If dst already exists and overwrite is false, it returns an error. With
// overwrite, bundled files are written over existing ones; nothing else in
// dst is deleted.
func CopyLibraryAnalyzers(dst string, overwrite bool) error {
	if _, err := os.Stat(dst); err == nil && !overwrite {
		return fmt.Errorf("nlpengine: %s already exists", dst)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("nlpengine: %w", err)
	}
	return copyFS("analyzers", dst)
}

func copyFS(root, dst string) error {
	return fs.WalkDir(assets, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, filepath.FromSlash(p))
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := assets.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.WriteFile(target, b, 0o644); err != nil {
			return fmt.Errorf("nlpengine: writing %s: %w", target, err)
		}
		return nil
	})
}
