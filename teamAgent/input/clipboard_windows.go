//go:build windows

package input

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"auto-bgi/teamProto"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/windows"
)

// 剪贴板属于进程共享资源，所有会话通过同一互斥锁避免交错打开和清空。
var (
	clipboardMu             sync.Mutex
	clipboardKernel32       = windows.NewLazySystemDLL("kernel32.dll")
	procOpenClipboard       = inputUser32.NewProc("OpenClipboard")
	procCloseClipboard      = inputUser32.NewProc("CloseClipboard")
	procGetClipboardData    = inputUser32.NewProc("GetClipboardData")
	procSetClipboardData    = inputUser32.NewProc("SetClipboardData")
	procEmptyClipboard      = inputUser32.NewProc("EmptyClipboard")
	procClipboardAvailable  = inputUser32.NewProc("IsClipboardFormatAvailable")
	procCreateWindow        = inputUser32.NewProc("CreateWindowExW")
	procDestroyWindow       = inputUser32.NewProc("DestroyWindow")
	procGlobalAlloc         = clipboardKernel32.NewProc("GlobalAlloc")
	procGlobalLock          = clipboardKernel32.NewProc("GlobalLock")
	procGlobalUnlock        = clipboardKernel32.NewProc("GlobalUnlock")
	procGlobalSize          = clipboardKernel32.NewProc("GlobalSize")
	procGlobalFree          = clipboardKernel32.NewProc("GlobalFree")
	clipboardLockOnce       sync.Once
	clipboardLockError      error
	clipboardGlobalLockFunc func(uintptr) unsafe.Pointer
)

// WindowsClipboard 不常驻持有窗口或内存句柄，失败和退出时没有额外资源等待回收。
type WindowsClipboard struct{}

// NewClipboard 构造时不读取或修改本机剪贴板，方便按需启用同步。
func NewClipboard() Clipboard { return WindowsClipboard{} }

// ReadText 在固定线程打开、读取并关闭剪贴板，返回前复制出系统所有的内存。
func (WindowsClipboard) ReadText() (string, error) {
	var text string
	err := withClipboard(false, func() error {
		available, _, _ := procClipboardAvailable.Call(13)
		if available == 0 {
			return nil
		}
		handle, _, callErr := procGetClipboardData.Call(13)
		if handle == 0 {
			return fmt.Errorf("读取 Unicode 剪贴板句柄失败: %v", callErr)
		}
		var err error
		text, err = readClipboardHandle(handle)
		return err
	})
	return text, err
}

// readClipboardHandle 严格检查大小、终止符及代理对，拒绝损坏或超过协议上限的文本。
func readClipboardHandle(handle uintptr) (string, error) {
	size, _, callErr := procGlobalSize.Call(handle)
	if size < 2 || size%2 != 0 || size > uintptr(teamProto.MaxClipboardBytes*2+2) {
		return "", fmt.Errorf("剪贴板 UTF-16 缓冲区大小无效或超过上限: %d (%v)", size, callErr)
	}
	pointer, err := lockGlobalMemory(handle)
	if err != nil {
		return "", err
	}
	defer procGlobalUnlock.Call(handle)
	units := unsafe.Slice((*uint16)(pointer), int(size/2))
	end := 0
	for end < len(units) && units[end] != 0 {
		end++
	}
	if end == len(units) {
		return "", errors.New("剪贴板文本缺少 UTF-16 终止符")
	}
	if !validUTF16(units[:end]) {
		return "", errors.New("剪贴板文本包含无效 UTF-16 代理对")
	}
	text := string(utf16.Decode(units[:end]))
	if len(text) > teamProto.MaxClipboardBytes {
		return "", errors.New("剪贴板文本超过协议上限")
	}
	return text, nil
}

// WriteText 仅在成功转交给系统后放弃 HGLOBAL 所有权，其余路径都主动释放。
func (WindowsClipboard) WriteText(text string) error {
	if !utf8.ValidString(text) || len(text) > teamProto.MaxClipboardBytes || strings.ContainsRune(text, 0) {
		return errors.New("剪贴板文本无效、包含空字符或超过协议上限")
	}
	units, err := windows.UTF16FromString(text)
	if err != nil {
		return err
	}
	return withClipboard(true, func() error { return writeClipboardUnits(units) })
}

// writeClipboardUnits 先分配并填好内存，再清空旧内容，减少系统失败时丢失剪贴板的机会。
func writeClipboardUnits(units []uint16) error {
	handle, _, callErr := procGlobalAlloc.Call(0x0042, uintptr(len(units)*2))
	if handle == 0 {
		return fmt.Errorf("分配剪贴板内存失败: %v", callErr)
	}
	transferred := false
	defer func() {
		if !transferred {
			procGlobalFree.Call(handle)
		}
	}()
	pointer, err := lockGlobalMemory(handle)
	if err != nil {
		return err
	}
	copy(unsafe.Slice((*uint16)(pointer), len(units)), units)
	procGlobalUnlock.Call(handle)
	if ok, _, err := procEmptyClipboard.Call(); ok == 0 {
		return fmt.Errorf("清空剪贴板失败: %v", err)
	}
	if result, _, err := procSetClipboardData.Call(13, handle); result == 0 {
		return fmt.Errorf("设置 Unicode 剪贴板失败: %v", err)
	}
	transferred = true
	return nil
}

// lockGlobalMemory 使用有类型的原生返回值，避免把整数临时保存后转指针触发 race/checkptr。
func lockGlobalMemory(handle uintptr) (unsafe.Pointer, error) {
	clipboardLockOnce.Do(func() {
		clipboardLockError = procGlobalLock.Find()
		if clipboardLockError == nil {
			purego.RegisterFunc(&clipboardGlobalLockFunc, procGlobalLock.Addr())
		}
	})
	if clipboardLockError != nil {
		return nil, clipboardLockError
	}
	pointer := clipboardGlobalLockFunc(handle)
	if pointer == nil {
		return nil, errors.New("锁定剪贴板内存失败")
	}
	return pointer, nil
}

// withClipboard 写入时使用当前线程的隐藏窗口作为所有者，满足 EmptyClipboard 的 Win32 约定。
func withClipboard(write bool, action func() error) error {
	clipboardMu.Lock()
	defer clipboardMu.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var owner uintptr
	if write {
		class, err := windows.UTF16PtrFromString("STATIC")
		if err != nil {
			return err
		}
		var callErr error
		owner, _, callErr = procCreateWindow.Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, ^uintptr(2), 0, 0, 0)
		runtime.KeepAlive(class)
		if owner == 0 {
			return fmt.Errorf("创建剪贴板所有者窗口失败: %v", callErr)
		}
		defer procDestroyWindow.Call(owner)
	}
	if err := openClipboardWithRetry(owner); err != nil {
		return err
	}
	defer procCloseClipboard.Call()
	return action()
}

// openClipboardWithRetry 为其他应用短时间占用提供有限等待，不无限阻塞会话关闭。
func openClipboardWithRetry(owner uintptr) error {
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		opened, _, err := procOpenClipboard.Call(owner)
		if opened != 0 {
			return nil
		}
		lastErr = err
		if attempt < 4 {
			time.Sleep(10 * time.Millisecond)
		}
	}
	return fmt.Errorf("剪贴板被其他应用占用: %v", lastErr)
}

// validUTF16 防止标准库解码时把损坏代理对静默替换成替代字符。
func validUTF16(units []uint16) bool {
	for index := 0; index < len(units); index++ {
		value := units[index]
		if value >= 0xdc00 && value <= 0xdfff {
			return false
		}
		if value < 0xd800 || value > 0xdbff {
			continue
		}
		index++
		if index >= len(units) || units[index] < 0xdc00 || units[index] > 0xdfff {
			return false
		}
	}
	return true
}
