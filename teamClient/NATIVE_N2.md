# Native N2 验收记录

2026-12-08，在 Windows amd64、Go `go1.27.3 windows/amd64` 上完成。`teamClient` 继续作为独立 Go 模块，使用 MyGo `v1.0.0-beta.4`；生产构建、自检和最终检查均使用 `CGO_ENABLED=0`。

## 交付文件

| 类型 | 文件 | 内容 |
| --- | --- | --- |
| 修改 | `main.go` | 移除网页嵌入、本机网关与 WebView 启动，创建原生工作台、远控和统一退出路径；保留无窗口自检。 |
| 新增 | `tray.go` | 原生托盘菜单，提供唤醒主窗口、全部断开并释放按键、退出。图标在内存绘制。 |
| 新增 | `internal/ui/workbench.go`、`workbench_nodes.go`、`workbench_inspector.go`、`workbench_forms.go`、`workbench_streams.go` | 三栏工作台、主题、统计、筛选、网格/列表、节点和 ICE 原生表单、单节点控制、批量调度、按需缩略图和日志。 |
| 新增 | `internal/ui/remote_window.go`、`remote_view.go`、`remote_input.go` | 按节点复用独立原生窗口、HUD、NV12/JPEG、最新帧槽、键鼠映射、剪贴板及释放/关闭生命周期。 |
| 修改 | `internal/gateway/actions.go`、`remote.go`、`service.go`、`types.go` | 保留进程内业务和远端访问，迁移必要工具方法，移除浏览器响应、状态码及网关专用实现。截图返回 JPEG 数据供原生界面解码。 |
| 新增 | `internal/gateway/service_remote.go` | 在服务门禁内创建远控，会话 `Done` 后才结束服务工作登记。 |
| 新增 | `internal/webrtc/capabilities.go` | 通过正式 Pion API 构造五条 DataChannel 和接收视频能力，并完整关闭。 |
| 修改 | `go.mod` | 补充 MyGo 原生控件所需的间接依赖，MyGo 仍固定为 `v1.0.0-beta.4`。 |
| 修改 / 新增 | `README.md`、`NATIVE_N2.md` | 原生构建、数据路径、生命周期和本次验收记录。 |
| 删除 | `frontend/` | 完整删除源码、依赖和构建目录，共 26,322 个文件。 |
| 删除 | `internal/gateway/server.go`、`sockets.go`、`screen.go`、`batch.go` | 删除本机 HTTP/WS、静态文件和浏览器批量接口。 |

`internal/window/manager.go`、N1 的存储/解码/会话核心继续复用。本次没有修改根模块或其他业务模块。

## 原生界面与并发规则

工作台使用固定约 210px 导航栏、自适应节点视口和约 350px 检查器。网格与列表通过原生控件构建，长中文名称允许换行；主题使用颜色插值切换。预览默认关闭，启用后按显示节点订阅；切换视图、过滤、删除和退出会取消相应订阅。每张缩略图与每个远控会话复用自己的 Bitmap，并只保留一张待绘制最新帧。

单节点检查器包含状态、目录、一条龙、配置组、工坊、快捷键和可轮转日志；批量控制台计算共同能力并显示逐节点结果。保存中的节点表单禁用取消，成功后独立刷新节点列表。检测结果仅能更新仍存在的节点；预览结束与批量结果使用订阅身份或执行代次，避免迟到结果覆盖新状态。

远控采用 UI 线程 `Bitmap.UpdateYUV`，设置 `NV12`、实际平面/步长和 `BT601`；JPEG 回退更新同一 Bitmap。后台回调只更新受锁快照、覆盖最新帧或取消上下文。Session、MJPEG 与日志的关闭和等待由回调外的拥有者执行，退出不等待 UI 队列继续运行。

输入按 Fit 留白、1:1 原画平移和 DPI 反算坐标，黑边不发送点击；键盘优先物理 Code，再回退 Physical/Key，保留左右修饰键、扩展键和重复 keydown。失焦、最小化和退出前发送 `release_all`。每次输入先吸收最新释放代数，防止释放后立即重新按下被旧刷新清除。

## 临时测试结果

在清理前执行全模块测试，共 18 项顶层测试，其中批量迟到结果含“换选择”“新批次”两个子场景。全部通过。

| 范围 | 已验证内容 |
| --- | --- |
| 工作台 UI，6 项 | 三栏与网格/列表、多选批量、搜索筛选、深浅主题、ICE 增删、密码掩码；100 帧覆盖的单槽和持久 Bitmap；真实回环 MJPEG/日志完整退出；旧预览与已删除节点的迟到结果；批量换选择与重入；保存期间取消门禁和弹窗卸载后的节点重载。 |
| 远控 UI / NV12 / 输入，6 项 | 宽屏/竖屏黑边、1:1 平移、DPI 和协议端点；完整物理键表、左右修饰键、扩展/重复键；奇数尺寸 NV12、非法平面/步长拒绝、动态分辨率和 JPEG 复用 Bitmap；1000 帧最新槽、并发快照和外部关闭；释放与重新按下交错；HUD、鼠标单事件、相对移动、失焦释放、双向剪贴板无回环、窄屏与全屏隐藏/唤醒。 |
| 服务与订阅，3 项 | 真实 MJPEG 解码、日志文件 `first.log → second.log` 轮转/脱敏/缓冲、实际 Pion 会话搭配回环信令；并发关闭及重复关闭。三项结束后上游活动连接数均为 0。 |
| 窗口索引，3 项 | 同节点复用和聚焦、旧实例关闭事件、并发创建/退出、迟到窗口销毁、回调重入、注册前关闭。 |

以下命令均在 `teamClient` 目录执行，退出码均为 0：

```powershell
# 纯 Go 静态检查和完整临时测试。
$env:CGO_ENABLED='0'
go vet ./...
go test -v ./... -count=1 -timeout 120s

# 竞态检查仅此步骤启用 CGO，生产构建仍使用 CGO=0。
$env:CGO_ENABLED='1'
go test -race -v ./... -count=1 -timeout 180s
```

普通测试：gateway `0.391s`、ui `0.829s`、window `0.397s`；race：gateway `2.061s`、ui `10.413s`、window `1.362s`，无竞态报告。其他包当时没有临时测试文件。

使用 MyGo `ui.NewTester` 生成并查看了 7 张工作台截图和 3 张远控截图：工作台为 1540×960 浅色及 1080×900 深色；远控为 1440×900 和 800×520。长名称、按钮、表单与检查器未见遮挡，窄屏远控 HUD 换行且断开按钮可见。Resize 后推进后续 UI 帧再截取，以反映最新视口尺寸。

这些是原生控件树和合成 NV12 的渲染验证；本轮没有重跑真实 Agent 的 H.264 视频、物理键鼠或桌面 GPU/托盘人工交互验收。N1 的历史实机媒体闭环结果单独保留在 `NATIVE_N1.md`，不计入本轮新测试结果。

## Windows GUI 构建与无窗口自检

```powershell
# 临时产物放入系统临时目录。
$env:CGO_ENABLED='0'
go build -ldflags="-H=windowsgui" -o "$env:TEMP\abgi-team-native-check.exe" .
$check = Start-Process -FilePath "$env:TEMP\abgi-team-native-check.exe" -ArgumentList '--self-check' -WindowStyle Hidden -Wait -PassThru
$check.ExitCode
```

构建退出码 `0`，产物大小 `30,734,848` 字节。`--self-check` 退出码 `0`；实际完成隔离临时目录中的 `store.Open`、`NewClientService`、Media Foundation H.264 解码器构造/关闭和 Pion 能力构造/关闭，不创建窗口或本机网关。隔离数据目录随自检退出清理。

## 清理与最终检查

按 `AGENTS.md` 清理本次新增的四个临时测试：

- `internal/gateway/native_n2_test.go`
- `internal/window/native_n2_test.go`
- `internal/ui/workbench_native_n2_test.go`
- `internal/ui/remote_n2_test.go`

同时删除上述 10 张 TEMP 截图和 `$env:TEMP\abgi-team-native-check.exe`；没有删除其他模块已有测试。清理后再次执行：

```powershell
# 此轮检查交付源码与纯 Go 构建，临时测试覆盖已按要求移除。
$env:CGO_ENABLED='0'
go vet ./...
go test ./... -count=1 -timeout 120s
go build ./...
```

三条命令均退出 `0`。清理后的所有包显示 `[no test files]`，前述 18 项临时测试结果来自清理前的普通和 race 验收。`go build ./...` 未在仓库输出 EXE。

最终静态检查确认 `frontend/` 与四个旧网关文件均不存在；客户端没有 `.html/.css/.js/.ts/.vue/.mjs/.cjs/.jsx/.tsx` 文件，生产 Go 源码没有前端嵌入、FileServer、WebView URL/Bindings、本机 HTTP/WS 监听或浏览器 CORS/CSP 实现。

根 `go.mod`、`go.sum` 与 `menu/` 对照任务开始时保存的 383 条 SHA256 基线全部匹配；其中 `menu/` 的 381 个文件库存也无新增或删除。它们原本已有的工作区修改已保留，本次未追加改动。

## 2026-12-08 远控能力与输入补充修复

本节是后续修复的独立记录，上文 18 项 N2 测试与截图属于此前验收。

- `internal/webrtc/signaling.go`：握手期与运行期统一通过 `setCapabilities` 写入能力，解锁后向 `OnCapabilities` 交付独立快照，修复能力仅在握手发送一次时原生 HUD 始终禁用的问题。其他回调已核对：流配置请求在建连后发出，其回执已有 `OnStreamConfig` 通知；媒体、数据和状态回调在后续阶段处理。
- `internal/ui/remote_window.go`：`ConnectRemote` 返回后、交给会话拥有者前补读最新能力；修复 `setMessage(nil)` 无法清空提示，并单独标记键鼠/剪贴板错误，发送成功或连接恢复只清除输入提示，保留其他业务错误。
- `internal/webrtc/channels.go`：新增 `ErrDataChannelNotReady`，区分尚未打开与真正关闭；尚未就绪时的释放操作不再取消正在建立的连接，真正的释放发送失败仍取消会话，触发远端兜底释放。
- `internal/ui/remote_view.go`：过滤建连期输入提示；三种鼠标按下均立即聚焦画布，包括首帧前和黑边；工具栏及系统全屏进退后恢复画布焦点；只有成功发送的按下才记录本地状态，避免跨建连组合键漏发修饰键；自动剪贴板同步仅在发送成功后更新去重文本，失败内容在后续轮询重试。
- `internal/ui/remote_input.go`：核对物理键、常用键、左右修饰键与鼠标映射，无需修改。上述修改均有中文注释。

新增后又按要求清理的两个临时测试为 `internal/webrtc/signaling_caps_fix_test.go` 与 `internal/ui/remote_capabilities_fix_test.go`，共 5 项顶层测试、4 个握手顺序子场景。使用真实 WebSocket/Pion，握手期只发送一次能力信令，经过 `webrtc.Connect`、`remoteModel` 和 MyGo `ui.NewTester`；另行覆盖真实 `remoteModel.start` 服务入口，无人工注入能力。修复前，两种顺序均复现握手能力回调次数为 0；修复后均通过。

验收覆盖 HUD 自动解除禁用、建连期悬停/三键/键盘/释放不取消连接且无残留提示、默认/首帧前/黑边焦点、左右中键及拖动、悬停、滚轮、字母/数字/Tab/Space/Enter/Escape/Alt/方向键、全屏进退后的输入、跨建连 Ctrl 组合键、剪贴板手动双向同步和自动重试。键鼠事件经真实数据通道到达 Pion 对端并解码为 `teamProto.InputEvent`。测试夹具缓存先于 offer 到达的 ICE 候选，安装远端 SDP 后排空，解决了 race 调度下夹具误关信令的问题。

以下命令均在 `teamClient` 目录执行，退出码均为 `0`：

| 阶段 | 命令与环境 | 结果 |
| --- | --- | --- |
| 清理前静态检查 | `CGO_ENABLED=0 go vet ./...` | 通过 |
| 清理前普通测试 | `CGO_ENABLED=0 go test -v ./... -count=1 -timeout 120s` | 全部通过；ui `0.994s`，webrtc `0.154s` |
| 清理前竞态测试 | `CGO_ENABLED=1 go test -race -v ./... -count=1 -timeout 180s` | 全部通过；ui `2.404s`，webrtc `2.342s`；无竞态报告 |
| 最新 GUI 构建 | `CGO_ENABLED=0 go build -ldflags="-H=windowsgui" -o "$env:TEMP\abgi-team-fix-check.exe" .` | 构建通过，`30,738,432` 字节 |
| 最新无窗口自检 | 运行上述 EXE 的 `--self-check` | 退出码 `0` |
| 清理后静态检查 | `CGO_ENABLED=0 go vet ./...` | 通过 |
| 清理后模块测试 | `CGO_ENABLED=0 go test ./... -count=1 -timeout 120s` | 通过；7 个包均为 `[no test files]` |
| 清理后纯 Go 构建 | `CGO_ENABLED=0 go build ./...` | 通过，未在仓库输出 EXE |

两个临时测试、`$env:TEMP\abgi-team-fix-check.exe` 和本轮临时源码基线目录已删除，没有删除其他模块原有测试。开始时已修改的 8 个受版本控制文件逐一核对 SHA256，均与本轮基线一致，原有改动已保留。

本轮输入闭环使用 MyGo 测试控件树与真实 Pion 数据通道；全屏焦点通过原生状态事件与 UI 刷新路径验证，剪贴板通过 MyGo 测试环境验证。本轮未操作真实 Agent 桌面的物理键鼠、系统全屏窗口或系统剪贴板，也未新增真实 H.264/GPU 人工验收。

## 2026-12-08 智能鼠标、系统光标与统一图标

本轮为 `teamProto`、`teamAgent` 和 `teamClient` 增加默认智能鼠标链路。遥测新增可选 `cursorVisible` 字段，旧端省略字段时保持绝对定位；被控端每 25ms 轮询系统光标状态，翻转时立即发送不清零统计周期的遥测，并在 DXGI/GDI 新鲜 BGRA 帧上按热点、桌面坐标和透明度叠加真实光标。控制端默认智能模式按远端状态切换绝对定位或中心锁定的相对位移，支持强制绝对/相对模式、隐藏本地光标、HUD/面板/失焦/断连/紧急组合键的幂等解锁。Windows 指针锁定使用纯 Go Win32 `ClipCursor`、`GetCursorPos` 和 `SetCursorPos`，按 DPI 将画布 DIP 矩形换算为物理像素，并以实例 owner 防止旧窗口解除新窗口的剪裁。

统一图标由 `teamClient/icon.go` 加载：优先使用可执行文件目录或工作目录旁的 `assets/app_icon.png`，损坏或缺失时回退到内嵌资源。占位图标位于 `teamClient/assets/app_icon.png`，同时挂载到托盘、主工作台和每个远控窗口；替换方式已写入 `README.md`。

清理前的临时验收覆盖 26 个顶层测试（协议 4、Agent 6、客户端图标 4、智能鼠标/UI 7、Windows 指针 5，另含回环和平台子测试），包括协议旧新版兼容与严格拒绝、Pion DataChannel 光标翻转、约 25ms 通知延迟、统计周期不重置、DrawIconEx 128 帧和 GDI 句柄稳定、默认智能切换、相对纯位移与纯按钮事件、CursorNone/HUD 恢复、面板/失焦/`Ctrl+Alt+Esc` 释放、DPI/剪裁/owner 交接和图标损坏回退。当前受限 Windows 会话的 `GetCursorInfo` 返回 Access Denied；测试记录该限制，但仍完成真实 `LoadCursorW`、`DrawIconEx` 绘制和句柄检查。

清理前通过：根模块 `CGO_ENABLED=1 go vet ./teamAgent/...` 与 `go test -race -v ./teamAgent/... -count=1`，`teamProto` 模块内同等 vet/race 检查，客户端 `CGO_ENABLED=0 go vet ./...`、普通测试及 `CGO_ENABLED=1 go test -race -v ./... -timeout 180s`。客户端 `CGO_ENABLED=0 go build -ldflags="-H=windowsgui"` 生成的临时 GUI 程序运行 `--self-check` 返回 0，随后已删除。

按 `AGENTS.md` 删除本轮新增的 7 个临时 `_test.go`、图标生成临时脚本和验证 EXE；未删除仓库原有测试或用户已有改动。清理后复核通过：在根模块运行 `CGO_ENABLED=1 go vet ./teamAgent/...` 与 `CGO_ENABLED=1 go test -race -v ./teamAgent/... -count=1`，在 `teamProto/` 独立模块运行同等 vet/race 检查；客户端运行 `CGO_ENABLED=0 go vet ./...`、`CGO_ENABLED=0 go test ./... -count=1`、`CGO_ENABLED=0 go build ./...`，以及 `CGO_ENABLED=1 go test -race -v ./... -count=1 -timeout 180s`，全部通过。清理后再次生成 Windows GUI 构建并运行 `--self-check`，退出码均为 `0`；随后删除 `$env:TEMP\abgi-team-smartmouse.exe`。最终确认三个模块目录无本轮临时测试，TEMP 中无该验证 EXE。

## 2026-12-08 节点工作台深色重设计

本节记录工作台视觉重设计的独立验收；前文 N2、远控和智能鼠标的测试数量与截图不计入本轮结果。实施前完整阅读重设计要求、项目约定、入口、图标与工作台源码，并通过 `go list -m -f '{{.Dir}}' github.com/egoist/mygo` 核对本机 MyGo `v1.0.0-beta.4` 的真实控件、主题和样式 API。

本轮修改 `main.go`、`internal/ui/workbench.go`、`workbench_nodes.go`、`workbench_inspector.go`、`workbench_forms.go`，新增 `workbench_theme.go` 与 `workbench_inspector_view.go`；`workbench_streams.go` 仅调整日志呈现。新增代码配有简体中文注释。业务与媒体协议、服务调用、5 秒刷新、任务与界面投递门禁、预览和日志订阅所有权、批量代次隔离及 `Close()` 等待路径继续复用。

- 默认深色信号与自定义 Slate Obsidian / Cyan-Blue 分层主题；入口在 `App.Run()` 前设置原生深色主题，切换时同步系统主题与颜色插值。品牌图标只解码一次，按 32×32 展示。
- 216px 品牌导航栏、选中指示条、2×2 状态微卡及底部添加、检测和主题操作；中栏采用双行紧凑工具栏，保留搜索、分段筛选、视图切换、实时预览与批量入口。
- 节点网格按实际列宽计算 16:9 预览和卡片高度，预览控制悬浮在右下角，远程、检测、编辑、删除保持单行；列表行高 72px，长名称允许两行。
- 340–350px 检查器包含摘要与 2×3 运行字段、快捷启动 / 快捷键 / 实时日志三个分页、可折叠动作芯片、双列快捷键卡和占用剩余高度的独立日志终端；选中至少两个节点自动进入批量模式，显示共同能力与逐节点结果。
- ICE 设置、节点新增与编辑、删除确认统一卡片边框和紧凑表单；删除确认使用危险色。工坊列表以稳定脚本 ID 渲染，同名项目能够分别保留。

### 本轮临时交互与截图验收

本轮仅新增一个临时测试文件 `internal/ui/workbench_redesign_test.go`，包含一个顶层 `TestWorkbenchRedesignTester` 及夹具。测试使用 `mygoui.NewTester`，并在 `TestMain` 中运行无窗口的真实 MyGo `App.Run()`，从 `WhenReady` 执行测试后调用 `App.Quit()`，使同步主线程主题 API 可以正常完成。

实际交互覆盖默认深色及深浅双向切换、搜索、状态分段筛选、网格 / 列表、检查器三个分页、折叠展开、多选自动批量、两节点批量成功结果、远程入口节点身份、节点新增 / 编辑 / 删除 / 取消，以及 ICE 添加 / 保存 / 删除与持久化。真实回环 HTTP、MJPEG 和 WebSocket 夹具验证日志订阅开关与密钥脱敏、切换列表停止预览、并发重复关闭和关闭后的任务 / 投递门禁；`Close()` 后预览与日志夹具活动连接数均为 0。

在 TEMP 生成并实际打开检查了以下 12 张深色截图，Tester 代理另行复核了全部窄屏状态：

| 尺寸 | 实际检查状态 | 结果 |
| --- | --- | --- |
| 1540×960 | 网格、列表、实时日志、批量调度，共 4 张 | 三栏边界清晰，卡片底部操作单行，日志和批量结果可读。 |
| 1080×680 | 网格、列表、实时日志、快捷键、编辑节点、添加节点、删除确认、ICE，共 8 张 | 无控件重叠或横向溢出；长节点名换行，摘要刷新可见；对话框字段与确认按钮完整，ICE 底部保存和添加可见。 |

最终截图中未发现需要继续修正的排版缺陷。窄屏的节点与快捷启动内容通过正常滚动展示，日志终端仍保留可用高度，快捷键保持双列布局。截图已按要求清理。

### 本轮命令与清理结果

以下命令均在 `teamClient/` 独立模块执行，退出码均为 `0`；生产检查与构建使用 `CGO_ENABLED=0`，只有竞态测试启用 CGO。

| 阶段 | 命令与环境 | 实际结果 |
| --- | --- | --- |
| 清理前静态检查 | `CGO_ENABLED=0 go vet ./...` | 通过 |
| 清理前全量普通测试 | `CGO_ENABLED=0 go test -v ./... -count=1 -timeout 120s` | 通过；UI 测试包 `0.921s`，本轮顶层测试 `0.73s`；其他 6 个包无测试文件 |
| 清理前全量竞态测试 | `CGO_ENABLED=1 go test -race -v ./... -count=1 -timeout 180s` | 通过；UI 测试包 `10.693s`，本轮顶层测试 `9.44s`；无竞态报告 |
| Windows GUI 构建 | `CGO_ENABLED=0 go build -ldflags="-H=windowsgui" -o "$env:TEMP\abgi-team-redesign.exe" .` | 通过；产物 `32,244,736` 字节 |
| 无窗口自检 | 运行上述 EXE 的 `--self-check` | 退出码 `0` |
| 清理后静态检查 | `CGO_ENABLED=0 go vet ./...` | 通过 |
| 清理后模块测试 | `CGO_ENABLED=0 go test ./... -count=1` | 通过；7 个包均为 `[no test files]` |
| 清理后纯 Go 构建 | `CGO_ENABLED=0 go build ./...` | 通过；未在仓库输出 EXE |

已删除本轮临时测试、12 张 TEMP 截图、`abgi-team-redesign.exe` 和临时基线 JSON，共 1 个测试文件及 14 个 TEMP 文件。保留 `assets/app_icon.png`，没有清理其他模块已有测试。`gofmt -l` 对本轮 8 个 Go 源文件无输出。

清理前对照任务开始保存的 383 条 SHA256 基线，根 `go.mod`、`go.sum` 及 `menu/` 中的 381 个基线文件全部匹配；使用与基线相同的 `rg --files menu` 范围复核文件库存，无新增或删除。忽略目录中的依赖和构建文件不属于该库存。工作区原有修改已保留，本轮没有改动根模块或 `menu/`、`menu/web/`。

本轮视觉验收来自 Tester 的真实控件渲染，订阅与动作验收使用本机回环服务；Windows GUI 自检覆盖存储、服务、H.264 解码器及 Pion 能力的构造与关闭。本轮未新增真实 Agent、桌面 GPU 或系统窗口 / 标题栏的人工运行验收。

## 2026-12-08 H.264 抗丢包、乱序与软件编码清晰度修复

本节记录 `codex_video_clarity_fix.md` 要求的独立验收，前文各轮测试和截图不计入本轮。实施前已阅读指定源码和项目约定，通过 `go doc github.com/pion/webrtc/v4.SettingEngine` 核实 `SetReceiveMTU`、`SetNet` 等真实 API，并对照微软 Windows SDK `codecapi.h` 核对 RateControlMode、MaxBitRate、NumWorkerThreads 的 GUID 与枚举。新增生产代码使用简体中文注释；客户端保持独立模块和纯 Go Windows 编译。

### 生产修复

- `internal/decoder/h264_depacketizer.go`：起流及真丢包、FU/STAP 异常、缺 Marker、超限等异常后关闭参考链门禁；只有完整且含 SPS/PPS 的 IDR 才能恢复，P 帧不交付解码器。PLI 约 200ms 节流，回调在锁外执行。`RequireKeyframe()` 同时丢弃当前半帧。
- RTP 重排采用最多 64 包、20ms 等待窗口，正常连续包立即交付。缓存按真实到达时间判定缺口是否过期，避免多个旧缺口逐个额外等待；兼容序号回绕、快速补包、重复包与旧包。整张 P 帧丢失后，只有新时间戳且从完整 SPS 单 NAL 或 STAP-A 首项 SPS 开始才能重新组帧，仍需后续连续序号、SPS/PPS+IDR 和 Marker；同时间戳残帧、缺参数集、缺 FU 首片及参数集后再缺片继续拒绝。
- `internal/webrtc/video.go`：短读期限驱动 `Poll()`，没有新包时也能结束重排等待；原生解码失败立即 `RequireKeyframe()` 并请求 PLI，停止同批剩余访问单元，避免沿损坏参考链继续解码。
- `internal/webrtc/peer.go`、`../teamAgent/manager.go`：配置接收 MTU 2048；在 `ListenUDP`、`DialUDP`、`ListenPacket` 创建路径尝试设置实际 UDP 内核收发缓冲各 4MiB。封装不接管套接字生命周期，仍由 Pion/ICE 关闭，网卡信息在候选收集时刷新。两端三条路径的 `SO_RCVBUF`、`SO_SNDBUF` 实测均为 4,194,304 字节。
- `../teamAgent/encoder/mf_h264_windows.go`、`mf_native_windows.go`：码控优先顺序为 PeakConstrainedVBR(1)、CBR(0)、UnconstrainedVBR(2)、Quality(3)，初始化与调档配置均值和约 1.25 倍峰值，峰值配置不超过 50Mbps；软件工作线程数按 `min(8,max(2,NumCPU()/2))` 可选设置，记录驱动拒绝、硬件回退、所选模式及参数回读。
- 实测发现系统软件 MFT 接受运行期码率属性写入，却仍按旧档位输出。软件调档改为在同一 COM 工作线程建立新 MFT、完成真实编码探测后替换旧实例；失败保留原实例，新实例首个有效输出必须为完整 IDR。`../teamAgent/stream.go` 自动减负优先降 FPS，并保留用户目标码率，避免每次降帧继续将码率打折。

### 真实 1080p 软件编码与 MF 还原

在本机 Windows 使用真实 `teamAgent/encoder`，`DisableHardware:true` 强制并断言实际模式为 `h264-sw`。输入为 1920×1080、30FPS，包含小文字、彩色棋盘、斜向颜色区域和持续变化的细节纹理。通过同一对外编码器实例连续切换 `4000 → 8000 → 16000 → 4000 Kbps`，每档预热 120 帧、计量 300 帧，GOP 60 帧；四档使用完全相同的输入序列。真实编码测试通过，耗时 49.73s。

码率按 30FPS 媒体时间计算；吞吐仅按 `Encode` 调用耗时计算，包含 BGRA→NV12 转换与编码，不包含合成输入和文件写入，也不是桌面采集端到端 FPS。

| 目标 Kbps | 300 帧实际 Kbps | 后 150 帧 Kbps | 编码吞吐 FPS | MF 解码帧数 | 5 张采样平均 Y / UV PSNR |
| ---: | ---: | ---: | ---: | ---: | ---: |
| 4000 | 6363.5 | 6360.2 | 105.07 | 300 | 20.25 / 32.43 dB |
| 8000 | 7268.1 | 7989.8 | 92.59 | 300 | 20.93 / 32.54 dB |
| 16000 | 16309.6 | 16954.7 | 87.45 | 300 | 28.12 / 34.77 dB |
| 4000（调回） | 6363.5 | 6360.2 | 89.86 | 300 | 20.25 / 32.43 dB |

共 1200 个计量访问单元全部经真实 Windows MF 解码，每个访问单元恰有一张 1920×1080 可见画面。每档 5 张 IDR 对照原始 NV12 计算 PSNR；已实际打开并查看第一档和 16000 档的解码 PNG，后者小文字和棋盘细节更清楚。这些有损合成画面的 PSNR 不是无损画质承诺。

4Mbps 档约 6.36Mbps，不能宣称严格遵守配置的 5Mbps 峰值。为查清原因，另做真实软件 MFT 对照诊断：PCVBR 默认桶 1,875,000 字节、PCVBR 改 500,000 字节桶、CBR 默认桶 1,500,000 字节，三种设置的各计量窗口输出完全相同；每种末尾 4 个真实输出 Sample 的 `MFSampleExtension_VideoEncodeQP` 均为 51，已到最大量化参数。诊断测试通过，35.38s。本次强动态细节源触及当前软件编码器量化边界，改 CBR 或缩桶没有解决该档超限；参数写入/回读成功不代表输出硬限幅。微软文档中 PCVBR 的 MaxBitRate 描述为漏桶排空速率，也不能等同单张 IDR 大小上限：<https://learn.microsoft.com/en-us/windows/win32/medfound/h-264-video-encoder>。

### 真实 Pion / UDP / SRTP / MF 闭环

每个子场景输入同一组真实编码的 90 帧，跨越第 60 帧的下一张 IDR，经实际 Pion PeerConnection、UDP 与 SRTP 接收，再交给生产解包器及真实 MF 解码。正常场景交付帧与无丢包参考解码的可见 NV12 像素逐字节一致；丢片或主动关闭门禁后，索引 5 至下一张 IDR 之前的 P 帧均被拦截，索引 60 的完整 IDR 立即恢复，其后的可交付帧仍与参考逐像素一致。

| 场景 | 结果 |
| --- | --- |
| 顺序、2 包乱序、6 包乱序 | 均通过，PLI=0，无损恢复全部 90 帧 |
| 发送前线上 6 包乱序 | 真实 UDP 发送前交叉中间包，接收后恢复全部 90 帧，PLI=0 |
| 快速补包 | 在真实收包后的解包入口每组延迟缺口包 3ms，全部 90 帧恢复，PLI=0；此为受控 NACK 补包时序模拟，不是公网 NACK 成功率验收 |
| FU 缺片 | 拒绝残帧及其后 P 帧，下一完整 IDR 恢复，约 200ms 请求一次 PLI |
| 解码失败门禁 | `RequireKeyframe()` 后拦截 P 帧并在下一完整 IDR 恢复；另有生产 `decodeVideoUnits` 真实错误返回夹具覆盖同批余帧停止提交 |

临时夹具曾以数倍媒体速度发送，并在接收协程每 6 包暂停 3ms，造成 SRTP 内部 1,000,000 字节队列积压。原始接收序号检查确认在补包注入前已出现 `830 → 834` 缺口，不能将此归为解包恢复失败。最终测试按实际 30FPS 节奏发送，保留 3ms 补包注入和生产 20ms 窗口；普通与 race 的七种完整回环全部通过。

纯解包临时测试另覆盖 1080p 大访问单元、2～6 包乱序、快速补包、单包丢失、FU 缺首/尾片和类型变化、STAP 长度异常、缺 Marker、序号回绕、64 包窗口溢出、`RequireKeyframe()`、多个缺口计时，以及整张 P 帧丢失后恰逢完整 IDR 的正反边界。

### 清理前命令结果

以下检查退出码均为 0。`teamProto/` 是独立 Go 模块，根目录的合并 `./teamProto/... ./teamAgent/...` 模式不能跨越模块边界，故协议部分在 `teamProto/` 内执行等价命令；没有为运行命令而修改根模块文件。

| 目录 | 命令 / 环境 | 结果 |
| --- | --- | --- |
| 根目录 | `CGO_ENABLED=1 go vet ./teamAgent/...` | 通过 |
| 根目录 | `CGO_ENABLED=1 go test -race -v ./teamAgent/... -count=1` | 通过，无竞态；单独的长编码夹具由显式开关启动 |
| `teamProto/` | `CGO_ENABLED=1 go vet ./...`、`go test -race -v ./... -count=1` | 通过；当前无测试文件 |
| `teamClient/` | `CGO_ENABLED=0 go vet ./...` | 通过 |
| `teamClient/` | `CGO_ENABLED=0 go test -v ./... -count=1 -timeout 180s` | 完整通过；decoder 0.621s、webrtc 40.741s |
| `teamClient/` | `CGO_ENABLED=1 go test -race -v ./... -count=1 -timeout 180s` | 完整通过；decoder 1.289s、webrtc 54.098s，无竞态 |
| `teamClient/` | `CGO_ENABLED=0 go build -ldflags="-H=windowsgui" -o "$env:TEMP\abgi-team-clarity.exe" .` | 通过；32,275,968 字节 |
| `teamClient/` | 隐藏运行上述 GUI 的 `--self-check` | 退出码 0 |

生产 Go 文件 `gofmt -l` 无输出。清理前对照任务开始保存的 386 条 SHA256 基线，根 `go.mod`、`go.sum`、客户端 `go.mod`、`go.sum`、`assets/app_icon.png` 和 `menu/` 均无本轮改动；`menu/` 381 个文件的库存无新增或删除。工作区任务开始时已有的其他修改继续保留。

### 清理后复核与交付范围

按项目约定删除本轮新增的 8 个临时测试：Agent 的 `udp_clarity_windows_test.go`、`stream_clarity_test.go`，编码器的 `clarity_verification_windows_test.go`、`clarity_rate_diagnostic_windows_test.go`，客户端的 `h264_clarity_test.go`、`video_clarity_loopback_test.go`、`video_clarity_error_test.go`、`udp_clarity_windows_test.go`。同时删除 TEMP 中的 `abgi-video-clarity-verification`（包括 H.264、NV12、解码 PNG、计量清单和基线）、`abgi-team-clarity.exe` 及最终复核用基线副本。未删除其他模块已有测试或 `assets/app_icon.png`。

以下命令在清理后重新执行，退出码全部为 0。由于本轮测试已按要求移除，各测试包均显示 `[no test files]`；真实编码、网络与解码验收结果以上文清理前实测为准。

| 目录 | 环境与命令 | 最终输出 |
| --- | --- | --- |
| 根目录 | `CGO_ENABLED=1 go vet ./teamAgent/...`、`go test -race -v ./teamAgent/... -count=1`、`go build ./teamAgent/...` | vet/build 无错误输出；4 个包均为 `[no test files]` |
| `teamProto/` | `CGO_ENABLED=1 go vet ./...`、`go test -race -v ./... -count=1`、`go build ./...` | vet/build 无错误输出；1 个包为 `[no test files]` |
| `teamClient/` | `CGO_ENABLED=0 go vet ./...`、`go test -v ./... -count=1 -timeout 180s`、`go build ./...` | vet/build 无错误输出；7 个包均为 `[no test files]` |
| `teamClient/` | `CGO_ENABLED=1 go test -race -v ./... -count=1 -timeout 180s` | 7 个包均为 `[no test files]`，无竞态报告 |
| `teamClient/` | `CGO_ENABLED=0 go build -ldflags="-H=windowsgui" -o "$env:TEMP\abgi-team-clarity.exe" .` | 构建通过，32,275,968 字节 |
| `teamClient/` | 隐藏运行最新 GUI 的 `--self-check` | 退出码 0；完成后再次删除该 EXE |

清理后再次核对 386 条受保护 SHA256，全部匹配；`menu/` 仍为 381 个文件，库存差异为 0。最终检索本轮测试、媒体和构建产物均无残留，7 个生产 Go 文件的 `gofmt -l` 无输出。

本轮真实验收覆盖本机系统软件 H.264 编码器、真实 Pion UDP/SRTP 回环及 Windows MF 解码。没有进行实体桌面采集、GPU 编码、跨公网链路或人工远控会话验收；编码吞吐和回环结果不能外推为这些环境的性能或无丢包保证。4Mbps 强细节源的实际超限和受控补包场景的边界已如实记录。
