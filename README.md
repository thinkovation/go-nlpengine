# go-nlpengine

Go binding for the [NLP++](https://github.com/VisualText/nlp-engine) text
analysis engine — the Go counterpart of the
[NLPPlus Python package](https://github.com/VisualText/py-package-nlpengine).

NLP++ analyzers are human-readable rule files that you can edit and debug
with the VisualText VSCode extension. This package bundles the same starter
analyzers as the Python package: `parse-en-us`, `address-parser`,
`emailaddress`, `links`, and `telephone`.

## Usage

```go
import nlpengine "github.com/thinkovation/go-nlpengine"

e, err := nlpengine.New() // temp working folder with the bundled analyzers
if err != nil { log.Fatal(err) }
defer e.Close()

// Full English parse: returns XML as stream output.
res, _ := e.Analyze(nlpengine.DefaultAnalyzer, "Hello world!")
fmt.Println(res.OutputText)

// Domain analyzers write output.json and final.tree.
res, err = e.Analyze("telephone", "Call me at (555) 123-4567")
var out map[string]any
err = res.Output(&out)
fmt.Println(res.FinalTree)
```

Options for `New`:

| Option | Meaning |
|---|---|
| `WithWorkingFolder(dir)` | Use `dir` (containing `analyzers/` and `data/`) instead of a temp folder |
| `WithInitialize()` | Copy the bundled analyzers and data into the working folder |
| `WithAnalyzersDir(dir)` | Resolve analyzer names in `dir`, e.g. one created by `CopyLibraryAnalyzers` |
| `WithVerbose()` | Show the engine's diagnostic output |

To customise the bundled analyzers, copy them somewhere safe and point the
engine at them:

```go
nlpengine.CopyLibraryAnalyzers("/home/me/analyzers", false)
e, _ := nlpengine.New(nlpengine.WithAnalyzersDir("/home/me/analyzers"))
text, _ := e.InputText("telephone", "text.txt") // sample input from the analyzer
```

Try it from the command line:

    echo "Call me at (555) 123-4567" | go run ./cmd/nlp-demo -a telephone

### Concurrency and side effects

The C++ engine is not known to be thread-safe, so every engine call in the
process is serialized behind one lock. It is safe to call `Analyze` from
many goroutines, but calls do not run in parallel. The engine also writes
scratch files (`./dummy.txt`, `./tmp/`, `vtrun_logfile.out`) to the
process's **current directory**, and prints diagnostics to stdout even when
not verbose.

### Line endings

The bundled analyzers expect `\n` line endings. Text with `\r\n` (e.g. read
from a Windows file) can produce incomplete results, so normalize it first:
`strings.ReplaceAll(text, "\r\n", "\n")`.

## Building

cgo is required. The native code is built with CMake into `lib/<goos>_<goarch>/`,
which the Go package links against.

    git clone --recurse-submodules https://github.com/thinkovation/go-nlpengine.git

### Linux (amd64)

    sudo apt install libicu-dev cmake g++      # or: yum install libicu-devel
    cmake -B build -DCMAKE_BUILD_TYPE=Release
    cmake --build build -j
    cmake --install build --prefix .
    go test ./...

Everything except ICU is linked statically into your Go binary; the target
machine needs the ICU shared libraries (`libicu*`).

### Windows (amd64)

MinGW (used by cgo) cannot link MSVC C++ libraries, so the engine is built
with MSVC into `nlpengine_c.dll`, which exposes a plain C API that cgo links
to directly. You need Visual Studio (C++ workload), CMake, vcpkg, and a
MinGW-w64 `gcc` on `PATH` for cgo.

    vcpkg install icu:x64-windows-release
    cmake -B build -A x64 -DCMAKE_TOOLCHAIN_FILE=<vcpkg>/scripts/buildsystems/vcpkg.cmake -DVCPKG_TARGET_TRIPLET=x64-windows-release
    cmake --build build --config Release
    cmake --install build --config Release --prefix .
    copy <vcpkg>\installed\x64-windows-release\bin\icu*.dll lib\windows_amd64\
    set PATH=%CD%\lib\windows_amd64;%PATH%
    go test ./...

Ship `nlpengine_c.dll` and the `icu*.dll` files next to your executable.

### Prebuilt libraries

Tagged releases attach `linux_amd64.zip` and `windows_amd64.zip`; unzip
into `lib/<goos>_<goarch>/` to skip the CMake step. To link against
libraries elsewhere, build with `-tags nlpengine_custom_link` and set
`CGO_LDFLAGS` yourself.

## Layout

| Path | Contents |
|---|---|
| `capi/` | `extern "C"` shim over `NLP_ENGINE` + C smoke test |
| `*.go` | Go package (`Engine`, `Results`, embedded assets) |
| `analyzers/`, `data/` | Bundled analyzers and engine data (embedded via `go:embed`) |
| `nlp-engine/` | Engine source (git submodule, pinned) |
| `testdata/` | Expected outputs, shared with the Python package's tests |
