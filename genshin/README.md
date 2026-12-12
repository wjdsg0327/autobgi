# genshin 后端模块

新增的原神后端业务代码统一放在本目录。其他目录只保留路由注册、宿主配置传入和通用助手分派等接入代码。

源码目录为 `genshin/`，Go 模块路径为 `auto-bgi/genshin`。根 `go.mod` 通过本地 `replace` 接入本模块，不需要 `go.work`。模块保持纯 Go，不依赖 .NET。

## 目录与入口

| 文件或目录 | 导入路径 | 职责 |
| --- | --- | --- |
| `routes.go` | `auto-bgi/genshin` | 统一路由注册、游戏目录配置解析和恢复保护接入 |
| `update/` | `auto-bgi/genshin/update` | 官方版本与清单、分块下载、校验、安装和事务恢复 |
| `service/` | `auto-bgi/genshin/service` | HTTP、后台任务、进程协调、助手调用及进度协议 |
| `maintenance/` | `auto-bgi/genshin/maintenance` | 更新与自动任务的互斥、恢复保护和电源操作许可 |
| `helpercli/` | `auto-bgi/genshin/helpercli` | `abgi-updater.exe genshin-update` 命令，入口为 `Execute(args []string) int` |
| `progresswindow/` | `auto-bgi/genshin/progresswindow` | 纯 Go Win32 原生进度窗口，不依赖网页、WebView 或 .NET |
| `ingredientflow/` | `auto-bgi/genshin/ingredientflow` | 料理目录、药剂参考数据、食材加工规则和进度计算引擎 |

`update`、`service` 的包名分别保留 `genshinupdate`、`genshinservice`，已有导出 API 保持兼容。HTTP 仍使用带鉴权的 `/api/genshinUpdate`，取消协议、进度状态和更新行为保持原样。

`ingredientflow` 是食材一条龙的唯一业务数据入口。料理目录生成脚本、参考数据、库存匹配、材料需求计算和校验规则都放在该目录；根模块的 `menu/routes_cooking_progress.go` 只负责接入登录、扫描账户和数据库，避免独立 `genshin` 模块反向依赖宿主代码。旧 `CDCollectionManagement.CookingRecipe*` 符号保留为兼容别名，新增代码应直接使用 `auto-bgi/genshin/ingredientflow`。

## 主项目接入

根 `go.mod` 声明：

```go
require auto-bgi/genshin v0.0.0

replace auto-bgi/genshin => ./genshin
```

`menu/genshin.go` 只装配宿主配置和内嵌助手：在现有配置加载后，由 `menu.init` 调用 `genshin.NewRuntime`，早于后台服务和 `TaskCron.TmStart()`。初始化同时创建共享更新服务和注册恢复保护，不依赖 HTTP 启动。`menu/routes_api.go` 调用同一个 Runtime 的 `RegisterRoutes`，复用其内部服务；定时任务通过同一 Runtime 的 `Update` 等待本次运行的结果。通过 `Options.ReadSettings` 动态提供 `Settings{BetterGIAddress, InstallPath}`，通过 `Options.EnsureHelper` 注入 `updaterpayload.Ensure`。配置文件读取及游戏路径解析均在本目录完成，模块不反向依赖宿主的配置包或资源包。

通用助手的 `cmd/abgi-updater/main.go` 直接分派到 `helpercli.Execute`；原有 ABGI 重启、健康检查与回滚代码继续由通用助手负责。

值班表先关闭原神和 BGI，再由更新助手使用 `--progress-window=true` 创建当前 Windows 会话的原生窗口。进度回调只更新内存快照，窗口线程负责绘制；界面关闭不会取消资源更新。百分比标明预估，下载量与包含本地复用的资源上限分开显示，只有实际成功终态显示 100%。终态提示会自动结束，不等待用户确认；不可交互的系统会话会记录窗口不可用并继续更新。

## 构建与验证

主项目继续使用现有构建脚本，按原有顺序先构建内嵌助手，再编译主程序。可在项目根目录单独检查本模块：

```sh
CGO_ENABLED=0 go -C genshin build ./...
CGO_ENABLED=0 go -C genshin vet ./...
```

目录迁移后已使用原有离线测试验证引擎、服务、维护互斥和助手协议；未运行真实游戏更新。按项目约定，验证完成后的 `_test.go` 文件已清理，后续任务的临时验证文件同样在交付前清理。
