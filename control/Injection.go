package control

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

var (
	modkernel32                = syscall.NewLazyDLL("kernel32.dll")
	procOpenProcess            = modkernel32.NewProc("OpenProcess")
	procCreateSnapshot         = modkernel32.NewProc("CreateToolhelp32Snapshot")
	procProcessFirst           = modkernel32.NewProc("Process32FirstW")
	procProcessNext            = modkernel32.NewProc("Process32NextW")
	procWriteProcessMemory     = modkernel32.NewProc("WriteProcessMemory")
	procVirtualProtectEx       = modkernel32.NewProc("VirtualProtectEx")
	procModuleFirst            = modkernel32.NewProc("Module32FirstW")
	modKernel32                = syscall.NewLazyDLL("kernel32.dll")
	procModule32First          = modKernel32.NewProc("Module32FirstW") // 使用 W 版本支持 Unicode
	procModule32Next           = modKernel32.NewProc("Module32NextW")
	procCreateToolhelpSnapshot = modKernel32.NewProc("CreateToolhelp32Snapshot")
	procCloseHandle            = modKernel32.NewProc("CloseHandle")
)

// Windows 常量
const (
	TH32CS_SNAPPROCESS     = 0x00000002
	TH32CS_SNAPMODULE      = 0x00000008
	TH32CS_SNAPMODULE32    = 0x00000010
	PROCESS_ALL_ACCESS     = 0x1F0FFF
	PAGE_EXECUTE_READWRITE = 0x40
)

// 定义 ModuleEntry32 结构体
type ModuleEntry32 struct {
	Size         uint32
	ModuleID     uint32
	ProcessID    uint32
	GlblcntUsage uint32
	ProccntUsage uint32
	ModBaseAddr  uintptr
	ModBaseSize  uint32
	HModule      uintptr
	Module       [256]uint16 // W 版本使用 uint16
	ExePath      [260]uint16
}

// 结构体定义
type ProcessEntry32 struct {
	Size            uint32
	Usage           uint32
	ProcessID       uint32
	DefaultHeapID   uintptr
	ModuleID        uint32
	Threads         uint32
	ParentProcessID uint32
	PriClassBase    int32
	Flags           uint32
	ExeFile         [260]uint16
}

// 1. 根据名称获取 PID
func GetPidByName(targetName string) uint32 {
	snapshot, _, _ := procCreateSnapshot.Call(TH32CS_SNAPPROCESS, 0)
	if snapshot == uintptr(syscall.InvalidHandle) {
		return 0
	}
	defer syscall.CloseHandle(syscall.Handle(snapshot))

	var entry ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))

	ret, _, _ := procProcessFirst.Call(snapshot, uintptr(unsafe.Pointer(&entry)))
	for ret != 0 {
		name := syscall.UTF16ToString(entry.ExeFile[:])
		if strings.Contains(strings.ToLower(name), strings.ToLower(targetName)) {
			return entry.ProcessID
		}
		ret, _, _ = procProcessNext.Call(snapshot, uintptr(unsafe.Pointer(&entry)))
	}
	return 0
}

// 2. 获取模块基地址
func GetModuleBaseAddress(pid uint32, moduleName string) uintptr {
	// 1. 创建快照
	snapshot, _, _ := procCreateToolhelpSnapshot.Call(TH32CS_SNAPMODULE|TH32CS_SNAPMODULE32, uintptr(pid))
	if snapshot == uintptr(syscall.InvalidHandle) {
		return 0
	}
	defer procCloseHandle.Call(snapshot)

	var me ModuleEntry32
	me.Size = uint32(unsafe.Sizeof(me))

	// 2. 调用 Module32First
	ret, _, _ := procModule32First.Call(snapshot, uintptr(unsafe.Pointer(&me)))
	if ret == 0 {
		return 0
	}

	// 3. 遍历模块
	for {
		// 将 [256]uint16 转换为 Go 字符串
		currModName := syscall.UTF16ToString(me.Module[:])

		if strings.EqualFold(currModName, moduleName) {
			return me.ModBaseAddr
		}

		// 调用 Module32Next
		ret, _, _ = procModule32Next.Call(snapshot, uintptr(unsafe.Pointer(&me)))
		if ret == 0 {
			break
		}
	}

	return 0
}

// CalculateAddress 根据基地址和偏移地址计算绝对地址
func CalculateAddress(base uintptr, offsets uintptr) uintptr {
	return base + offsets
}

// 根据绝对地址写入数据
// 修改内存值
func aaa(pid uint32, address uintptr) {
	// 2. 准备要写入的新值 (假设 userIP 是 4 字节整数，或者你想改前 4 位)
	// 如果是字符串，需要定义为 []byte
	var newValue int32 = 110

	// 3. 打开进程获取句柄
	handle, _, _ := procOpenProcess.Call(PROCESS_ALL_ACCESS, 0, uintptr(pid))
	if handle == 0 {
		fmt.Println("错误：无法打开进程，请检查 PID 是否变动或尝试管理员权限。")
		return
	}
	defer procCloseHandle.Call(handle)

	// 4. 修改内存页属性（防止只读报错）
	var oldProtect uint32
	procVirtualProtectEx.Call(
		handle,
		address,
		unsafe.Sizeof(newValue),
		PAGE_EXECUTE_READWRITE,
		uintptr(unsafe.Pointer(&oldProtect)),
	)

	// 5. 执行写入操作
	var bytesWritten uintptr
	ok, _, err := procWriteProcessMemory.Call(
		handle,
		address,
		uintptr(unsafe.Pointer(&newValue)),
		unsafe.Sizeof(newValue),
		uintptr(unsafe.Pointer(&bytesWritten)),
	)

	// 6. 恢复原内存页属性
	var temp uint32
	procVirtualProtectEx.Call(handle, address, unsafe.Sizeof(newValue), uintptr(oldProtect), uintptr(unsafe.Pointer(&temp)))

	if ok != 0 {
		fmt.Printf("成功！已将地址 0x%X 的值修改为: %d\n", address, newValue)
	} else {
		fmt.Printf("修改失败，系统错误: %v\n", err)
	}
}
