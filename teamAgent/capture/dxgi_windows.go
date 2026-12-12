package capture

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"auto-bgi/desktopcapture"
	"golang.org/x/sys/windows"
)

// COM 指针保留为真正指针，避免 race/checkptr 把 Windows 返回的地址当作 Go 堆偏移。
type comObject struct{ vtable *[128]uintptr }

// 系统 DLL 延迟解析，使不支持 Desktop Duplication 的系统能够正常走 GDI。
var createD3D11Device = windows.NewLazySystemDLL("d3d11.dll").NewProc("D3D11CreateDevice")

var (
	iidDXGIDevice  = windows.GUID{Data1: 0x54ec77fa, Data2: 0x1377, Data3: 0x44e6, Data4: [8]byte{0x8c, 0x32, 0x88, 0xfd, 0x5f, 0x44, 0xc8, 0x4c}}
	iidDXGIOutput1 = windows.GUID{Data1: 0x00cddea8, Data2: 0x939b, Data3: 0x4b83, Data4: [8]byte{0xa3, 0x40, 0xa6, 0x85, 0x22, 0x66, 0x66, 0xcc}}
	iidTexture2D   = windows.GUID{Data1: 0x6f15aaf2, Data2: 0xd208, Data3: 0x4e89, Data4: [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}}
)

const (
	dxgiWaitTimeout = uint32(0x887a0027)
	dxgiAccessLost  = uint32(0x887a0026)
)

// 原生结构字段遵守 Windows SDK 的自然对齐，禁止用打包字节数组伪造指针。
type outputDescription struct {
	DeviceName [32]uint16
	Desktop    struct{ Left, Top, Right, Bottom int32 }
	Attached   int32
	Rotation   uint32
	Monitor    windows.Handle
}

type textureDescription struct {
	Width, Height, MipLevels, ArraySize, Format uint32
	SampleCount, SampleQuality                  uint32
	Usage, BindFlags, CPUAccessFlags, MiscFlags uint32
}

type frameInformation struct {
	LastPresent, LastMouse                      int64
	Accumulated                                 uint32
	RectsCoalesced, ProtectedContent            int32
	PointerX, PointerY, PointerVisible          int32
	TotalMetadataBytes, PointerShapeBufferBytes uint32
}

type mappedResource struct {
	Data                 unsafe.Pointer
	RowPitch, DepthPitch uint32
}

// dxgiCapturer 用互斥锁串行访问立即上下文，Close 必须等最后一次 Map/Unmap 完成。
type dxgiCapturer struct {
	mu                                              sync.Mutex
	device, immediate, output, duplication, staging *comObject
	width, height, stagingWidth, stagingHeight      int
	desktopLeft, desktopTop                         int32
	rotation, lostFrames                            uint32
	closed                                          bool
}

// comCall 只承接已知 SDK 方法；逃逸标记保证指针实参在系统调用结束前不会随栈移动。
//
//go:uintptrescapes
func comCall(object *comObject, method int, arguments ...uintptr) uint32 {
	args := make([]uintptr, 1, len(arguments)+1)
	args[0] = uintptr(unsafe.Pointer(object))
	args = append(args, arguments...)
	result, _, _ := syscall.SyscallN(object.vtable[method], args...)
	return uint32(result)
}

// releaseCOM 先清空调用方指针，使错误展开与重复 Close 不会二次释放。
func releaseCOM(object **comObject) {
	if *object == nil {
		return
	}
	value := *object
	*object = nil
	comCall(value, 2)
}

// hresultError 保留原生错误码，便于识别设备丢失及远程桌面环境限制。
func hresultError(operation string, result uint32) error {
	if int32(result) < 0 {
		return fmt.Errorf("%s 失败: HRESULT 0x%08x", operation, result)
	}
	return nil
}

// newDXGI 只在初始化期间读取输出坐标；DPI 设置由现有线程级保护恢复。
func newDXGI() (_ Capturer, err error) {
	capturer := &dxgiCapturer{}
	defer func() {
		if err != nil {
			capturer.Close()
		}
	}()
	err = desktopcapture.WithPhysicalPixels(func() error {
		if err := capturer.createDevice(); err != nil {
			return err
		}
		if err := capturer.findPrimaryOutput(); err != nil {
			return err
		}
		return capturer.createDuplication()
	})
	if err != nil {
		return nil, err
	}
	return capturer, nil
}

// createDevice 启用 BGRA 格式支持，保持 Desktop Duplication 与编码输入一致。
func (capturer *dxgiCapturer) createDevice() error {
	if err := createD3D11Device.Find(); err != nil {
		return err
	}
	var featureLevel uint32
	result, _, _ := createD3D11Device.Call(0, 1, 0, 0x20, 0, 0, 7,
		uintptr(unsafe.Pointer(&capturer.device)), uintptr(unsafe.Pointer(&featureLevel)), uintptr(unsafe.Pointer(&capturer.immediate)))
	return hresultError("D3D11CreateDevice", uint32(result))
}

// findPrimaryOutput 以桌面原点选择主屏，避免默认枚举顺序选到副显示器。
func (capturer *dxgiCapturer) findPrimaryOutput() error {
	var device, adapter *comObject
	defer releaseCOM(&device)
	defer releaseCOM(&adapter)
	if err := hresultError("查询 IDXGIDevice", comCall(capturer.device, 0, uintptr(unsafe.Pointer(&iidDXGIDevice)), uintptr(unsafe.Pointer(&device)))); err != nil {
		return err
	}
	if err := hresultError("读取 DXGI Adapter", comCall(device, 7, uintptr(unsafe.Pointer(&adapter)))); err != nil {
		return err
	}
	for index := 0; index < 64; index++ {
		var output *comObject
		result := comCall(adapter, 7, uintptr(index), uintptr(unsafe.Pointer(&output)))
		if int32(result) < 0 {
			releaseCOM(&output)
			break
		}
		var description outputDescription
		result = comCall(output, 7, uintptr(unsafe.Pointer(&description)))
		if int32(result) >= 0 && description.Attached != 0 && description.Desktop.Left == 0 && description.Desktop.Top == 0 {
			capturer.width = int(description.Desktop.Right)
			capturer.height = int(description.Desktop.Bottom)
			result = comCall(output, 0, uintptr(unsafe.Pointer(&iidDXGIOutput1)), uintptr(unsafe.Pointer(&capturer.output)))
			releaseCOM(&output)
			return hresultError("查询 IDXGIOutput1", result)
		}
		releaseCOM(&output)
	}
	return errors.New("DXGI 未发现当前显卡上的主显示器")
}

// createDuplication 同时废弃旧 Staging，分辨率变化后不得继续映射旧尺寸。
func (capturer *dxgiCapturer) createDuplication() error {
	releaseCOM(&capturer.staging)
	releaseCOM(&capturer.duplication)
	var description outputDescription
	if err := hresultError("读取主屏布局", comCall(capturer.output, 7, uintptr(unsafe.Pointer(&description)))); err != nil {
		return err
	}
	capturer.width = int(description.Desktop.Right - description.Desktop.Left)
	capturer.height = int(description.Desktop.Bottom - description.Desktop.Top)
	capturer.desktopLeft = description.Desktop.Left
	capturer.desktopTop = description.Desktop.Top
	capturer.rotation = description.Rotation
	result := comCall(capturer.output, 22, uintptr(unsafe.Pointer(capturer.device)), uintptr(unsafe.Pointer(&capturer.duplication)))
	return hresultError("DuplicateOutput", result)
}

// AcquireFrame 将等待切为短段，保证取消、断连与 Close 不会卡住整段超时。
func (capturer *dxgiCapturer) AcquireFrame(ctx context.Context, timeout time.Duration) (Frame, bool, error) {
	capturer.mu.Lock()
	defer capturer.mu.Unlock()
	if capturer.closed {
		return Frame{}, false, ErrClosed
	}
	if err := ctx.Err(); err != nil {
		return Frame{}, false, err
	}
	if capturer.duplication == nil {
		if err := capturer.createDuplication(); err != nil {
			return Frame{}, false, err
		}
	}
	if timeout < 0 {
		timeout = 0
	}
	if timeout > 100*time.Millisecond {
		timeout = 100 * time.Millisecond
	}
	var resource *comObject
	var information frameInformation
	result := comCall(capturer.duplication, 8, uintptr(timeout/time.Millisecond), uintptr(unsafe.Pointer(&information)), uintptr(unsafe.Pointer(&resource)))
	if result == dxgiWaitTimeout {
		capturer.lostFrames = 0
		return Frame{}, false, nil
	}
	if result == dxgiAccessLost {
		releaseCOM(&resource)
		capturer.lostFrames++
		if err := capturer.createDuplication(); err != nil {
			return Frame{}, false, err
		}
		if capturer.lostFrames >= 3 {
			return Frame{}, false, errors.New("DXGI 桌面持续丢失，等待切换 GDI")
		}
		return Frame{}, false, nil
	}
	if err := hresultError("AcquireNextFrame", result); err != nil {
		releaseCOM(&resource)
		return Frame{}, false, err
	}
	capturer.lostFrames = 0
	defer releaseCOM(&resource)
	defer comCall(capturer.duplication, 14)
	if resource == nil {
		return Frame{}, false, errors.New("DXGI 返回空桌面资源")
	}
	frame, err := capturer.copyPixels(resource)
	return frame, err == nil, err
}

// copyPixels 在 Map 生命周期内复制到 Go 内存，Unmap 后编码器不再依赖驱动地址。
func (capturer *dxgiCapturer) copyPixels(resource *comObject) (Frame, error) {
	var texture *comObject
	defer releaseCOM(&texture)
	result := comCall(resource, 0, uintptr(unsafe.Pointer(&iidTexture2D)), uintptr(unsafe.Pointer(&texture)))
	if err := hresultError("查询桌面纹理", result); err != nil {
		return Frame{}, err
	}
	var description textureDescription
	comCall(texture, 10, uintptr(unsafe.Pointer(&description)))
	if description.Width == 0 || description.Height == 0 || description.Width > 32768 || description.Height > 32768 || description.Height > (512<<20)/(description.Width*4) || description.Format != 87 {
		return Frame{}, fmt.Errorf("DXGI 桌面格式不支持: %dx%d format=%d", description.Width, description.Height, description.Format)
	}
	if capturer.staging == nil || capturer.stagingWidth != int(description.Width) || capturer.stagingHeight != int(description.Height) {
		if err := capturer.createStaging(description); err != nil {
			return Frame{}, err
		}
	}
	comCall(capturer.immediate, 47, uintptr(unsafe.Pointer(capturer.staging)), uintptr(unsafe.Pointer(texture)))
	var mapped mappedResource
	result = comCall(capturer.immediate, 14, uintptr(unsafe.Pointer(capturer.staging)), 0, 1, 0, uintptr(unsafe.Pointer(&mapped)))
	if err := hresultError("映射桌面纹理", result); err != nil {
		return Frame{}, err
	}
	defer comCall(capturer.immediate, 15, uintptr(unsafe.Pointer(capturer.staging)), 0)
	width, height := int(description.Width), int(description.Height)
	stride := width * 4
	if mapped.Data == nil || int(mapped.RowPitch) < stride || width > 32768 || height > 32768 || height > (512<<20)/int(mapped.RowPitch) {
		return Frame{}, errors.New("DXGI 映射像素尺寸无效")
	}
	frame := Frame{Width: width, Height: height, Stride: stride, BGRA: make([]byte, stride*height), CapturedAt: time.Now()}
	pixels := unsafe.Slice((*byte)(mapped.Data), int(mapped.RowPitch)*height)
	for row := 0; row < height; row++ {
		copy(frame.BGRA[row*stride:(row+1)*stride], pixels[row*int(mapped.RowPitch):row*int(mapped.RowPitch)+stride])
	}
	frame = rotateDesktop(frame, capturer.rotation)
	// 每帧在最新桌面副本上叠加真实系统光标，隐藏光标时保持原始画面。
	if err := overlayCursor(&frame, capturer.desktopLeft, capturer.desktopTop, capturer.rotation); err != nil {
		return Frame{}, err
	}
	capturer.width, capturer.height = frame.Width, frame.Height
	return frame, nil
}

// rotateDesktop 将未旋转纹理还原成显示器方向，保持归一化输入与画面一致。
func rotateDesktop(frame Frame, rotation uint32) Frame {
	if rotation < 2 || rotation > 4 {
		return frame
	}
	width, height := frame.Width, frame.Height
	if rotation == 2 || rotation == 4 {
		width, height = height, width
	}
	rotated := Frame{Width: width, Height: height, Stride: width * 4, BGRA: make([]byte, width*height*4), CapturedAt: frame.CapturedAt}
	for y := 0; y < frame.Height; y++ {
		for x := 0; x < frame.Width; x++ {
			dx, dy := frame.Width-1-x, frame.Height-1-y
			if rotation == 2 {
				dx, dy = frame.Height-1-y, x
			}
			if rotation == 4 {
				dx, dy = y, frame.Width-1-x
			}
			source, target := y*frame.Stride+x*4, dy*rotated.Stride+dx*4
			copy(rotated.BGRA[target:target+4], frame.BGRA[source:source+4])
		}
	}
	return rotated
}

// createStaging 保留纹理格式但清除 GPU 绑定，CPU 只读防止意外写入桌面资源。
func (capturer *dxgiCapturer) createStaging(description textureDescription) error {
	releaseCOM(&capturer.staging)
	description.MipLevels, description.ArraySize = 1, 1
	description.SampleCount, description.SampleQuality = 1, 0
	description.Usage, description.BindFlags, description.CPUAccessFlags, description.MiscFlags = 3, 0, 0x20000, 0
	result := comCall(capturer.device, 5, uintptr(unsafe.Pointer(&description)), 0, uintptr(unsafe.Pointer(&capturer.staging)))
	if err := hresultError("创建 CPU 读取纹理", result); err != nil {
		return err
	}
	capturer.stagingWidth, capturer.stagingHeight = int(description.Width), int(description.Height)
	return nil
}

// Resolution 与采集共享锁，分辨率切换时不会读到撕裂的宽高。
func (capturer *dxgiCapturer) Resolution() (int, int) {
	capturer.mu.Lock()
	defer capturer.mu.Unlock()
	return capturer.width, capturer.height
}

// Backend 标识实际采集后端，便于运行诊断而不暴露平台对象。
func (capturer *dxgiCapturer) Backend() string { return "dxgi" }

// Close 按依赖逆序释放，先销毁 Duplication 再释放立即上下文和设备。
func (capturer *dxgiCapturer) Close() error {
	capturer.mu.Lock()
	defer capturer.mu.Unlock()
	if capturer.closed {
		return nil
	}
	capturer.closed = true
	releaseCOM(&capturer.staging)
	releaseCOM(&capturer.duplication)
	releaseCOM(&capturer.output)
	releaseCOM(&capturer.immediate)
	releaseCOM(&capturer.device)
	return nil
}
