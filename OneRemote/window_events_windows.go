package OneRemote

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/go-ole/go-ole"
	"golang.org/x/sys/windows"
)

var (
	rdpEventsIID   = ole.NewGUID("{336D5562-EFA8-482E-8CB3-C5C0FC7A7DB6}")
	liveRDPSinks   sync.Map
	rdpEventVTable = [...]uintptr{
		windows.NewCallback(queryRDPSink),
		windows.NewCallback(addRDPSinkRef),
		windows.NewCallback(releaseRDPSink),
		windows.NewCallback(func(_ *rdpEventSink, count *uint32) uintptr {
			if count == nil {
				return ole.E_POINTER
			}
			*count = 0
			return 0
		}),
		windows.NewCallback(func(_ *rdpEventSink, _, _, _ uintptr) uintptr { return ole.E_NOTIMPL }),
		windows.NewCallback(func(_ *rdpEventSink, _, _, _, _, _ uintptr) uintptr { return ole.E_NOTIMPL }),
		windows.NewCallback(invokeRDPEvent),
	}
)

type rdpEventSink struct {
	vtable *uintptr
	refs   atomic.Uint32
	client atomic.Pointer[nativeRDPClient]
	pin    runtime.Pinner
}

type rdpEventArguments struct {
	values     *ole.VARIANT
	namedIDs   *int32
	count      uint32
	namedCount uint32
}

func queryRDPSink(sink *rdpEventSink, iid *ole.GUID, output **rdpEventSink) uintptr {
	if output == nil || iid == nil {
		return ole.E_POINTER
	}
	*output = nil
	if *iid != *ole.IID_IUnknown && *iid != *ole.IID_IDispatch && *iid != *rdpEventsIID {
		return ole.E_NOINTERFACE
	}
	addRDPSinkRef(sink)
	*output = sink
	return 0
}

func addRDPSinkRef(sink *rdpEventSink) uintptr {
	return uintptr(sink.refs.Add(1))
}

func releaseRDPSink(sink *rdpEventSink) uintptr {
	count := sink.refs.Add(^uint32(0))
	if count == 0 {
		sink.pin.Unpin()
		liveRDPSinks.Delete(sink)
	}
	return uintptr(count)
}

func invokeRDPEvent(sink *rdpEventSink, event int32, _ *ole.GUID, _ uint32, _ uint16, args *rdpEventArguments, _, _, _ uintptr) uintptr {
	client := sink.client.Load()
	if client == nil {
		return 0
	}
	switch event {
	case 3:
		client.setTitle("已连接")
		client.finishLogin(nil)
	case 4:
		var reason int32
		if args != nil && args.count > 0 && args.values != nil {
			reason = int32(args.values.Val)
		}
		client.disconnected(reason)
	case 10:
		var code int32
		if args != nil && args.count > 0 && args.values != nil {
			code = int32(args.values.Val)
		}
		client.signalDisconnect(fmt.Errorf("微软 RDP 控件报告严重错误 (代码 %d)", code))
	}
	return 0
}

func (client *nativeRDPClient) subscribe() error {
	var container *ole.IConnectionPointContainer
	if err := client.control.PutQueryInterface(ole.IID_IConnectionPointContainer, &container); err != nil {
		return err
	}
	defer container.Release()
	if err := container.FindConnectionPoint(rdpEventsIID, &client.point); err != nil {
		return err
	}
	sink := &rdpEventSink{vtable: &rdpEventVTable[0]}
	sink.refs.Store(1)
	sink.client.Store(client)
	sink.pin.Pin(sink)
	liveRDPSinks.Store(sink, struct{}{})
	client.sink = sink
	cookie, err := client.point.Advise((*ole.IUnknown)(unsafe.Pointer(sink)))
	if err == nil {
		client.cookie = cookie
	}
	return err
}

func (client *nativeRDPClient) unsubscribe() {
	if client.sink != nil {
		client.sink.client.Store(nil)
	}
	if client.point != nil {
		if client.cookie != 0 {
			_ = client.point.Unadvise(client.cookie)
		}
		client.point.Release()
		client.point = nil
	}
	if client.sink != nil {
		releaseRDPSink(client.sink)
		client.sink = nil
	}
}
