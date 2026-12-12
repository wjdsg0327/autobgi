package macro

import (
 "errors"
 "fmt"
 "strconv"
 "strings"
 "time"
)

const DefaultStartHotkey = "ctrl+alt+f11"
const recordHotkeyTTL = 15 * time.Second

// RecordHotkeyRequest 的 owner 标识当前页面；租约防止异常关闭后遗留热键。
type RecordHotkeyRequest struct {
 StartRecordRequest
 Owner string `json:"owner"`
 Hotkey string `json:"hotkey"`
}

type startHotkeySpec struct {
 modifiers uint32
 key uint32
 keys map[string]bool
}

type recordHotkeyLease struct {
 owner string
 spec startHotkeySpec
 request StartRecordRequest
 expires time.Time
 stop func()
 timer *time.Timer
}

// parseStartHotkey 严格校验 RegisterHotKey 支持的组合，避免静默忽略拼写错误。
func parseStartHotkey(value string) (startHotkeySpec, error) {
 spec := startHotkeySpec{keys: make(map[string]bool)}
 if strings.TrimSpace(value) == "" { value = DefaultStartHotkey }
 for _, part := range strings.Split(strings.ToLower(value), "+") {
  key := mapRobotKeyAlias(strings.TrimSpace(part))
  if key == "win" { key = "cmd" }
  if key == "" || spec.keys[key] { return spec, errors.New("热键包含空按键或重复按键") }
  spec.keys[key] = true
  switch key {
  case "alt": spec.modifiers |= 0x1
  case "ctrl": spec.modifiers |= 0x2
  case "shift": spec.modifiers |= 0x4
  case "cmd": spec.modifiers |= 0x8
  default:
   if spec.key != 0 { return spec, errors.New("热键只能包含一个普通按键") }
   spec.key = hotkeyVirtualKey(key)
   if spec.key == 0 { return spec, fmt.Errorf("不支持的热键按键: %s", key) }
  }
 }
 if spec.key == 0 { return spec, errors.New("热键必须包含一个普通按键") }
 if spec.key == 0x7b { return spec, errors.New("F12 被 Windows 保留，请选择其他开始热键") }
 return spec, nil
}

func hotkeyVirtualKey(key string) uint32 {
 if len(key) == 1 && ((key[0] >= 'a' && key[0] <= 'z') || (key[0] >= '0' && key[0] <= '9')) {
  return uint32(strings.ToUpper(key)[0])
 }
 if strings.HasPrefix(key, "f") {
  if n, err := strconv.Atoi(key[1:]); err == nil && n >= 1 && n <= 24 { return uint32(0x70 + n - 1) }
 }
 return map[string]uint32{"esc":0x1b, "enter":0x0d, "tab":0x09, "space":0x20, "backspace":0x08, "delete":0x2e, "insert":0x2d, "home":0x24, "end":0x23, "pageup":0x21, "pagedown":0x22, "left":0x25, "up":0x26, "right":0x27, "down":0x28}[key]
}

// ConfigureRecordHotkey 串行管理页面租约及原生监听，与 gohook 的资源所有权独立。
func (s *Service) ConfigureRecordHotkey(req RecordHotkeyRequest) error {
 s.hotkeyMu.Lock()
 defer s.hotkeyMu.Unlock()
 now := time.Now()
 if s.hotkey != nil && !now.Before(s.hotkey.expires) { s.clearRecordHotkeyLocked() }
 if strings.TrimSpace(req.Owner) == "" { return errors.New("缺少热键页面标识") }
 if s.hotkey != nil && s.hotkey.owner != req.Owner { return errors.New("开始录制热键已由另一个页面启用") }
 spec, err := parseStartHotkey(req.Hotkey)
 if err == nil && strings.TrimSpace(req.Name) == "" { err = errors.New("请先填写宏名称，开始热键尚未启用") }
 if err == nil && normalizeCoordinateMode(req.CoordinateMode) != CoordinateModeAbsolute { err = errors.New("不支持的坐标模式") }
 if err == nil && sameHotkey(spec.keys, parseHotkey(req.StopHotkey)) { err = errors.New("开始和停止热键不能相同") }
 if err != nil {
  s.clearRecordHotkeyLocked()
  return err
 }
 lease := s.hotkey
 if lease == nil || lease.spec.modifiers != spec.modifiers || lease.spec.key != spec.key {
  s.clearRecordHotkeyLocked()
  lease = &recordHotkeyLease{owner:req.Owner, spec:spec}
  stop, err := s.registerStartHotkey(spec, func() { s.triggerRecordHotkey(lease) })
  if err != nil { return err }
  lease.stop = stop
  s.hotkey = lease
 }
 lease.request = req.StartRecordRequest
 lease.expires = now.Add(recordHotkeyTTL)
 if lease.timer != nil { lease.timer.Stop() }
 lease.timer = time.AfterFunc(recordHotkeyTTL, func() {
  s.hotkeyMu.Lock()
  defer s.hotkeyMu.Unlock()
  if s.hotkey == lease && !time.Now().Before(lease.expires) { s.clearRecordHotkeyLocked() }
 })
 return nil
}

func sameHotkey(a, b map[string]bool) bool {
 if len(a) != len(b) { return false }
 for key := range a { if !b[key] { return false } }
 return true
}

func (s *Service) ClearRecordHotkey(owner string) {
 s.hotkeyMu.Lock()
 defer s.hotkeyMu.Unlock()
 if s.hotkey != nil && s.hotkey.owner == owner { s.clearRecordHotkeyLocked() }
}

func (s *Service) clearRecordHotkeyLocked() {
 if s.hotkey == nil { return }
 lease := s.hotkey
 s.hotkey = nil
 if lease.timer != nil { lease.timer.Stop() }
 lease.stop()
}

func (s *Service) triggerRecordHotkey(lease *recordHotkeyLease) {
 s.hotkeyMu.Lock()
 defer s.hotkeyMu.Unlock()
 if s.hotkey != lease || !time.Now().Before(lease.expires) { return }
 req := lease.request
 req.ignoreInitialKeys = lease.spec.keys
 // StartRecord 自身在服务锁内检查并发，忙碌期间重复触发直接忽略。
 _, err := s.StartRecord(req)
 if err != nil {
  s.mu.Lock()
  if s.state == statusIdle { s.lastError = err.Error() }
  s.mu.Unlock()
 }
}
