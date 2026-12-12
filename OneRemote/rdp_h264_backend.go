//go:build windows && h264 && cgo

package OneRemote

// The optional FFmpeg backend registers itself with grdp from init(). Keeping
// this behind a build tag preserves the default pure-Go build for machines
// that do not ship FFmpeg development/runtime libraries.
import _ "github.com/nakagami/grdp/plugin/rdpgfx/ffmpeg"

func rdpH264BackendCompiled() bool { return true }
