# ABGI每日智能规划

## 运行前配置

在 BetterGI 的脚本设置界面配置任务；`src/config.js` 负责读取并校验设置。ABGI 启动时会将本机服务地址与 API 密钥同步到脚本默认设置，以及已包含本脚本的 BetterGI 配置组。

- `abgiBaseUrl`：本机 ABGI 网页服务地址，例如 `http://127.0.0.1:8083`，由 ABGI 启动时自动填写。
- `abgiApiKey`：ABGI 的 API 密钥，来自 `abgiUser.yaml` 的 `auth.api_key`，由 ABGI 启动时自动填写；普通接口使用名为 `apiKey` 的请求头。
- `targetUid`：望月账号 UID 下拉框；默认“自动选择最新快照”，选择最新的完整快照。
- `enableResin`、`enableGather`、`enableFight`：分别控制树脂任务、材料采集和材料讨伐。
- `enableRepoFallback`：本地未找到路线时，是否自动从 ABGI 仓库搜索并安装。
- `maxRunMinutes`：本次运行最长分钟数，默认 60；设置界面提供 15 至 180 分钟的选项。

## 队伍配置与战斗策略

`combatPartyName`（战斗队伍）与 `gatherPartyName`（采集队伍）由用户在脚本设置中手动填写游戏内队伍名称；留空则沿用当前队伍。

`combatStrategyPath` 支持 `.txt` 与 `.json` 战斗策略，默认“使用 BetterGI 默认策略”。ABGI 启动时会扫描 BetterGI 的 `User/AutoFight/` 目录及其子目录，将策略文件（如 `示例策略.txt`、`群友分享/示例策略.json`）同步为下拉选项（不含 `User/AutoFight/` 前缀）；调度执行时会自动保留 `.txt` / `.json` 扩展名并补齐 `User/AutoFight/` 前缀。注意：当 `combatPartyName` 留空（使用 BetterGI 自动队伍）时，秘境与 Boss 也会交由 BetterGI 按队伍自动匹配策略，不会强制覆盖脚本策略。

## ABGI 接口

脚本通过 BetterGI 的 `http.request` 调用以下接口：

- `GET /api/moongazer/snapshots`
- `GET /api/moongazer/export?id=...`
- `GET /api/moongazer/planner?uid=...`
- `GET /api/CD-Aware-AutoGather/ReadInfo?status=2`
- `GET /api/scriptGroup/localPathingFiles`

望月接口返回的 `data` 包装会自动兼容。路线接口返回相对 `User/AutoPathing` 的 JSON 路径；脚本只传递安全的相对路径给 `pathingScript.runFileFromUser`。

## BetterGI HTTP 权限与启动同步

ABGI 启动时自动同步本机服务地址与 API 密钥。检测到 BetterGI 已安装本脚本后，还会补齐脚本清单的 HTTP 白名单，并自动开启 BetterGI 配置中已有且关闭的 JS HTTP 权限开关。脚本清单通过 `http_allowed_urls` 声明 `http://127.0.0.1:*/*` 与 `http://localhost:*/*` 白名单，可适配本机 ABGI 的不同端口；启动同步还会补充实际服务地址对应的白名单。

若 BetterGI 尚未保存对应 HTTP 权限字段，或使用未支持自动同步的旧版 ABGI，请在 BetterGI 设置中手动确认“允许 JS HTTP 请求”（名称可能随版本略有变化）已开启，并重新启动 ABGI 完成同步。未开启权限时，脚本会在读取望月数据阶段失败并通知。
