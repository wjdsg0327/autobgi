@echo off
setlocal EnableDelayedExpansion
chcp 65001 >nul

echo ====== Auto-BGI Build Script ======
echo.

set versionFile=menu\web\version.txt
set indexFile=menu\web\index.html
set backupFile=menu\web\index.html.bak

REM --- Initialize version.txt to 0.0.0 if missing ---
if not exist "%versionFile%" (
    echo 0.0.0> "%versionFile%"
    echo Initialized %versionFile% to 0.0.0
)

REM --- Read old version ---
for /f "usebackq tokens=1 delims= " %%v in ("%versionFile%") do set OLD_VERSION=%%v
echo Current Version: %OLD_VERSION%

REM --- Parse major.minor.patch ---
for /f "tokens=1-3 delims=." %%a in ("%OLD_VERSION%") do (
    set MAJOR=%%a
    set MINOR=%%b
    set PATCH=%%c
)

if "%MAJOR%"=="" set MAJOR=0
if "%MINOR%"=="" set MINOR=0
if "%PATCH%"=="" set PATCH=0

REM --- Increment PATCH ---
set /a PATCH+=1

REM --- Assemble new version ---
set NEW_VERSION=%MAJOR%.%MINOR%.%PATCH%
echo New Version: %NEW_VERSION%

REM --- Backup index.html ---
if exist "%indexFile%" (
    copy /Y "%indexFile%" "%backupFile%" >nul
    echo Backed up %indexFile% -> %backupFile%
)

REM --- Update version.txt ---
> "%versionFile%" echo %NEW_VERSION%

REM --- Update index.html using PowerShell (UTF-8 safe) ---
REM Uses [System.IO.File] to read/write UTF-8 without BOM to avoid issues
powershell -NoProfile -Command "$content = [System.IO.File]::ReadAllText('%indexFile%', [System.Text.Encoding]::UTF8); $newContent = $content -replace '(?<=autobgi\u3010).*?(?=\u3011)','%NEW_VERSION%'; [System.IO.File]::WriteAllText('%indexFile%', $newContent, [System.Text.Encoding]::UTF8)"

echo Updated version in %indexFile% to %NEW_VERSION%
echo.

REM ========== Frontend Build ==========
echo Building Frontend...
pushd menu\web
call npm install
call npm run build
popd
echo Frontend Build Complete

echo.
echo ====== Backend Build ======

REM --- cgo toolchain check ---
REM webview, ONNX Runtime, RobotGo and GoHook all require cgo on Windows.
set "CGO_ENABLED=1"
REM --- 优先使用已安装的 GCC 13，避免终端 PATH 未刷新导致检测失败 ---
set "MINGW13_BIN=C:\env\mingw13\mingw64\bin"
REM 检测 GCC 13 文件存在后再修改当前构建进程 PATH
if exist "!MINGW13_BIN!\gcc.exe" set "PATH=!MINGW13_BIN!;!PATH!"
REM 设置 GCC 13 的 C 编译器绝对路径
if exist "!MINGW13_BIN!\gcc.exe" set "CC=!MINGW13_BIN!\gcc.exe"
REM 设置 GCC 13 的 C++ 编译器绝对路径
if exist "!MINGW13_BIN!\g++.exe" set "CXX=!MINGW13_BIN!\g++.exe"
where gcc >nul 2>nul
if errorlevel 1 (
    echo [ERROR] GCC was not found on PATH. Install a MinGW-w64 toolchain and reopen this terminal.
    exit /b 1
)
where g++ >nul 2>nul
if errorlevel 1 (
    echo [ERROR] G++ was not found on PATH. Install a MinGW-w64 toolchain and reopen this terminal.
    exit /b 1
)

REM 必须先构建本次助手，主程序随后嵌入此文件。
echo Building embedded updater helper...
REM 为嵌入资源准备固定的构建输出目录。
if not exist "updaterpayload" mkdir "updaterpayload"
REM 在局部环境中构建不依赖外部运行库的助手。
setlocal
REM 助手仅使用纯 Go 实现，关闭外部编译器依赖。
set "CGO_ENABLED=0"
REM 固定助手目标平台为 Windows。
set "GOOS=windows"
REM 固定助手架构与当前发布的主程序一致。
set "GOARCH=amd64"
REM 生成可嵌入的助手并禁用仓库标记，避免每次发布产生相同源码的新缓存。
call go build -trimpath -buildvcs=false -ldflags="-s -w -H=windowsgui" -o "updaterpayload/abgi-updater.exe" "./cmd/abgi-updater"
REM 助手失败时禁止嵌入上一次残留的二进制文件。
if errorlevel 1 exit /b 1
REM 恢复主程序所需的 CGO 和原有目标平台设置。
endlocal

REM 此时内嵌资源已经更新，再构建唯一需要发给客户的主程序。
echo Building Go binary with embedded updater...
REM 调试构建同样将最新助手作为内嵌资源编入主程序。
set "ABGI_GO_BUILD_TAGS="
if /I "%ABGI_RDP_H264%"=="1" (
    where pkg-config >nul 2>nul
    if errorlevel 1 (
        echo [ERROR] ABGI_RDP_H264=1 requires pkg-config and FFmpeg development libraries.
        exit /b 1
    )
    pkg-config --exists libavcodec libavutil libswscale
    if errorlevel 1 (
        echo [ERROR] FFmpeg .pc files for libavcodec/libavutil/libswscale were not found.
        exit /b 1
    )
    set "ABGI_GO_BUILD_TAGS=-tags h264"
)
if defined ABGI_GO_BUILD_TAGS echo RDP H.264 backend build enabled.
call go build %ABGI_GO_BUILD_TAGS% -o "auto-bgi.exe"
REM 主程序构建失败时停止发布附件的生成。
if errorlevel 1 exit /b 1
REM 保留旧版在线更新器仍会下载的兼容附件，新版客户只需主程序。
copy /Y "updaterpayload\abgi-updater.exe" "abgi-updater.exe" >nul
REM 兼容附件复制失败时禁止发布缺少迁移文件的版本。
if errorlevel 1 exit /b 1

REM --- 2. UPX Compression ---
where upx >nul 2>nul
if %errorlevel% equ 0 (
    echo.
    echo Compressing with UPX...
    upx --best "auto-bgi.exe"
    echo UPX Compression Complete
) else (
    echo.
    echo [Warning] UPX not found. Skipping compression.
)

echo.
echo ====== Build Complete! New Version: %NEW_VERSION% ======
