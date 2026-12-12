//go:build windows

package input

import (
	"fmt"
	"runtime"
	"unsafe"

	"auto-bgi/teamProto"

	"golang.org/x/sys/windows"
)

// 系统 DLL 只从 Windows 系统目录加载，避免当前目录同名文件劫持输入接口。
var (
	inputUser32   = windows.NewLazySystemDLL("user32.dll")
	procSendInput = inputUser32.NewProc("SendInput")
	procMapVK     = inputUser32.NewProc("MapVirtualKeyW")
)

// mouseInput 保留原生指针对齐，让 INPUT 在 32 位和 64 位系统上均符合 ABI。
type mouseInput struct {
	DX, DY    int32
	MouseData uint32
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
}

// keyboardInput 与 INPUT 的同一联合体重叠，避免手工硬编码架构相关偏移。
type keyboardInput struct {
	VK, Scan  uint16
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
}

// nativeInput 用最大的鼠标联合体成员确定大小和对齐。
type nativeInput struct {
	Kind uint32
	Data mouseInput
}

// WindowsBackend 没有按键状态；状态统一由连接所属 Tracker 管理。
type WindowsBackend struct{}

// NewBackend 延迟执行系统调用，构造后端本身不会移动鼠标或按键。
func NewBackend() Backend { return WindowsBackend{} }

// Inject 先校验协议，再一次提交原生事件；返回数量异常时明确报告系统拒绝。
func (WindowsBackend) Inject(event teamProto.InputEvent) error {
	if err := event.Validate(); err != nil {
		return err
	}
	if event.Type == teamProto.InputReleaseAll {
		return fmt.Errorf("release_all 必须经过输入状态追踪器")
	}
	inputs, err := makeNativeInputs(event, mapVirtualKey)
	if err != nil || len(inputs) == 0 {
		return err
	}
	sent, _, callErr := procSendInput.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(nativeInput{}))
	runtime.KeepAlive(inputs)
	if int(sent) != len(inputs) {
		return fmt.Errorf("SendInput 仅提交 %d/%d 个输入，可能被系统完整性级别限制: %v", sent, len(inputs), callErr)
	}
	return nil
}

// makeNativeInputs 只生成内存结构，单元测试可以验证标记而不触发真实输入。
func makeNativeInputs(event teamProto.InputEvent, mapKey func(int) uint32) ([]nativeInput, error) {
	input := nativeInput{}
	switch event.Type {
	case teamProto.InputMouseMove:
		input.Data.Flags = 0x0001
		if event.Mode == teamProto.MouseMoveAbsolute {
			input.Data.DX, input.Data.DY = int32(event.X), int32(event.Y)
			input.Data.Flags |= 0x8000 | 0x4000
		} else {
			input.Data.DX, input.Data.DY = int32(event.DX), int32(event.DY)
		}
	case teamProto.InputMouseButton:
		input.Data.Flags, input.Data.MouseData = mouseButtonFlags(event.Button, event.Action)
	case teamProto.InputMouseWheel:
		return wheelInputs(event), nil
	case teamProto.InputKeyboard:
		input.Kind = 1
		keyboard := (*keyboardInput)(unsafe.Pointer(&input.Data))
		if err := fillKeyboard(keyboard, event, mapKey); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("不支持的系统输入动作 %q", event.Type)
	}
	return []nativeInput{input}, nil
}

// mouseButtonFlags 使用协议枚举决定 Win32 标记，X1/X2 共用标记并用 MouseData 区分。
func mouseButtonFlags(button teamProto.MouseButton, action teamProto.ButtonAction) (uint32, uint32) {
	flags := map[teamProto.MouseButton]uint32{
		teamProto.MouseButtonLeft: 0x0002, teamProto.MouseButtonRight: 0x0008,
		teamProto.MouseButtonMiddle: 0x0020, teamProto.MouseButtonX1: 0x0080, teamProto.MouseButtonX2: 0x0080,
	}
	flag := flags[button]
	if action == teamProto.ButtonUp {
		flag <<= 1
	}
	var data uint32
	if button == teamProto.MouseButtonX1 {
		data = 1
	}
	if button == teamProto.MouseButtonX2 {
		data = 2
	}
	return flag, data
}

// wheelInputs 分开提交水平和垂直滚轮，Win32 不允许两个方向共用 MouseData。
func wheelInputs(event teamProto.InputEvent) []nativeInput {
	inputs := make([]nativeInput, 0, 2)
	if event.DeltaY != 0 {
		inputs = append(inputs, nativeInput{Data: mouseInput{MouseData: uint32(int32(event.DeltaY)), Flags: 0x0800}})
	}
	if event.DeltaX != 0 {
		inputs = append(inputs, nativeInput{Data: mouseInput{MouseData: uint32(int32(event.DeltaX)), Flags: 0x1000}})
	}
	return inputs
}

// fillKeyboard 优先扫描码，无法映射的虚拟键才退回 VK 注入以支持特殊媒体键。
func fillKeyboard(keyboard *keyboardInput, event teamProto.InputEvent, mapKey func(int) uint32) error {
	scan := uint32(event.ScanCode)
	if scan == 0 {
		scan = mapKey(event.VK)
	}
	// Pause 使用 E1 多字节序列，不能把它当成 E0 扩展键注入，否则可能误按 Ctrl。
	if scan&0xff00 == 0xe100 {
		if event.VK == 0 {
			return fmt.Errorf("E1 扫描码需要对应的虚拟键码")
		}
		keyboard.VK = uint16(event.VK)
	} else if scan != 0 {
		keyboard.Scan, keyboard.Flags = uint16(scan), 0x0008
		if scan&0xff00 == 0xe000 {
			keyboard.Scan &= 0xff
			keyboard.Flags |= 0x0001
		}
	} else {
		keyboard.VK = uint16(event.VK)
	}
	if event.Extended {
		keyboard.Flags |= 0x0001
	}
	if !event.Pressed {
		keyboard.Flags |= 0x0002
	}
	return nil
}

// mapVirtualKey 的扩展映射保留 E0/E1 前缀，正确识别方向键和右侧控制键。
func mapVirtualKey(vk int) uint32 {
	scan, _, _ := procMapVK.Call(uintptr(vk), 4)
	return uint32(scan)
}
