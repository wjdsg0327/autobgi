# ABGI 团酱原生桌面客户端

`teamClient` 是独立的 Go 模块（`auto-bgi/teamClient`），使用 MyGo `v1.0.0-beta.4` 的 `ui`、`style` 和原生窗口。构建与运行支持 `CGO_ENABLED=0`；共享协议通过本地 `replace` 引用 `../teamProto`。客户端直接调用进程内业务服务，并连接远端节点的 HTTP、WebSocket 与 WebRTC 接口，不启动本机 HTTP/WS 网关。

应用图标默认来自 `assets/app_icon.png`（仓库路径 `teamClient/assets/app_icon.png`），以 PNG 资源内嵌进程序。可直接替换该文件后重新构建；运行时也会先读取可执行文件目录或当前工作目录下的 `assets/app_icon.png`，因此便携发布包可以在不重编译的情况下覆盖图标。外部文件无法解码时自动回退到内嵌图标。托盘、主工作台和远控窗口共享此图标。

N1 的协议与 Media Foundation 解码验收见 [NATIVE_N1.md](NATIVE_N1.md)，N2 的原生界面、测试和构建记录见 [NATIVE_N2.md](NATIVE_N2.md)。

## 目录职责

| 路径 | 职责 |
| --- | --- |
| `main.go`、`tray.go` | 原生主窗口、系统托盘、无窗口自检和应用退出。 |
| `internal/ui/workbench*.go` | 三栏工作台、节点表单、ICE 设置、缩略图、单节点检查器和批量控制台。 |
| `internal/ui/remote*.go` | 独立远控窗口、NV12/JPEG 画布、HUD、键鼠与剪贴板同步。 |
| `internal/gateway/service*.go` | 进程内节点、状态、目录、动作、预览、日志、ICE 和远控连接服务。 |
| `internal/store/` | 节点与 ICE 设置持久化、节点密钥和 TURN 凭据加密。 |
| `internal/window/` | 主窗口与按节点索引的远控窗口复用、聚焦和幂等关闭。 |
| `internal/webrtc/` | 远端信令、五条 DataChannel、视频解码、输入、剪贴板和链路统计。 |
| `internal/decoder/` | H.264 RTP 组帧和 Windows Media Foundation NV12 解码。 |

## Windows 构建与启动

需要满足本模块 `go.mod` 版本要求的 Go 工具链。构建前确保旁边的 `teamProto` 目录存在，然后在 PowerShell 执行：

```powershell
# 进入独立模块并构建纯 Go Windows GUI 程序。
Set-Location D:\Documents\go\autobgi\teamClient
$env:CGO_ENABLED = '0'
go build -ldflags="-H=windowsgui" -o "$env:TEMP\abgi-team.exe" .

# 正常启动原生工作台。
Start-Process -FilePath "$env:TEMP\abgi-team.exe"

# 无窗口自检；GUI 子系统通过进程对象读取退出码。
$check = Start-Process -FilePath "$env:TEMP\abgi-team.exe" -ArgumentList '--self-check' -WindowStyle Hidden -Wait -PassThru
$check.ExitCode
```

客户端界面不需要 npm 构建、嵌入网页或 WebView 页面。Windows H.264 解码使用系统 Media Foundation，NV12 画面通过 MyGo Bitmap 的 YUV 路径上传；JPEG 作为协商回退。实际媒体链路仍取决于节点能力和网络。

## 启动参数与数据

| 参数 | 行为 |
| --- | --- |
| `--self-check` | 无窗口验证存储、进程内服务、H.264 解码器构造与关闭、WebRTC 能力构造与关闭；成功退出码为 0。未指定数据目录时自动创建并清理隔离临时目录。 |
| `--data-dir <目录>` | 指定持久化数据目录；相对路径按进程当前工作目录解析。 |

Windows 默认目录是 `%APPDATA%\ABGI\teamClient`，包含 `nodes.json` 和 `ice.json`。保存使用同目录临时文件与原子替换；节点 API Key 和 TURN 凭据用 Windows DPAPI 加密，绑定当前 Windows 用户。复制配置到其他账户或机器后通常需要重新输入凭据。编辑节点时，API Key 留空保留原密钥。

非 Windows 的存储保护使用数据目录中的 `credential.key` 和 AES-GCM；文件权限需限制为当前用户。该文件与加密配置必须一起保留。当前原生桌面与 Media Foundation 功能以 Windows 为目标，其他平台的解码器返回明确的不支持错误。

## 工作台与远控

左栏提供主题切换、集群统计、节点工作台和 ICE 设置；中栏支持名称/地址/系统搜索、状态筛选、网格/列表、多选和按需预览；右栏根据焦点与选择切换单节点检查器和批量控制台。预览与日志只在用户开启后订阅，切换视图或退出时取消，后台结果投递到 UI 线程。

节点表单、删除确认和 ICE 编辑使用原生控件。单节点检查器提供一条龙、配置组、工坊脚本、快捷键和日志；多选时自动计算共同支持的项目，并显示各节点执行结果。

每个节点最多有一个独立远控窗口；重复打开会还原并聚焦原窗口。HUD 提供链路、解码器、FPS、码率、RTT、尺寸、三档画质、Fit/1:1/全屏、输入模式、热键、剪贴板、释放按键和断开操作。NV12 与 JPEG 共用该会话的持久 Bitmap，未绘制的旧帧会被新帧替换。指针坐标排除 Fit 留白，并计算 1:1 滚动偏移。

窗口失焦、最小化、关闭和断连时尽力发送 `release_all`，Agent 另有断线释放兜底。主窗口关闭或托盘退出会取消所有预览、日志和远控，并等待服务释放资源。托盘的“全部断开远控并释放按键”允许随后重新打开远控。

## 验证与维护

```powershell
# 在 teamClient 目录执行最终源码检查与纯 Go 构建。
$env:CGO_ENABLED = '0'
go vet ./...
go test ./... -count=1 -timeout 120s
go build ./...
```

任务验收时新增的临时 `_test.go`、截图和验证 EXE 按项目约定在完成后删除，因此清理后的 `go test` 不会重现临时测试覆盖。具体测试结果、现场验证边界与清理清单以 [NATIVE_N2.md](NATIVE_N2.md) 为准。
