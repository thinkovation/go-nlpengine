package nlpengine

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Results holds what an analyzer produced. Files are read eagerly when
// Analyze returns, so a Results value is a stable snapshot.
type Results struct {
	// OutputText is what the analyzer wrote to its output stream. Most
	// analyzers leave it empty and write files instead; parse-en-us returns
	// XML here.
	OutputText string
	// FinalTree is the contents of output/final.tree, or "" if absent.
	FinalTree string
	// OutputJSON is the raw contents of output/output.json, or nil if the
	// analyzer did not write one.
	OutputJSON []byte
	// OutputDir is the analyzer output directory the files were read from.
	// Its contents are replaced by the next Analyze call for this analyzer.
	OutputDir string
}

// Output unmarshals output.json into v. It returns ErrNoOutput if the
// analyzer did not write output.json.
func (r *Results) Output(v any) error {
	if r.OutputJSON == nil {
		return ErrNoOutput
	}
	if err := json.Unmarshal(r.OutputJSON, v); err != nil {
		return fmt.Errorf("nlpengine: decoding output.json: %w", err)
	}
	return nil
}

func readResults(outText, outDir string) (*Results, error) {
	r := &Results{OutputText: outText, OutputDir: outDir}
	tree, err := readOptional(filepath.Join(outDir, "final.tree"))
	if err != nil {
		return nil, err
	}
	if tree != nil {
		r.FinalTree = string(tree)
	}
	if r.OutputJSON, err = readOptional(filepath.Join(outDir, "output.json")); err != nil {
		return nil, err
	}
	return r, nil
}

func readOptional(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("nlpengine: %w", err)
	}
	return b, nil
}
