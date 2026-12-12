# Native N1 验收记录

本包把团队客户端的远端访问、RTP H.264 组帧、Windows Media Foundation 解码和进程内 WebRTC 会话放在 Go 进程中运行。`teamClient` 仍是独立 Go 模块，生产构建不依赖根模块、CGO 或 .NET；HTTP 与 WebSocket 使用显式 `Proxy: nil` 直连。

## 生产实现

- `internal/decoder/` 提供 H.264 Single NAL、STAP-A、FU-A 组帧、丢包 PLI 节流和 `NV12Frame`。Windows MFT 在固定 MTA 线程中完成 COM/MF 初始化、Sample/Buffer 生命周期、动态 `STREAM_CHANGE` 协商和幂等关闭；其他平台保留纯 Go 占位实现。
- `internal/webrtc/` 提供信令、High Profile 优先 SDP、ICE 合并、五条 DataChannel、视频解码、剪贴板去重、统计和并发关闭。`Session.Close` 在 input 通道可用时先尽力发送 `release_all`，再关闭 WS/PC 解除读取阻塞，等待网络、Pion 回调和解码协程退出，之后释放解码器。断线时由 Agent 的输入跟踪器兜底释放。
- `internal/gateway/service.go`、`service_batch.go`、`service_streams.go` 提供不经过本机 HTTP 端口的 Native 业务 API，包括节点、状态、目录、快捷键、批量动作、JPEG/MJPEG、日志轮转和 ICE 配置。
- 复用已有 `teamAgent/` 和 `teamProto/` 的协议和实现。本包没有修改它们；临时集成测试通过根模块的本地引用调用实际 Agent，验收结束后删除了该临时依赖，生产客户端只保留对 `teamProto` 的独立本地引用。

## 实机验证

在 Windows amd64 上使用项目实际 `teamAgent/encoder` 产生 H.264 High Profile 码流，再送入 Windows Media Foundation 解码器：

- `profile-level-id=640028`，输出可见尺寸 `1920×1080`，`YStride=1920`、`UVStride=1920`，平面长度分别为 `2073600` 与 `1036800`。
- 连续三帧的色带、最底部可见行、BT.601 Y/UV 容差和后续帧内存独占均通过。另用模拟的 `stride=2048/sliceHeight=1088` 布局验证了 UV 起始行，避免 1080/1088 错位。
- 同一个 MFT 解码器连续切换 `1920×1080 → 640×360 → 1280×720 → 1920×1080`，每个尺寸至少输出两帧，色带和 Y/UV 校验全部通过。
- SPS 结构测试覆盖 `1920×1088→1920×1080`、`640×368→640×360`、四边裁剪、截断和越界拒绝。

这里验证的是 Windows Media Foundation 解码路径；没有建立 D3D 设备管理器，也没有宣称 GPU 硬件加速已通过。当前 Windows COM ABI 实现针对 64 位进程，32 位进程返回明确的平台错误。

## 真实 Agent ↔ Native 闭环

集成测试使用正式 `teamAgent.Manager`、WebSocket 信令、Pion、实际 H.264 编码器和实际 MF 解码器，视频尺寸为 `640×360`。测试通过了 High Profile 协商、RTP 解包、NV12 输出、主机 UDP 候选、键盘按下与 `release_all`、双向中文剪贴板、重复剪贴板去重、`stream_config` 调档、实际编码器重配置，以及四个并发控制发送者和三个并发 `Close` 调用。结束时 Agent 活跃会话为 0，采集器与编码器各关闭一次；统计包含真实接收 FPS、码率和 RTT。

## 命令与结果

```powershell
$env:CGO_ENABLED='0'
go test -v ./... -count=1 -timeout 120s
# PASS；decoder、gateway、webrtc 及所有内部包通过。

$env:CGO_ENABLED='1'
go test -race -v ./... -count=1 -timeout 180s
# PASS；无竞态报告，真实闭环和动态分辨率通过。

$env:CGO_ENABLED='0'
go build ./...
# PASS；纯 Go 构建成功。
```

可选现场检查曾确认 `192.168.1.130:10086` 的 TCP 端口可建立连接，但 `/api/index` 的无代理 HTTP 请求在 5 秒内没有返回任何数据。使用本机受保护节点凭据的状态、目录和 WebRTC 拨号也均未成功，因此没有把它记录为业务或 WebRTC 成功。凭据只在 Go 进程中解密取用，没有打印或写进源码。

上述两轮全量测试是在临时测试仍存在时真实执行的。记录结果后，已按项目约定删除本次四个临时 `_test.go`、移除集成测试对根模块的临时 `require/replace` 并执行 `go mod tidy`。清理后再次执行 `CGO_ENABLED=0 go build ./...` 成功；Linux amd64 的 `decoder`、`webrtc`、`gateway` 核心包也通过了 `CGO_ENABLED=0` 交叉构建。测试源码不作为长期交付文件保留，以上测试命令不会在清理后重新产生相同验收覆盖。

## Native API 生命周期

使用 `gateway.NewClientService(store)` 取得进程内业务服务，使用 `webrtc.Connect` 或 `webrtc.Dial` 完成鉴权并发起 offer，随后调用 `WaitConnected(ctx)` 等待实际可控状态。UI 回调应快速投递到 UI 线程；不要在回调中同步调用 `Session.Close`、订阅的 `Close` 或 `ClientService.Close`，避免等待自身退出。会话回调中需要停止时取消传入的 context，由拥有者在回调外调用 `Close` 或等待 `Done`；MJPEG 和日志订阅回调中使用各自的 `Stop`，在回调外等待 `Done`。页面和 MyGo 窗口仍由后续 GUI 包负责，本包没有修改 `menu/` 或 `menu/web/`。
