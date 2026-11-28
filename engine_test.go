package nlpengine

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// Ported from py-package-nlpengine/tests/test_engine.py; expected outputs in
// testdata/ are copied from that repo's tests/data.

var shared *Engine

func TestMain(m *testing.M) {
	var err error
	shared, err = New()
	if err != nil {
		panic(err)
	}
	code := m.Run()
	_ = shared.Close()
	os.Exit(code)
}

// readTestdata reads a file with CRLF normalized to LF, matching Python's
// open(path, "rt") in the original tests. The analyzers' line rules do not
// expect "\r", and some testdata files are committed with CRLF.
func readTestdata(t *testing.T, parts ...string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(append([]string{"testdata"}, parts...)...))
	if err != nil {
		t.Fatal(err)
	}
	return normEOL(string(b))
}

// normEOL converts CRLF to LF. On Windows the engine writes its output files
// in text mode, so they contain CRLF.
func normEOL(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

func TestParseEnUS(t *testing.T) {
	res, err := shared.Analyze(DefaultAnalyzer, "Hello world!")
	if err != nil {
		t.Fatal(err)
	}
	if want := readTestdata(t, "out.xml"); normEOL(res.OutputText) != want {
		t.Errorf("parse-en-us output mismatch\n got: %q\nwant: %q", res.OutputText, want)
	}
}

func TestBundledAnalyzers(t *testing.T) {
	// emailaddress is disabled in the Python suite as well.
	for _, name := range []string{"address-parser", "telephone", "links"} {
		t.Run(name, func(t *testing.T) {
			res, err := shared.Analyze(name, readTestdata(t, name, "text.txt"))
			if err != nil {
				t.Fatal(err)
			}
			if res.OutputText != "" {
				t.Errorf("unexpected stream output: %q", res.OutputText)
			}
			var got, want any
			if err := res.Output(&got); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(readTestdata(t, name, "text.txt_log", "output.json")), &want); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("output.json mismatch\n got: %v\nwant: %v", got, want)
			}
		})
	}
}

func TestWorkingFolder(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(filepath.Join(dir, "analyzers"), os.DirFS(filepath.Join("testdata", "analyzers"))); err != nil {
		t.Fatal(err)
	}
	if err := copyFS("data", filepath.Join(dir, "data")); err != nil {
		t.Fatal(err)
	}
	e, err := New(WithWorkingFolder(dir))
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()

	res, err := e.Analyze("basic", readTestdata(t, "basic", "text.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if want := readTestdata(t, "basic", "text.txt_log", "final.tree"); normEOL(res.FinalTree) != want {
		t.Errorf("final.tree mismatch\n got: %q\nwant: %q", res.FinalTree, want)
	}
}

func TestMissingWorkingFolderContents(t *testing.T) {
	if _, err := New(WithWorkingFolder(t.TempDir())); err == nil {
		t.Fatal("expected error for empty working folder")
	}
}

func TestUnknownAnalyzer(t *testing.T) {
	_, err := shared.Analyze("no-such-analyzer", "text")
	if !errors.Is(err, ErrAnalyzerNotFound) {
		t.Fatalf("got %v, want ErrAnalyzerNotFound", err)
	}
}

func TestInvalidNames(t *testing.T) {
	for _, name := range []string{"", ".", "..", "../x", "a/b", `a\b`, "/abs"} {
		if _, err := shared.Analyze(name, "x"); !errors.Is(err, ErrInvalidName) {
			t.Errorf("Analyze(%q): got %v, want ErrInvalidName", name, err)
		}
		if _, err := shared.InputText("telephone", name); !errors.Is(err, ErrInvalidName) {
			t.Errorf("InputText(_, %q): got %v, want ErrInvalidName", name, err)
		}
	}
}

func TestResultsAreSnapshots(t *testing.T) {
	first, err := shared.Analyze("telephone", "Call (555) 123-4567 now.\n")
	if err != nil {
		t.Fatal(err)
	}
	before := string(first.OutputJSON)
	if _, err := shared.Analyze("telephone", "No numbers here.\n"); err != nil {
		t.Fatal(err)
	}
	if string(first.OutputJSON) != before {
		t.Error("earlier Results changed after a later Analyze call")
	}
}

func TestConcurrentAnalyze(t *testing.T) {
	text := readTestdata(t, "telephone", "text.txt")
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := shared.Analyze("telephone", text); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestInputText(t *testing.T) {
	s, err := shared.InputText("telephone", "text.txt")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(s) == "" {
		t.Error("expected sample input text")
	}
}

func TestCopyLibraryAnalyzers(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "my-analyzers")
	if err := CopyLibraryAnalyzers(dst, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "telephone", "spec", "analyzer.seq")); err != nil {
		t.Fatal(err)
	}
	if err := CopyLibraryAnalyzers(dst, false); err == nil {
		t.Error("expected error when dst exists and overwrite is false")
	}
	keep := filepath.Join(dst, "mine.txt")
	if err := os.WriteFile(keep, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CopyLibraryAnalyzers(dst, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Error("overwrite deleted a user file")
	}

	e, err := New(WithAnalyzersDir(dst))
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if _, err := e.Analyze("telephone", "Call (555) 123-4567.\n"); err != nil {
		t.Fatal(err)
	}
}

func TestCloseIdempotent(t *testing.T) {
	e, err := New()
	if err != nil {
		t.Fatal(err)
	}
	dir := e.WorkingFolder()
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Analyze("telephone", "x"); !errors.Is(err, ErrClosed) {
		t.Errorf("got %v, want ErrClosed", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("temporary working folder not removed")
	}
}
