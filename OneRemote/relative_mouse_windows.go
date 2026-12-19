//go:build windows

package OneRemote

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

const (
	// 以下常量对应 Task Scheduler 的交互令牌、运行级别与会话标志。
	relativeTaskLogonInteractive = 3
	relativeTaskRunLevelLua      = 0
	relativeTaskRunLevelHighest  = 1
	relativeTaskRunSessionID     = 0x4
	relativeTaskRunUserSID       = 0x8
	relativeTaskCreate           = 2
)

var (
	// 以下过程用于向本机会话注入相对鼠标移动。
	relativeUser32               = windows.NewLazySystemDLL("user32.dll")
	relativeSendInput            = relativeUser32.NewProc("SendInput")
	relativeClipCursor           = relativeUser32.NewProc("ClipCursor")
	relativeShowCursor           = relativeUser32.NewProc("ShowCursor")
	relativeGetCursorInfo        = relativeUser32.NewProc("GetCursorInfo")
	relativeGetClipCursor        = relativeUser32.NewProc("GetClipCursor")
	relativeSystemParametersInfo = relativeUser32.NewProc("SystemParametersInfoW")
)

// 以下常量定义宿主与 helper 之间的固定长度二进制协议。
const (
	frameTypeDelta         = 0x01
	frameTypeLockState     = 0x02
	frameTypeCursorState   = 0x10
	cursorFlagHidden       = 0x01
	cursorFlagClipped      = 0x02
	cursorFlagWantRelative = 0x04
)

type relativeMouseBridge struct {
	// 以下字段持有会话连接及其对应的临时计划任务。
	listener  net.Listener
	conn      net.Conn
	taskPath  string
	sessionID uint32
	pendingDX atomic.Int64
	pendingDY atomic.Int64
	notify    chan struct{}
	lockChan  chan bool
	done      chan struct{}
	closeOnce sync.Once
	onState   func(bool, bool)
}

// RunRelativeMouseHelper 在目标交互会话中接收并注入相对鼠标帧。
func RunRelativeMouseHelper(args []string) int {
	var address, token string
	for index := 0; index < len(args); index++ {
		switch args[index] {
		case "--addr":
			if index+1 < len(args) {
				index++
				address = args[index]
			}
		case "--token":
			if index+1 < len(args) {
				index++
				token = args[index]
			}
		}
	}
	if address == "" || token == "" {
		return 2
	}
	connection, err := net.DialTimeout("tcp", address, 5*time.Second)
	if err != nil {
		return 3
	}
	defer connection.Close()
	stream, ok := connection.(*net.TCPConn)
	if !ok {
		return 4
	}
	_ = stream.SetNoDelay(true)
	if _, err := io.WriteString(stream, token+"\n"); err != nil {
		return 5
	}
	// 仅在锁定期间保留原始参数，不写入用户配置。
	var mouseParams [3]int32
	var mouseParamsChanged bool
	restore := func() {
		for attempt := 0; mouseParamsChanged && attempt < 3; attempt++ {
			if ok, _, _ := relativeSystemParametersInfo.Call(0x0004, 0, uintptr(unsafe.Pointer(&mouseParams[0])), 0); ok != 0 {
				mouseParamsChanged = false
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	defer restore()
	setLock := func(locked bool) {
		if locked {
			if mouseParamsChanged {
				return
			}
			if result, _, _ := relativeSystemParametersInfo.Call(0x0003, 0, uintptr(unsafe.Pointer(&mouseParams[0])), 0); result != 0 {
				params := mouseParams
				params[2] = 0
				if result, _, _ := relativeSystemParametersInfo.Call(0x0004, 0, uintptr(unsafe.Pointer(&params[0])), 0); result != 0 {
					mouseParamsChanged = true
				}
			}
			return
		}
		restore()
	}
	var writeMu sync.Mutex
	writeState := func(flags byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		var state [2]byte
		state[0], state[1] = frameTypeCursorState, flags
		_, err := stream.Write(state[:])
		return err
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		// 以下协程定期检测目标桌面的光标可见性与裁剪状态，并发送状态心跳。
		ticker := time.NewTicker(25 * time.Millisecond)
		defer ticker.Stop()
		lastFlags := byte(0xff)
		lastSent := time.Time{}
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
			}
			var cursor struct {
				Size   uint32
				Flags  uint32
				Handle uintptr
				Pos    struct{ X, Y int32 }
			}
			cursor.Size = uint32(unsafe.Sizeof(cursor))
			hidden := false
			if result, _, _ := relativeGetCursorInfo.Call(uintptr(unsafe.Pointer(&cursor))); result != 0 {
				// 排除 CURSOR_SHOWING 和触控导致的 CURSOR_SUPPRESSED。
				hidden = cursor.Flags&(0x01|0x02) == 0
			}
			var clip struct{ Left, Top, Right, Bottom int32 }
			clipped, tiny := false, false
			if result, _, _ := relativeGetClipCursor.Call(uintptr(unsafe.Pointer(&clip))); result != 0 {
				w, h := clip.Right-clip.Left, clip.Bottom-clip.Top
				if w > 0 && h > 0 {
					tiny = w <= 4 && h <= 4
					area := int64(win.GetSystemMetrics(win.SM_CXSCREEN)) * int64(win.GetSystemMetrics(win.SM_CYSCREEN))
					clipped = tiny || int64(w)*int64(h) <= area/4
				}
			}
			flags := byte(0)
			if hidden {
				flags |= cursorFlagHidden
			}
			if clipped {
				flags |= cursorFlagClipped
			}
			if hidden || tiny {
				flags |= cursorFlagWantRelative
			}
			if flags != lastFlags || time.Since(lastSent) >= 250*time.Millisecond {
				if writeState(flags) != nil {
					stream.Close()
					return
				}
				lastFlags, lastSent = flags, time.Now()
			}
		}
	}()
	var frame [9]byte
	for {
		if _, err := io.ReadFull(stream, frame[:]); err != nil {
			return 0
		}
		switch frame[0] {
		case frameTypeDelta:
			dx, dy := int32(binary.LittleEndian.Uint32(frame[1:5])), int32(binary.LittleEndian.Uint32(frame[5:9]))
			if dx == 0 && dy == 0 {
				continue
			}
			input := struct {
				Type  uint32
				Mouse struct {
					Dx, Dy                 int32
					MouseData, Flags, Time uint32
					Extra                  uintptr
				}
			}{Type: 0}
			input.Mouse.Dx, input.Mouse.Dy, input.Mouse.Flags = dx, dy, 0x0001
			_, _, _ = relativeSendInput.Call(1, uintptr(unsafe.Pointer(&input)), unsafe.Sizeof(input))
		case frameTypeLockState:
			setLock(frame[1] == 1)
			if frame[1] == 0 && mouseParamsChanged {
				return 7
			}
		default:
			return 8
		}
	}
}

// startRelativeMouseBridge 为指定账户启动会话端 helper，并等待令牌认证连接。
func startRelativeMouseBridge(profile Profile) (*relativeMouseBridge, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("监听本地鼠标通道失败：%w", err)
	}
	var secret [32]byte
	if _, err = rand.Read(secret[:]); err != nil {
		listener.Close()
		return nil, fmt.Errorf("生成鼠标通道令牌失败：%w", err)
	}
	token := hex.EncodeToString(secret[:])
	sessionID, sid, err := relativeFindSession(profile)
	if err != nil {
		listener.Close()
		return nil, err
	}
	executable, err := os.Executable()
	if err != nil {
		listener.Close()
		return nil, fmt.Errorf("读取当前程序路径失败：%w", err)
	}
	path, _ := windows.UTF16PtrFromString(executable)
	args := fmt.Sprintf("--rdp-mouse-helper --addr %s --token %s", listener.Addr().String(), token)
	argsPtr, _ := windows.UTF16PtrFromString(args)
	id, _ := windows.UTF16PtrFromString(sid)
	taskPath := fmt.Sprintf(`\ABGI\RelativeMouse\Mouse-%d-%d`, sessionID, time.Now().UnixNano())
	err = relativeRunTask(taskPath, path, argsPtr, id, sessionID)
	if err != nil {
		listener.Close()
		return nil, fmt.Errorf("在目标会话启动鼠标 helper 失败：%w", err)
	}
	bridge := &relativeMouseBridge{listener: listener, taskPath: taskPath, sessionID: sessionID,
		notify: make(chan struct{}, 1), lockChan: make(chan bool, 4), done: make(chan struct{})}
	_ = listener.(*net.TCPListener).SetDeadline(time.Now().Add(5 * time.Second))
	connection, err := listener.Accept()
	if err != nil {
		bridge.Close()
		return nil, fmt.Errorf("等待目标会话鼠标 helper 连接超时：%w", err)
	}
	_ = connection.SetReadDeadline(time.Now().Add(2 * time.Second))
	var received strings.Builder
	for received.Len() <= len(token) {
		var one [1]byte
		if _, err = io.ReadFull(connection, one[:]); err != nil {
			connection.Close()
			bridge.Close()
			return nil, fmt.Errorf("读取鼠标 helper 令牌失败：%w", err)
		}
		if one[0] == '\n' {
			break
		}
		received.WriteByte(one[0])
	}
	if received.String() != token {
		connection.Close()
		bridge.Close()
		return nil, errors.New("鼠标 helper 令牌校验失败")
	}
	_ = connection.SetReadDeadline(time.Time{})
	bridge.conn = connection
	listener.Close()
	go bridge.writeLoop()
	return bridge, nil
}

// SendDelta 无锁累加相对位移，并以非阻塞信号唤醒后台发送协程。
func (bridge *relativeMouseBridge) SendDelta(dx, dy int32) {
	if bridge == nil {
		return
	}
	bridge.pendingDX.Add(int64(dx))
	bridge.pendingDY.Add(int64(dy))
	select {
	case bridge.notify <- struct{}{}:
	default:
	}
}

// SetLockState 非阻塞通知 helper 临时切换鼠标加速。
func (bridge *relativeMouseBridge) SetLockState(locked bool) {
	if bridge == nil {
		return
	}
	select {
	case bridge.lockChan <- locked:
	default:
		// 窗口线程是唯一生产者，队满时淘汰最旧状态，确保最新释放生效。
		select {
		case <-bridge.lockChan:
		default:
		}
		select {
		case bridge.lockChan <- locked:
		default:
		}
	}
}

// writeLoop 合并高回报率鼠标事件后顺序写入固定九字节帧。
func (bridge *relativeMouseBridge) writeLoop() {
	defer bridge.Close()
	for {
		select {
		case <-bridge.notify:
			dx, dy := bridge.pendingDX.Swap(0), bridge.pendingDY.Swap(0)
			if dx == 0 && dy == 0 {
				continue
			}
			var frame [9]byte
			frame[0] = frameTypeDelta
			binary.LittleEndian.PutUint32(frame[1:5], uint32(int32(dx)))
			binary.LittleEndian.PutUint32(frame[5:9], uint32(int32(dy)))
			if !bridge.writeFrame(frame[:]) {
				return
			}
		case locked := <-bridge.lockChan:
			var frame [9]byte
			frame[0] = frameTypeLockState
			if locked {
				frame[1] = 1
			}
			if !bridge.writeFrame(frame[:]) {
				return
			}
		case <-bridge.done:
			return
		}
	}
}

// 连接建立后只由 writeLoop 写入，关闭连接可打断阻塞的写入。
func (bridge *relativeMouseBridge) writeFrame(frame []byte) bool {
	_, err := bridge.conn.Write(frame)
	return err == nil
}

// readLoop 读取 helper 状态帧，并以心跳超时判定连接存活性。
func (bridge *relativeMouseBridge) readLoop() {
	defer bridge.onState(false, false)
	defer bridge.Close()
	var frame [2]byte
	connection := bridge.conn
	for {
		_ = connection.SetReadDeadline(time.Now().Add(1500 * time.Millisecond))
		if _, err := io.ReadFull(connection, frame[:]); err != nil || frame[0] != frameTypeCursorState {
			return
		}
		bridge.onState(frame[1]&cursorFlagWantRelative != 0, true)
	}
}

// Close 关闭本地通道、结束 helper，并删除临时计划任务。
func (bridge *relativeMouseBridge) Close() {
	if bridge == nil {
		return
	}
	bridge.closeOnce.Do(func() {
		if bridge.conn != nil {
			_ = bridge.conn.Close()
		}
		if bridge.listener != nil {
			_ = bridge.listener.Close()
		}
		close(bridge.done)
		go func() { _ = relativeDeleteTask(bridge.taskPath) }()
	})
}

// relativeFindSession 依据 WTS 用户名和域名返回活动会话及账户 SID。
func relativeFindSession(profile Profile) (uint32, string, error) {
	var sessions *windows.WTS_SESSION_INFO
	var count uint32
	if err := windows.WTSEnumerateSessions(0, 0, 1, &sessions, &count); err != nil {
		return 0, "", fmt.Errorf("枚举 Windows 会话失败：%w", err)
	}
	if sessions != nil {
		defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(sessions)))
	}
	for _, session := range unsafe.Slice(sessions, int(count)) {
		if session.State != windows.WTSActive {
			continue
		}
		username, _ := queryWTSString(session.SessionID, wtsUserName)
		domain, _ := queryWTSString(session.SessionID, wtsDomainName)
		if !strings.EqualFold(strings.TrimSpace(username), strings.TrimSpace(profile.Username)) {
			continue
		}
		if profile.Domain != "" && !isLocalWindowsDomain(profile.Domain) && !strings.EqualFold(strings.TrimSpace(domain), strings.TrimSpace(profile.Domain)) {
			continue
		}
		account := profile.Username
		if domain != "" {
			account = domain + `\` + profile.Username
		}
		sid, _, _, err := windows.LookupSID("", account)
		if err != nil {
			return 0, "", fmt.Errorf("查找目标账户 SID 失败：%w", err)
		}
		return session.SessionID, sid.String(), nil
	}
	return 0, "", errors.New("未找到目标账户的活动 Windows 会话")
}

// relativeRunTask 使用独立 STA 线程配置并运行临时交互任务。
func relativeRunTask(taskPath string, executable *uint16, args, sid *uint16, session uint32) error {
	result := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
			result <- err
			return
		}
		defer ole.CoUninitialize()
		unknown, err := oleutil.CreateObject("Schedule.Service")
		if err != nil {
			result <- err
			return
		}
		defer unknown.Release()
		service, err := unknown.QueryInterface(ole.IID_IDispatch)
		if err != nil {
			result <- err
			return
		}
		defer service.Release()
		if _, err = oleutil.CallMethod(service, "Connect"); err != nil {
			result <- err
			return
		}
		folder, err := relativeEnsureFolder(service)
		if err != nil {
			result <- err
			return
		}
		defer folder.Release()
		definition, err := oleutil.CallMethod(service, "NewTask", 0)
		if err != nil {
			result <- err
			return
		}
		defer definition.Clear()
		task := definition.ToIDispatch()
		run := func(level int) error {
			principal, e := oleutil.GetProperty(task, "Principal")
			if e != nil {
				return e
			}
			p := principal.ToIDispatch()
			defer principal.Clear()
			for _, setting := range []struct {
				name  string
				value any
			}{{"UserId", windows.UTF16PtrToString(sid)}, {"LogonType", relativeTaskLogonInteractive}, {"RunLevel", level}} {
				if _, e = oleutil.PutProperty(p, setting.name, setting.value); e != nil {
					return e
				}
			}
			actions, e := oleutil.GetProperty(task, "Actions")
			if e != nil {
				return e
			}
			a := actions.ToIDispatch()
			defer actions.Clear()
			action, e := oleutil.CallMethod(a, "Create", 0)
			if e != nil {
				return e
			}
			d := action.ToIDispatch()
			defer action.Clear()
			for _, setting := range []struct {
				name  string
				value any
			}{{"Path", windows.UTF16PtrToString(executable)}, {"Arguments", windows.UTF16PtrToString(args)}} {
				if _, e = oleutil.PutProperty(d, setting.name, setting.value); e != nil {
					return e
				}
			}
			registered, e := oleutil.CallMethod(folder, "RegisterTaskDefinition", taskPath[strings.LastIndex(taskPath, `\`)+1:], task, relativeTaskCreate, windows.UTF16PtrToString(sid), nil, relativeTaskLogonInteractive, nil)
			if e != nil {
				return e
			}
			defer registered.Clear()
			running, e := oleutil.CallMethod(registered.ToIDispatch(), "RunEx", nil, relativeTaskRunSessionID|relativeTaskRunUserSID, int32(session), windows.UTF16PtrToString(sid))
			if running != nil {
				_ = running.Clear()
			}
			return e
		}
		if err = run(relativeTaskRunLevelHighest); err != nil {
			err = run(relativeTaskRunLevelLua)
		}
		result <- err
	}()
	return <-result
}

// relativeEnsureFolder 创建并返回 \\ABGI\\RelativeMouse 任务文件夹。
func relativeEnsureFolder(service *ole.IDispatch) (*ole.IDispatch, error) {
	folder, err := oleutil.CallMethod(service, "GetFolder", `\ABGI\RelativeMouse`)
	if err == nil {
		return folder.ToIDispatch(), nil
	}
	root, e := oleutil.CallMethod(service, "GetFolder", `\`)
	if e != nil {
		return nil, e
	}
	defer root.Clear()
	abgi, e := oleutil.CallMethod(root.ToIDispatch(), "CreateFolder", "ABGI", nil)
	if e == nil {
		defer abgi.Clear()
	} else {
		abgi, e = oleutil.CallMethod(service, "GetFolder", `\ABGI`)
		if e != nil {
			return nil, e
		}
		defer abgi.Clear()
	}
	created, e := oleutil.CallMethod(abgi.ToIDispatch(), "CreateFolder", "RelativeMouse", nil)
	if e != nil {
		return nil, e
	}
	return created.ToIDispatch(), nil
}

// relativeDeleteTask 在后台 STA 中删除已结束的临时任务。
func relativeDeleteTask(taskPath string) error {
	result := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
			result <- err
			return
		}
		defer ole.CoUninitialize()
		object, err := oleutil.CreateObject("Schedule.Service")
		if err != nil {
			result <- err
			return
		}
		defer object.Release()
		service, err := object.QueryInterface(ole.IID_IDispatch)
		if err != nil {
			result <- err
			return
		}
		defer service.Release()
		if _, err = oleutil.CallMethod(service, "Connect"); err != nil {
			result <- err
			return
		}
		folder, err := oleutil.CallMethod(service, "GetFolder", `\ABGI\RelativeMouse`)
		if err != nil {
			result <- err
			return
		}
		defer folder.Clear()
		_, err = oleutil.CallMethod(folder.ToIDispatch(), "DeleteTask", taskPath[strings.LastIndex(taskPath, `\`)+1:], 0)
		result <- err
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
