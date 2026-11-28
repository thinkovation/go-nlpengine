// Package nlpengine is a Go binding for the NLP++ text analysis engine
// (https://github.com/VisualText/nlp-engine).
//
// An Engine runs NLP++ analyzers that live in a working folder containing
// "analyzers" and "data" directories. By default a temporary working folder
// is created and populated with the bundled analyzers: address-parser,
// emailaddress, links, parse-en-us and telephone.
//
//	e, err := nlpengine.New()
//	if err != nil { ... }
//	defer e.Close()
//	res, err := e.Analyze("telephone", "Call (555) 123-4567")
//	var out map[string]any
//	err = res.Output(&out)
//
// The underlying C++ engine is not known to be thread-safe and writes scratch
// files (./dummy.txt, ./tmp) relative to the process working directory, so
// all engine calls in a process are serialized with a single lock.
package nlpengine

/*
#cgo CFLAGS: -I${SRCDIR}/capi
#include <stdlib.h>
#include "nlpengine_c.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unsafe"
)

// DefaultAnalyzer is the full English parser bundled with the package.
const DefaultAnalyzer = "parse-en-us"

var (
	// ErrAnalyzerNotFound is returned when the analyzer directory or its
	// spec/analyzer.seq file does not exist.
	ErrAnalyzerNotFound = errors.New("nlpengine: analyzer not found")
	// ErrInvalidName is returned for analyzer or file names that are empty
	// or contain path separators or "..".
	ErrInvalidName = errors.New("nlpengine: invalid name")
	// ErrClosed is returned when using an Engine after Close.
	ErrClosed = errors.New("nlpengine: engine is closed")
	// ErrNoOutput is returned by Results.Output when the analyzer did not
	// write output.json.
	ErrNoOutput = errors.New("nlpengine: analyzer produced no output.json")
)

// engineMu serializes every call into the C++ engine process-wide.
var engineMu sync.Mutex

// Engine is an NLP++ engine bound to one working folder.
type Engine struct {
	mu           sync.Mutex // guards h and closed
	h            *C.nlp_engine
	closed       bool
	workDir      string
	analyzersDir string
	tmp          bool
}

type config struct {
	workDir      string
	analyzersDir string
	initialize   bool
	verbose      bool
}

// Option configures New.
type Option func(*config)

// WithWorkingFolder uses dir as the working folder instead of a temporary
// one. dir must contain "analyzers" and "data" unless WithInitialize is also
// given.
func WithWorkingFolder(dir string) Option { return func(c *config) { c.workDir = dir } }

// WithInitialize copies the bundled analyzers and data into the working
// folder. Existing files with the same names are overwritten.
func WithInitialize() Option { return func(c *config) { c.initialize = true } }

// WithAnalyzersDir resolves analyzer names in dir (which directly contains
// analyzer folders) instead of <working folder>/analyzers. The working
// folder's "data" directory is still used.
func WithAnalyzersDir(dir string) Option { return func(c *config) { c.analyzersDir = dir } }

// WithVerbose lets the engine print its diagnostic output.
func WithVerbose() Option { return func(c *config) { c.verbose = true } }

// New creates an Engine. Call Close when done to release native resources
// and remove any temporary working folder.
func New(opts ...Option) (*Engine, error) {
	var cfg config
	for _, o := range opts {
		o(&cfg)
	}

	e := &Engine{}
	if cfg.workDir == "" {
		dir, err := os.MkdirTemp("", "nlpengine-")
		if err != nil {
			return nil, fmt.Errorf("nlpengine: creating temp dir: %w", err)
		}
		cfg.workDir, cfg.initialize, e.tmp = dir, true, true
	}
	abs, err := filepath.Abs(cfg.workDir)
	if err != nil {
		return nil, e.cleanupErr(err)
	}
	e.workDir = abs

	if cfg.initialize {
		if err := extractAssets(e.workDir); err != nil {
			return nil, e.cleanupErr(err)
		}
	}
	for _, sub := range []string{"analyzers", "data"} {
		if st, err := os.Stat(filepath.Join(e.workDir, sub)); err != nil || !st.IsDir() {
			return nil, e.cleanupErr(fmt.Errorf("nlpengine: %q directory not found in %s", sub, e.workDir))
		}
	}

	e.analyzersDir = filepath.Join(e.workDir, "analyzers")
	if cfg.analyzersDir != "" {
		if e.analyzersDir, err = filepath.Abs(cfg.analyzersDir); err != nil {
			return nil, e.cleanupErr(err)
		}
	}

	cdir := C.CString(e.workDir)
	defer C.free(unsafe.Pointer(cdir))
	silent := C.int(1)
	if cfg.verbose {
		silent = 0
	}

	engineMu.Lock()
	var cerr *C.char
	h := C.nlp_engine_new(cdir, silent, &cerr)
	engineMu.Unlock()
	if h == nil {
		return nil, e.cleanupErr(fmt.Errorf("nlpengine: %s", takeCString(cerr)))
	}
	e.h = h
	runtime.SetFinalizer(e, func(e *Engine) { _ = e.Close() })
	return e, nil
}

func (e *Engine) cleanupErr(err error) error {
	if e.tmp {
		_ = os.RemoveAll(e.workDir)
	}
	return err
}

// WorkingFolder returns the absolute working folder path.
func (e *Engine) WorkingFolder() string { return e.workDir }

// AnalyzersDir returns the directory in which analyzer names are resolved.
func (e *Engine) AnalyzersDir() string { return e.analyzersDir }

// Analyze runs the named analyzer over text. The analyzer's output directory
// is cleared first, and its result files are read before Analyze returns, so
// Results stay valid after later calls.
func (e *Engine) Analyze(analyzer, text string) (*Results, error) {
	if err := validName(analyzer); err != nil {
		return nil, err
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return nil, ErrClosed
	}

	anaDir := filepath.Join(e.analyzersDir, analyzer)
	if _, err := os.Stat(filepath.Join(anaDir, "spec", "analyzer.seq")); err != nil {
		return nil, fmt.Errorf("%w: %s", ErrAnalyzerNotFound, anaDir)
	}
	outDir := filepath.Join(anaDir, "output")

	engineMu.Lock()
	defer engineMu.Unlock()

	if err := os.RemoveAll(outDir); err != nil {
		return nil, fmt.Errorf("nlpengine: clearing output dir: %w", err)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, fmt.Errorf("nlpengine: creating output dir: %w", err)
	}

	// Like the Python binding, pass the bare name for analyzers in the
	// working folder. For WithAnalyzersDir, pass the absolute path, which
	// the engine uses as-is.
	engineName := analyzer
	if e.analyzersDir != filepath.Join(e.workDir, "analyzers") {
		engineName = anaDir
	}
	cana := C.CString(engineName)
	defer C.free(unsafe.Pointer(cana))
	var cin *C.char
	if len(text) > 0 {
		cin = C.CString(text)
		defer C.free(unsafe.Pointer(cin))
	}

	runtime.LockOSThread()
	var (
		cout    *C.char
		coutLen C.size_t
		cerr    *C.char
	)
	rc := C.nlp_engine_analyze(e.h, cana, cin, C.size_t(len(text)), &cout, &coutLen, &cerr)
	runtime.UnlockOSThread()

	output := C.GoStringN(cout, C.int(coutLen))
	C.nlp_string_free(cout)
	msg := takeCString(cerr)

	switch rc {
	case C.NLP_OK:
	case C.NLP_ERR_ANALYZER_NOT_FOUND:
		return nil, fmt.Errorf("%w: %s", ErrAnalyzerNotFound, msg)
	default:
		return nil, fmt.Errorf("nlpengine: analyze %q failed (code %d): %s", analyzer, int(rc), msg)
	}
	return readResults(output, outDir)
}

// InputText returns the contents of <analyzer>/input/<file>, which is handy
// for reusing the sample text used while developing an analyzer.
func (e *Engine) InputText(analyzer, file string) (string, error) {
	if err := validName(analyzer); err != nil {
		return "", err
	}
	if err := validName(file); err != nil {
		return "", err
	}
	b, err := os.ReadFile(filepath.Join(e.analyzersDir, analyzer, "input", file))
	if err != nil {
		return "", fmt.Errorf("nlpengine: %w", err)
	}
	return string(b), nil
}

// Close releases the native engine and removes a temporary working folder.
// It is safe to call more than once.
func (e *Engine) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return nil
	}
	e.closed = true
	runtime.SetFinalizer(e, nil)

	engineMu.Lock()
	C.nlp_engine_free(e.h)
	engineMu.Unlock()
	e.h = nil

	if e.tmp {
		return os.RemoveAll(e.workDir)
	}
	return nil
}

func takeCString(s *C.char) string {
	if s == nil {
		return "unknown error"
	}
	defer C.nlp_string_free(s)
	return C.GoString(s)
}

// validName rejects names that could escape the analyzers directory. This
// matters because Analyze deletes <analyzer>/output.
func validName(name string) error {
	if name == "" || name == "." || name == ".." ||
		strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") ||
		filepath.IsAbs(name) || filepath.VolumeName(name) != "" {
		return fmt.Errorf("%w: %q", ErrInvalidName, name)
	}
	return nil
}
