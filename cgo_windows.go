//go:build windows && amd64 && !nlpengine_custom_link

package nlpengine

// nlpengine_c.dll is built with MSVC and exposes a pure C ABI, which MinGW
// gcc (used by cgo) can link to directly. At run time nlpengine_c.dll and the
// ICU DLLs (icuuc*.dll, icuin*.dll, icudt*.dll, icuio*.dll) must be next to
// the executable or on PATH.

/*
#cgo LDFLAGS: -L${SRCDIR}/lib/windows_amd64 -lnlpengine_c
*/
import "C"
