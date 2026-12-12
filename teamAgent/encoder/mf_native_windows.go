//go:build windows

package encoder

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// MF 的 GUID 来自 Windows SDK；常量放在本包，部署时无需 mfuuid.lib 或 SDK。
var (
	mfplat                = windows.NewLazySystemDLL("mfplat.dll")
	ole32                 = windows.NewLazySystemDLL("ole32.dll")
	winmm                 = windows.NewLazySystemDLL("winmm.dll")
	procTimeBeginPeriod   = winmm.NewProc("timeBeginPeriod")
	procTimeEndPeriod     = winmm.NewProc("timeEndPeriod")
	procMFStartup         = mfplat.NewProc("MFStartup")
	procMFShutdown        = mfplat.NewProc("MFShutdown")
	procMFTEnumEx         = mfplat.NewProc("MFTEnumEx")
	procMFCreateMediaType = mfplat.NewProc("MFCreateMediaType")
	procMFCreateSample    = mfplat.NewProc("MFCreateSample")
	procMFCreateBuffer    = mfplat.NewProc("MFCreateMemoryBuffer")
	procMFCreateAligned   = mfplat.NewProc("MFCreateAlignedMemoryBuffer")
	procCoInitializeEx    = ole32.NewProc("CoInitializeEx")
	procCoUninitialize    = ole32.NewProc("CoUninitialize")
	procCoTaskMemFree     = ole32.NewProc("CoTaskMemFree")

	iidTransform    = guid("bf94c121-5b05-4e6f-8000-ba598961414d")
	iidCodecAPI     = guid("901db4c7-31ce-41a2-85dc-8fa0bf41b8da")
	iidEvents       = guid("2cd0bd52-bcd5-4b89-b62c-eadc0c031e7d")
	categoryEncoder = guid("f79eac7d-e545-4387-bdee-d647d7bde42a")
	mediaVideo      = guid("73646976-0000-0010-8000-00aa00389b71")
	formatNV12      = guid("3231564e-0000-0010-8000-00aa00389b71")
	formatH264      = guid("34363248-0000-0010-8000-00aa00389b71")
	mtMajorType     = guid("48eba18e-f8c9-4687-bf11-0a74c9f96a8f")
	mtSubtype       = guid("f7e34c9a-42e8-4714-b74b-cb29d72c35e5")
	mtFrameSize     = guid("1652c33d-d6b2-4012-b834-72030849a37d")
	mtFrameRate     = guid("c459a2e8-3d2c-4e44-b132-fee5156c7bb0")
	mtAspectRatio   = guid("c6376a1e-8d0a-4027-be45-6d9a0ad39bb6")
	mtInterlace     = guid("e2724bb8-e676-4806-b4b2-a8d6efb44ccd")
	mtBitrate       = guid("20332624-fb0d-4d9e-bd0d-cbf6786c102e")
	mtProfile       = guid("ad76a80b-2d5c-4e0b-b375-64e520137036")
	mtLevel         = guid("96f66574-11c5-4015-8666-bff516436da7")
	mtStride        = guid("644b4e48-1e02-4516-b0eb-c01ca9d49ac6")
	mtSampleSize    = guid("dad3ab78-1990-408b-bce2-eba673dacc10")
	mtFixedSamples  = guid("b8ebefaf-b718-4e04-b0a9-116775e3321b")
	mtSequence      = guid("3c036de7-3ad0-4c9e-9216-ee6d6ac21cb3")
	mfAsync         = guid("f81a699a-649a-497d-8c73-29f8fed6ad7a")
	mfAsyncUnlock   = guid("e5666d6b-3422-4eb6-a421-da7db1f8e207")
	mfLowLatency    = guid("9c27891a-ed7a-40e1-88e8-b22727a024ee")
	codecBitrate    = guid("f7222374-2144-4815-b550-a37f8e12ee52")
	codecMaxBitrate = guid("9651eae4-39b9-4ebf-85ef-d7f444ec7465")
	codecWorkers    = guid("b0c8bf60-16f7-4951-a30b-1db1609293d6")
	codecForceKey   = guid("398c1b98-8353-475a-9ef2-8f265d260345")
	codecBFrames    = guid("8d390aac-dc5c-4200-b57f-814d04babab2")
	codecRateMode   = guid("1c0608e9-370c-4710-8a58-cb6181c42423")
	codecQuality    = guid("fcbf57a3-7ea5-4b0c-9644-69b40c39c391")
	codecGOPSize    = guid("95f31b26-95a4-41aa-9303-246a7fc6eef1")
)

// beginHighResolutionPeriod 仅在编码线程存活期间申请精度，成功后由调用方 defer 归还。
func beginHighResolutionPeriod() (func(), error) {
	if err := procTimeBeginPeriod.Find(); err != nil {
		return nil, err
	}
	if err := procTimeEndPeriod.Find(); err != nil {
		return nil, err
	}
	return acquireTimerPeriod(func(period uint32) uint32 {
		result, _, _ := procTimeBeginPeriod.Call(uintptr(period))
		return uint32(result)
	}, func(period uint32) { procTimeEndPeriod.Call(uintptr(period)) })
}

// acquireTimerPeriod 将成功申请和归还绑定，初始化中途退出同样不会泄漏系统时钟请求。
func acquireTimerPeriod(begin func(uint32) uint32, end func(uint32)) (func(), error) {
	if result := begin(1); result != 0 {
		return nil, fmt.Errorf("timeBeginPeriod(1) 失败: %d", result)
	}
	return func() { end(1) }, nil
}

// comObject 只持有系统返回的接口指针，调用后使用显式 Release 管理引用计数。
type comObject struct{ vtable *[64]uintptr }

// guid 仅解析源码内固定常量；拼写错误应在开发时暴露，避免静默使用错误接口。
func guid(value string) windows.GUID {
	parsed, err := windows.GUIDFromString("{" + value + "}")
	if err != nil {
		panic(err)
	}
	return parsed
}

// comCall 使用 syscall 保持纯 Go；局部指针在同步调用结束前始终存活。
//
//go:uintptrescapes
func comCall(object *comObject, method int, arguments ...uintptr) uint32 {
	values := make([]uintptr, 1, len(arguments)+1)
	values[0] = uintptr(unsafe.Pointer(object))
	values = append(values, arguments...)
	result, _, _ := syscall.SyscallN(object.vtable[method], values...)
	return uint32(result)
}

// release 将指针置空，使初始化失败和正常关闭可共享清理路径。
func release(object **comObject) {
	if *object != nil {
		comCall(*object, 2)
		*object = nil
	}
}

// hresult 将失败码保留为十六进制，便于定位驱动和媒体功能缺失问题。
func hresult(operation string, result uint32) error {
	if int32(result) < 0 {
		return fmt.Errorf("%s 失败: HRESULT 0x%08X", operation, result)
	}
	return nil
}

// query 显式获取所需 COM 接口，失败时不产生悬空输出指针。
func query(object *comObject, id *windows.GUID) (*comObject, error) {
	var result *comObject
	code := comCall(object, 0, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&result)))
	return result, hresult("QueryInterface", code)
}

// attributeU32 为类型和变换属性使用同一组 SDK 方法索引。
func attributeU32(object *comObject, key *windows.GUID, value uint32) error {
	return hresult("IMFAttributes.SetUINT32", comCall(object, 21, uintptr(unsafe.Pointer(key)), uintptr(value)))
}

// attributeU64 用高低 32 位描述尺寸和帧率，避免按平台字节序拼装结构。
func attributeU64(object *comObject, key *windows.GUID, high, low uint32) error {
	value := uint64(high)<<32 | uint64(low)
	return hresult("IMFAttributes.SetUINT64", comCall(object, 22, uintptr(unsafe.Pointer(key)), uintptr(value)))
}

// attributeGUID 保留媒体类型的强类型身份，避免把 FourCC 当普通整数写入。
func attributeGUID(object *comObject, key, value *windows.GUID) error {
	return hresult("IMFAttributes.SetGUID", comCall(object, 24, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(value))))
}

// codecVariant 按 64 位 Windows VARIANT ABI 保留记录联合体所需的 24 字节。
type codecVariant struct {
	Type     uint16
	Reserved [3]uint16
	Value    uint64
	Extra    uint64
}

// setCodecValue 只使用整数和布尔 VARIANT，因此不需要额外分配或 VariantClear。
func setCodecValue(codec *comObject, key *windows.GUID, value uint32, boolean bool) error {
	if codec == nil {
		return fmt.Errorf("编码器未实现 ICodecAPI")
	}
	variant := codecVariant{Type: 19, Value: uint64(value)}
	if boolean {
		variant.Type = 11
		if value != 0 {
			variant.Value = 0xffff
		}
	}
	return hresult("ICodecAPI.SetValue", comCall(codec, 9, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&variant))))
}

// getCodecValue 读取实际生效的无符号码控参数，避免将驱动接受写入误报为已经采用。
func getCodecValue(codec *comObject, key *windows.GUID) (uint32, error) {
	if codec == nil {
		return 0, fmt.Errorf("编码器未实现 ICodecAPI")
	}
	var variant codecVariant
	if err := hresult("ICodecAPI.GetValue", comCall(codec, 8, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&variant)))); err != nil {
		return 0, err
	}
	if variant.Type != 19 {
		return 0, fmt.Errorf("编码器返回非 UINT32 属性类型 %d", variant.Type)
	}
	return uint32(variant.Value), nil
}

// attributeBlob 在访问媒体类型附带的 SPS/PPS 前校验长度，避免驱动异常导致大分配。
func attributeBlob(object *comObject, key *windows.GUID) []byte {
	var length uint32
	if comCall(object, 14, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&length))) != 0 || length == 0 || length > 1<<20 {
		return nil
	}
	data := make([]byte, length)
	if comCall(object, 15, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&data[0])), uintptr(length), 0) != 0 {
		return nil
	}
	return data
}
