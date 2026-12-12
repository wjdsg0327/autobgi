//go:build !windows

package bgiStatus

// Administrator elevation is a Windows-specific concept for this application.
// Other platforms should not display the Windows elevation warning.
func isRunningAsAdministrator() bool {
	return true
}
