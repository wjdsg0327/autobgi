# 原神更新 HTTP / 进程 / 维护交接

本模块由 `genshin/routes.go` 注册到现有带鉴权的 `/api` 路由组，使用纯 Go 核心进行只读检查，并通过内嵌更新助手执行更新。助手由后端提取，取消使用文件信号，进程退出前一直保留维护占用。

## HTTP 契约

成功响应统一为 `{ "status": "success", "data": { ... } }`，错误为 `{ "status": "error", "message": "...", "error": "..." }`。

| 方法 | 路径 | 行为 |
| --- | --- | --- |
| GET | `/api/genshinUpdate/check?installPath=...` | 只读检查安装和官方版本信息 |
| POST | `/api/genshinUpdate/start` | 创建后台任务，返回 HTTP 202 |
| GET | `/api/genshinUpdate/status` | 查询最新任务，包括终态 |
| POST | `/api/genshinUpdate/stop` | 请求取消，返回 HTTP 202；清理结束前仍为运行中 |

另外保留 `POST /check` 和 `POST /cancel` 入口。开始和检查支持 JSON `{ "installPath": "D:/Games/Genshin Impact Game" }`，也支持 `gameDir` 或 `gameExe` 和可选 `region`（`cn/global/bilibili`）。`installPath` 可以是目录或游戏 EXE，不能与 `gameDir/gameExe` 同时指定。空请求从 BetterGI 的 `User/Config.json` 读取路径，再回退已有 BGI 配置缓存。

检查返回 `installPath/currentVersion/targetVersion/region/audioLanguages/engineReady/canUpdate/downloadBytes/requiredBytes/message`。`engineReady` 为内置真实 Go 引擎的可用标记，检查失败直接返回错误。

任务返回 `id/source/state/running/phase/progress/installPath/currentVersion/targetVersion/currentFile/downloadedBytes/totalBytes/message/error/startedAt/finishedAt`。`source` 由服务端启动入口固定为 `schedule`（凯瑟琳值班表）或 `manual`（首页手动更新），初始闲置状态可省略。运行态为 `preparing/checking/downloading/verifying/installing`，终态为 `completed/failed/cancelled`，初始为 `idle`。重复开始返回 HTTP 409。

值班表触发客户端更新时，直接在 ABGI 所在 Windows 用户的交互桌面创建原生进度窗口，无需打开网页。窗口显示实际阶段、百分比、当前文件、下载量及终态，并绑定本次运行；关闭窗口不取消或重复执行更新，更新结束也不会等待用户点确认而阻塞原有自动关机。首页手动更新继续使用原有网页窗口。

检查和任务结果增加布尔字段 `recoveryRequired`，其余字段和状态保持兼容。检查失败时错误响应也带此字段。服务重启后，idle 状态会根据配置路径离线检测事务，不能将 idle 或旧版本号视为安全启动的依据。

## 执行和维护

- 开始前先用引擎离线校验游戏安装，再获取唯一维护锁；不会因无效路径关闭进程。
- `maintenance.Begin/Acquire` 只协调原神资源更新与明确会启动原神、BetterGI 的入口，例如配置组、一条龙及联机启动。普通定时任务、通知、签到、OBS、通用脚本和无关程序不申请此许可。
- 关闭原神和 BetterGI、用户发起的关机、重启、取消关机及退出不因原神更新或恢复状态被跳过。更新模块不接管其他任务的电源控制；版本任务中的更新是附加步骤，失败仍记录错误并继续用户选择的关闭、关机和原有日期顺延。
- 首页仅使用 `HelperEngine.Run`：提取内嵌 `abgi-updater.exe`，以 `genshin-update --cancel-file ...` 启动并读取 NDJSON。`GoEngine` 仅做只读检测，不实现更新执行接口。取消、协议错误或进度回调异常时均等待子进程实际退出后再释放维护锁。
- 关闭当前 Windows 会话内的 BetterGI、HoYoPlay 和原神，先停自动化及启动器，再停游戏，等待实际退出并重新枚举。权限错误、查询失败或持续重启均中止更新。
- 按 PID 打开进程后核对实际镜像名称，防止枚举后 PID 被复用。
- 任务脱离 HTTP 请求生命周期，关闭页面不取消更新。取消后保留维护锁，直到同步引擎返回、文件操作结束。
- `maintenance` 保存维护世代。BetterGI 和原神轮询在维护期间只同步进程状态；即使整个维护发生在两次轮询之间，也会丢弃主动关闭产生的变化，不触发异常关闭通知或续跑。后续普通进程变化沿用原有行为。
- 不主动重启游戏或 BetterGI。
- `maintenance.Acquire` 同时检查持久化事务；任务退出和后端重启后仍阻止自动启动。恢复任务使用 Begin，允许重新 Run 处理未完成事务。
- 提交前响应取消；提交开始后只等待一致提交，失败时保留标记及恢复提示，不声称已回滚。

## 构建验证

从项目根目录执行：

```sh
CGO_ENABLED=0 go -C genshin build ./service ./maintenance ./update
CGO_ENABLED=0 go -C genshin vet ./service ./maintenance ./update
```

迁移后已使用临时目录和模拟网络验证 HTTP 到资源校验、版本提交的链路，以及并发互斥、取消、失败重试和助手协议。验证用 `_test.go` 文件按项目约定在完成后清理，不保留在交付目录中。
