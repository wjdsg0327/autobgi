//go:build !windows || !h264 || !cgo

package OneRemote

func rdpH264BackendCompiled() bool { return false }
