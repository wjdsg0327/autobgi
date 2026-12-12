//go:build !windows

package bgiStatus

func currentProcessSessionID() (uint32, bool) {
	return 0, false
}
