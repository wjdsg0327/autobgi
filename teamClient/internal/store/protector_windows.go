//go:build windows

package store

import (
	"errors"
	"runtime"
	"syscall"
	"unsafe"
)

// DPAPI 直接调用系统 DLL，既绑定当前 Windows 用户，也保持 CGO_ENABLED=0 可编译。
var (
	crypt32       = syscall.NewLazyDLL("crypt32.dll")
	protectData   = crypt32.NewProc("CryptProtectData")
	unprotectData = crypt32.NewProc("CryptUnprotectData")
	localFree     = syscall.NewLazyDLL("kernel32.dll").NewProc("LocalFree")
)

// dataBlob 按 Windows DATA_BLOB 的指针宽度布局，兼容 32 位与 64 位 Go。
type dataBlob struct {
	Size uint32
	Data *byte
}

// dpapiProtector 无可变状态，可供多个连接检测并发调用。
type dpapiProtector struct{}

// NewProtector 的目录参数只为跨平台实现统一接口，Windows 密钥由系统账户管理。
func NewProtector(_ string) (Protector, error) {
	if err := protectData.Find(); err != nil {
		return nil, err
	}
	if err := unprotectData.Find(); err != nil {
		return nil, err
	}
	return dpapiProtector{}, nil
}

// Protect 使用 UI_FORBIDDEN，后台保存凭据时不会弹出交互窗口或锁住服务线程。
func (dpapiProtector) Protect(plain []byte) ([]byte, error) { return dpapi(plain, false) }

// Unprotect 由同一 Windows 账户解密，复制文件到其他账户不能读取节点密钥。
func (dpapiProtector) Unprotect(ciphertext []byte) ([]byte, error) { return dpapi(ciphertext, true) }

// dpapi 复制并立即释放系统分配的缓冲区，避免凭据停留在未托管内存。
func dpapi(input []byte, decrypt bool) ([]byte, error) {
	if len(input) == 0 || uint64(len(input)) > uint64(^uint32(0)) {
		return nil, errors.New("DPAPI 输入不能为空或过大")
	}
	from := dataBlob{Size: uint32(len(input)), Data: &input[0]}
	var result dataBlob
	proc := protectData
	if decrypt {
		proc = unprotectData
	}
	status, _, callErr := proc.Call(uintptr(unsafe.Pointer(&from)), 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(&result)))
	runtime.KeepAlive(input)
	if status == 0 {
		return nil, errors.New("Windows DPAPI 操作失败: " + callErr.Error())
	}
	defer localFree.Call(uintptr(unsafe.Pointer(result.Data)))
	if result.Data == nil || result.Size == 0 {
		return nil, errors.New("Windows DPAPI 未返回数据")
	}
	systemBytes := unsafe.Slice(result.Data, int(result.Size))
	output := append([]byte(nil), systemBytes...)
	clear(systemBytes)
	return output, nil
}
