package OneRemote

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	logon32LogonNetwork    = 3
	logon32ProviderDefault = 0
)

var (
	ErrRDPCredentialsRejected = errors.New("RDP Windows 凭据被拒绝")
	advapi32DLL               = windows.NewLazySystemDLL("advapi32.dll")
	procLogonUserW            = advapi32DLL.NewProc("LogonUserW")
)

type credentialValidator func(profile Profile, password string) error

func validateWindowsCredentials(profile Profile, password string) error {
	username, err := windows.UTF16PtrFromString(strings.TrimSpace(profile.Username))
	if err != nil {
		return err
	}
	domainValue := strings.TrimSpace(profile.Domain)
	if domainValue == "" {
		domainValue = "."
	}
	domain, err := windows.UTF16PtrFromString(domainValue)
	if err != nil {
		return err
	}
	passwordValue, err := windows.UTF16PtrFromString(password)
	if err != nil {
		return err
	}
	var token windows.Handle
	result, _, callErr := procLogonUserW.Call(
		uintptr(unsafe.Pointer(username)),
		uintptr(unsafe.Pointer(domain)),
		uintptr(unsafe.Pointer(passwordValue)),
		logon32LogonNetwork,
		logon32ProviderDefault,
		uintptr(unsafe.Pointer(&token)),
	)
	if result != 0 {
		_ = windows.CloseHandle(token)
		return nil
	}
	if callErr == nil {
		callErr = windows.GetLastError()
	}
	if isTerminalCredentialSystemError(callErr) {
		return fmt.Errorf("%w: %v", ErrRDPCredentialsRejected, callErr)
	}
	return fmt.Errorf("Windows 凭据预检无法确定: %w", callErr)
}

func isTerminalCredentialSystemError(err error) bool {
	return errors.Is(err, windows.ERROR_LOGON_FAILURE) ||
		errors.Is(err, windows.ERROR_ACCOUNT_RESTRICTION) ||
		errors.Is(err, windows.ERROR_INVALID_LOGON_HOURS) ||
		errors.Is(err, windows.ERROR_INVALID_WORKSTATION) ||
		errors.Is(err, windows.ERROR_PASSWORD_EXPIRED) ||
		errors.Is(err, windows.ERROR_ACCOUNT_DISABLED) ||
		errors.Is(err, windows.ERROR_ACCOUNT_EXPIRED) ||
		errors.Is(err, windows.ERROR_PASSWORD_MUST_CHANGE) ||
		errors.Is(err, windows.ERROR_ACCOUNT_LOCKED_OUT)
}
