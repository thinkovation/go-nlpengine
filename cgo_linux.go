//go:build linux && amd64 && !nlpengine_custom_link

package nlpengine

// Static archives produced by `cmake --install build --prefix .`, plus the
// system ICU (Debian/Ubuntu: libicu-dev; RHEL: libicu-devel).
//
// Build with -tags nlpengine_custom_link and set CGO_LDFLAGS yourself to
// link against libraries in another location.

/*
#cgo LDFLAGS: -L${SRCDIR}/lib/linux_amd64
#cgo LDFLAGS: -Wl,--start-group -lnlpengine_c -llite -lwords -lconsh -lkbm -lprim -Wl,--end-group
#cgo LDFLAGS: -licuio -licui18n -licuuc -licudata -lstdc++ -lm -ldl -lpthread
*/
import "C"
