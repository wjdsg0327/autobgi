# 原神纯 Go 更新核心

`genshinupdate` 仅负责已有原神安装的正式版本更新。HTTP、维护保护、BGI/游戏进程退出与恢复由调用方负责。`genshin/service/engine.go` 已使用同一导出接口。

```go
installation, err := genshinupdate.Detect(genshinupdate.Options{GameExe: gameExe})
check, err := genshinupdate.Check(ctx, genshinupdate.Options{GameDir: installation.GameDir})
result, err := genshinupdate.Run(ctx, genshinupdate.Options{GameDir: installation.GameDir}, func(p genshinupdate.Progress) {
    // p.Stage / p.Message / p.CurrentFile / p.DownloadedBytes / p.DownloadBytes
})
```

- `Detect` 不访问网络，要求游戏目录包含有效 `[General] game_version` 和区服对应 exe。支持 `cn`、`global`、`bilibili`；自动识别 exe、channel 和 cps。
- `Check` 只读取官方分支和构建 JSON。`DownloadBytes`、`RequiredBytes` 是所选资源包的上界，并非精确差分大小。
- `Run` 的回调阶段为 `checking`、`planning`、`downloading`、`verifying`、`committing`、`completed`。回调串行执行；回调应快速返回。错误由返回值交给调用方展示。
- `Options.VoiceLanguages == nil` 保留已安装语音，通过根目录 `Audio_*_pkg_version`、Persistent/audio_lang_14 和 AudioAssets 目录识别；显式空列表只更新游戏资源。显式语言支持 zh-cn/en-us/ja-jp/ko-kr。
- `Run` 不进行自动降级。没有未完成事务且已有版本不低于官方正式版本时返回 completed；存在事务时必须校验和恢复，即使 config.ini 已写入目标版本。
- `Result` 始终返回 `status`（completed/cancelled/failed）、`recoveryRequired` 和可选 `error`。调用方必须同时检查错误和恢复字段。`RecoveryRequired(opts)` 可离线检查持久标记，供启动 guard 使用。

## 更新路径

1. 读取官方正式 Sophon 构建，下载所选游戏/语音清单，校验解压后的长度和 MD5，解析 protobuf。
2. 校验本地完整文件；从旧版官方清单建立块哈希到本地偏移的索引。旧版清单不可用时回退到目标偏移校验和缺失块下载。
3. 默认 4 个块并发（最多 16），优先复用校验通过的暂存块、本地块与缓存块。网络故障重试，损坏块重新下载；压缩前后长度和 MD5 都必须匹配。
4. 在游戏目录内暂存完整目标文件。再次校验所有文件后逐个原子替换，删除官方明确列出的废弃普通文件，最后原子更新 config.ini 的 game_version，保留其他配置。
5. 提交前可取消并保留已验证的缓存和暂存文件；提交一旦开始会忽略取消。提交前持久化 `.abgi-update-transaction.json`，文件替换失败或进程中断后保留该事务；`RecoveryRequired` 用于阻止游戏启动。续跑固定到事务中的区服、语音和目标版本，恢复完成后清除标记并清理块缓存。

默认暂存目录为游戏目录下 `.abgi-update`，自定义 CacheDir 必须仍在游戏目录内。互斥锁固定在游戏目录 `.abgi-update.lock`，更换缓存目录也不能绕过；进程退出后系统自动释放锁。写入前检查可用空间，按尚未暂存的目标范围和缺少的解压块缓存预留空间，已验证的完整暂存文件通过重命名提交，不会再次要求整文件空间。大型资源文件仅少量块变化时，仍需要完整目标文件的暂存空间。

拒绝目录穿越、Windows 盘符/ADS、保留设备名、重复目标路径、符号链接/目录联接，以及清单对配置和更新缓存的覆盖。目录空间、占用文件、协议或校验失败均返回明确错误。提交前失败不修改游戏文件；提交中失败可能留下混合版本，或者已经写入新版本但尚未清除事务。这里不做全目录回滚，不能将失败视为安全完成；必须保留启动 guard，重新 Run 恢复至一致版本。事务还保存待删除资源清单，恢复时不替换为新的废弃文件配置。标记损坏或无法读取时拒绝自动完成并保持恢复要求。

首版使用 Sophon chunk 组装完整文件，没有采用 HDiff/LDiff 原生补丁算法。下载量取决于本地可验证块的复用比例；临时空间取决于实际改变的完整文件大小。

## 独立助手

保留 `abgi-updater.exe` 原有重启参数，新增子命令：

```text
abgi-updater.exe genshin-update --game-dir "D:\Genshin Impact Game" --check
abgi-updater.exe genshin-update --game-exe "D:\Genshin Impact Game\YuanShen.exe" --workers 4 --cancel-file "D:\Temp\abgi-cancel"
```

stdout 是 NDJSON，`type` 为 check/progress/result/error，`data` 为相应结构或错误字符串。退出码 0 成功，1 更新失败或提交前取消，2 参数错误。失败也输出结构化 result，并保留原有 error 字符串事件。Ctrl+C 和 `--cancel-file` 都只取消 ctx；文件不存在时继续，出现后请求取消。提交开始后等待一致提交完成，不强杀进程。助手子命令不负责维护锁或关闭游戏/BGI，调用前必须由主进程完成维护编排。

## 协议依据和验证

参考本机已读取的 Starward 源码版本 `df8ae07`：

- https://github.com/Scighost/Starward/blob/df8ae07/src/Starward.RPC/GameInstall/Sophon.proto
- https://github.com/Scighost/Starward/blob/df8ae07/src/Starward.Core/HoYoPlay/HoYoPlayClient.cs
- https://github.com/Scighost/Starward/blob/df8ae07/src/Starward.Core/HoYoPlay/GameSophonChunkBuild.cs
- https://github.com/Scighost/Starward/blob/df8ae07/src/Starward.RPC/GameInstall/GameInstallFile.cs
- https://github.com/Scighost/Starward/blob/df8ae07/src/Starward.RPC/GameInstall/GamePackageService.cs

官方 API：`hyp-api.mihoyo.com/hyp/hyp-connect/api/getGameBranches`、`getGameDeprecatedFileConfigs`，以及 `downloader-api.mihoyo.com/downloader/sophon_chunk/api/getBuild`；国际服使用对应 sg-hyp-api / sg-downloader-api.hoyoverse.com。

纯 Go Zstandard 依赖为 `github.com/klauspost/compress v1.18.2`，protobuf 使用项目已有 `google.golang.org/protobuf/encoding/protowire`，Windows 文件替换、空间检查和锁使用已有 x/sys/windows。无需 CGO、.NET 或外部工具。

```sh
CGO_ENABLED=0 go -C genshin build ./update ./helpercli ./service
CGO_ENABLED=0 go -C genshin vet ./update ./helpercli ./service
```

更新协议及离线更新、取消、恢复、校验等流程已完成验证；按项目约定，验证用 `_test.go` 文件已在完成后清理。此前也只读核对过官方小型中文语音清单，未对真实安装执行更新。
