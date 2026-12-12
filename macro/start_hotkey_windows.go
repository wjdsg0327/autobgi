//go:build windows

package macro

import (
 "fmt"
 "runtime"
 "sync"
 "time"
 "unsafe"

 "golang.org/x/sys/windows"
)

// newStartHotkey 的注册、消息泵和注销始终在同一个 Windows 线程执行。
func newStartHotkey(spec startHotkeySpec, trigger func()) (func(), error) {
 user32 := windows.NewLazySystemDLL("user32.dll")
 register := user32.NewProc("RegisterHotKey")
 unregister := user32.NewProc("UnregisterHotKey")
 peek := user32.NewProc("PeekMessageW")
 type message struct {
  window uintptr
  kind uint32
  wparam uintptr
  lparam uintptr
  timestamp uint32
  x, y int32
  private uint32
 }
 ready := make(chan error, 1)
 stop := make(chan struct{})
 done := make(chan struct{})
 go func() {
  runtime.LockOSThread()
  defer runtime.UnlockOSThread()
  defer close(done)
  // MOD_NOREPEAT 防止长按快捷键反复开始录制。
  ok, _, err := register.Call(0, 1, uintptr(spec.modifiers | 0x4000), uintptr(spec.key))
  if ok == 0 {
   ready <- fmt.Errorf("无法注册开始录制热键（可能已被其他程序占用）: %w", err)
   return
  }
  defer unregister.Call(0, 1)
  ready <- nil
  ticker := time.NewTicker(10 * time.Millisecond)
  defer ticker.Stop()
  for {
   select {
   case <-stop: return
   case <-ticker.C:
    var msg message
    for {
     found, _, _ := peek.Call(uintptr(unsafe.Pointer(&msg)), 0, 0x0312, 0x0312, 1)
     if found == 0 { break }
     if msg.wparam == 1 { go trigger() }
    }
   }
  }
 }()
 if err := <-ready; err != nil { <-done; return nil, err }
 var once sync.Once
 return func() { once.Do(func() { close(stop); <-done }) }, nil
}
