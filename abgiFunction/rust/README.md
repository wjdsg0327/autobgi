# BetterGI 桌面分身 DLL

此 Rust 子项目构建 Windows x64 动态库 `BgiDesktopAvatar.dll`，由 AutoBGI 的 Go 代码调用。运行时 Go 加载的是 **ABGI 可执行文件所在目录**的 `bin/BgiDesktopAvatar.dll`，不是当前工作目录或 Rust 的 `target` 目录。

## 连接确认与匹配边界

- 窗口按完整 EXE 路径、同一 Windows 会话和 PID 绑定；单实例接管仅接受唯一匹配进程，窗口或控件存在多个候选时停止。动作只执行目标进程中可见、启用的真实按钮。
- 若目标进程已打开桌面分身控制窗，会优先走纯 Win32 + WTS 快路径：子会话为 Active 且控制窗内存在 `Input Capture Window`（兼容最小化窗口）时直接返回成功，不触碰主窗口或 UIA。若需打开分身且当前页未见卡片，会安全限定在左侧导航条切回「启动 / 首页」并尝试滚动卡片到可视区。
- 点击或 Invoke 成功不等于已连接。确认需要 WTS 子会话为 Active、当前目标窗口内存在可见的 `Input Capture Window`，并且观测到会话/输入窗口变化或满足双证据无负状态；UI 状态只读取 `Control` 视图浅层文本以避开 RDP ActiveX 原生控件树。证据须连续两轮成立，轮询超时阈值为 75 秒。UIA 或系统调用本身无法被该阈值强制中断，因此它不是严格的总耗时上限。
- 未连接、断开或连接中等负状态优先；存在明确负状态时保守失败，不把未完成连接当成成功。
- 此实现没有直接读取 ActiveX 的 `Connected` 属性，构建、逻辑验证和文件部署不能替代独立的 Windows 实机连接验收。

## 环境要求

- 在 Windows 上安装 Rust 和对应的 x64 链接工具链。默认目标沿用 `rustc -vV` 中的 host，仅接受 `x86_64-pc-windows-msvc` 或 `x86_64-pc-windows-gnu`。
- 推荐使用 `x86_64-pc-windows-msvc`；此目标需要 Visual Studio C++ Build Tools / Windows SDK。GNU 目标需要匹配的 MinGW-w64 工具链，脚本不会自动安装。
- PowerShell 5.1 或更新版本。先停止 ABGI，再部署：运行中的 Go 进程可能已经加载 DLL，Windows 会阻止替换。一次只运行一个发布脚本。
- 运行时 ABGI 与 BetterGI 必须位于同一交互会话，且具备匹配的权限级别；若 BetterGI 以管理员身份运行，也应以管理员身份运行 ABGI。

## 构建并部署

```powershell
# 在 Rust 子项目目录执行；脚本内部根据自身位置定位仓库，不依赖当前工作目录。
./publish.ps1

# 如需显式选择已安装的目标，可传入目标三元组。
./publish.ps1 -TargetTriple x86_64-pc-windows-msvc
```

脚本以 `--release --locked --target <目标> --target-dir <本项目>/target` 构建，外部 `CARGO_TARGET_DIR` 或 Cargo `target-dir` 配置不会改变读取产物的位置。构建产物为：

- `target/<目标>/release/BgiDesktopAvatar.dll`
- `target/<目标>/release/BgiDesktopAvatar.release.json`

脚本检查 DLL 的 PE/x64 标识，生成含包版本、目标、大小、编译器版本和 SHA-256 的 JSON 清单，然后复制两个文件到仓库根目录 `bin`。若实际运行的 ABGI.exe 不在此仓库根目录，需停止该 ABGI 后将 **DLL 和清单一起复制**到其旁边的 `bin`。

部署先暂存并校验哈希，再分别原子替换 DLL 和清单。两个文件不能整体原子提交，因此脚本会保留旧文件备份并在后续步骤失败时尝试回滚。若回滚也失败，错误会明确提示可能部分更新并给出备份位置；先处理该错误，不要直接发布或启动 ABGI。构建失败不会进入部署阶段。

成功后核对控制台和 `bin/BgiDesktopAvatar.release.json` 中的版本、目标、SHA-256，**重新启动 ABGI** 后新进程才会加载新 DLL。

## 仅构建

```powershell
# 生成并验证 DLL 和清单，但不创建、不修改仓库根目录的 bin。
./publish.ps1 -BuildOnly
```

`-BuildOnly` 适合 CI 或先制作交付文件。它仍会修改本项目 `target` 下的构建产物，不会启动 BetterGI 或加载 DLL。构建成功与文件哈希一致只证明产物构建和部署链路，不能替代真实 Windows 会话下的 UI 连接验收。
