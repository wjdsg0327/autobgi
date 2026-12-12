//go:build windows

package bgiStatus

import "golang.org/x/sys/windows"

func isRunningAsAdministrator() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}
