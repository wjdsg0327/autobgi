//go:build windows

package bgipath

import (
	"errors"
	"runtime"
	"syscall"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
)

// resolveShortcut 使用 WScript.Shell COM 接口读取快捷方式目标。
func resolveShortcut(path string) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED)
	changedMode := err != nil && uintptrFromError(err) == 0x80010106
	if err != nil && uintptrFromError(err) != 1 && !changedMode {
		return "", err
	}
	if !changedMode {
		defer ole.CoUninitialize()
	}
	shell, err := oleutil.CreateObject("WScript.Shell")
	if err != nil {
		return "", err
	}
	defer shell.Release()
	dispatch, err := shell.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return "", err
	}
	defer dispatch.Release()
	shortcut, err := oleutil.CallMethod(dispatch, "CreateShortcut", path)
	if err != nil {
		return "", err
	}
	defer shortcut.ToIDispatch().Release()
	target, err := oleutil.GetProperty(shortcut.ToIDispatch(), "TargetPath")
	if err != nil {
		return "", err
	}
	defer target.Clear()
	value := target.ToString()
	if value == "" {
		return "", errors.New("快捷方式目标路径为空")
	}
	return value, nil
}

// uintptrFromError 读取 COM HRESULT，以兼容 go-ole 未导出的 HRESULT 常量。
func uintptrFromError(err error) uintptr {
	if errno, ok := err.(syscall.Errno); ok {
		return uintptr(errno)
	}
	return 0
}
