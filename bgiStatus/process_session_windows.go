//go:build windows

package bgiStatus

import (
	"os"

	"golang.org/x/sys/windows"
)

func currentProcessSessionID() (uint32, bool) {
	var sessionID uint32
	if err := windows.ProcessIdToSessionId(uint32(os.Getpid()), &sessionID); err != nil {
		return 0, false
	}
	return sessionID, true
}
