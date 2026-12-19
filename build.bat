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

REM --- Build version from today's date: yy.M.d[.n] ---
for /f %%v in ('powershell -NoProfile -Command "(Get-Date).ToString(\"yy.M.d\")"') do set TODAY_VERSION=%%v

set NEW_VERSION=%TODAY_VERSION%
set OLD_YEAR=
set OLD_MONTH=
set OLD_DAY=
set OLD_BUILD=
for /f "tokens=1-4 delims=." %%a in ("%OLD_VERSION%") do (
    set OLD_YEAR=%%a
    set OLD_MONTH=%%b
    set OLD_DAY=%%c
    set OLD_BUILD=%%d
)

set OLD_DATE_VERSION=%OLD_YEAR%.%OLD_MONTH%.%OLD_DAY%
if "%OLD_DATE_VERSION%"=="%TODAY_VERSION%" (
    if defined OLD_BUILD (
        set /a NEXT_BUILD=%OLD_BUILD%+1
    ) else (
        set NEXT_BUILD=1
    )
    set NEW_VERSION=!TODAY_VERSION!.!NEXT_BUILD!
)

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
if errorlevel 1 exit /b 1
call npm run build
if errorlevel 1 exit /b 1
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

REM 整理主程序和更新助手的模块依赖后再按顺序构建。
call go mod tidy
REM 依赖整理失败时禁止继续构建或使用旧助手。
if errorlevel 1 exit /b 1
REM 提前下载两个构建阶段需要的模块依赖。
call go mod download
REM 下载失败时立即结束本次构建。
if errorlevel 1 exit /b 1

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
REM 助手构建成功后，使用 UPX 压缩将要嵌入主程序的资源。
where upx >nul 2>nul
if errorlevel 1 (
    echo [Warning] UPX not found. Skipping updater compression.
) else (
    echo Compressing embedded updater with UPX...
    upx --best "updaterpayload\abgi-updater.exe"
    if errorlevel 1 exit /b 1
)
REM 恢复主程序所需的 CGO 和原有目标平台设置。
endlocal

REM 此时内嵌资源已经更新，再构建唯一需要发给客户的主程序。
echo Building Go binary with embedded updater...
REM 从本地 .build.env 加载未提交的构建期敏感配置（如已通过环境变量设置则优先使用环境变量）。
if exist ".build.env" (
    for /f "usebackq tokens=1* delims==" %%a in (".build.env") do (
        set "ENV_KEY=%%a"
        set "ENV_VAL=%%b"
        if not "!ENV_KEY!"=="" if not "!ENV_KEY:~0,1!"=="#" (
            for %%k in (ABGI_YUNZAI_WS_URL ABGI_YUNZAI_AUTHORIZATION ABGI_KEY ABGI_GET_LAST_VERSION ABGI_UPDATE_URL ABGI_BGI_RUN_FOR_VERSION ABGI_TOKEN ABGI_REPOSITORY_URL ABGI_CAPTCHA_ENDPOINT) do (
                if /I "!ENV_KEY!"=="%%k" if not defined %%k set "%%k=!ENV_VAL!"
            )
        )
    )
)
set "ABGI_GO_LDFLAGS=-s -w -H=windowsgui"
if defined ABGI_YUNZAI_WS_URL (
    set "ABGI_GO_LDFLAGS=!ABGI_GO_LDFLAGS! -X 'auto-bgi/Notice.fixedYunzaiWSURL=!ABGI_YUNZAI_WS_URL!'"
    echo Yunzai WS URL injection enabled.
) else (
    echo [Warning] ABGI_YUNZAI_WS_URL is not set; building without embedded Yunzai WS URL.
)
if defined ABGI_YUNZAI_AUTHORIZATION (
    set "ABGI_GO_LDFLAGS=!ABGI_GO_LDFLAGS! -X 'auto-bgi/Notice.fixedYunzaiAuthorization=!ABGI_YUNZAI_AUTHORIZATION!'"
    echo Yunzai Authorization injection enabled.
)
if defined ABGI_KEY (
    set "ABGI_GO_LDFLAGS=!ABGI_GO_LDFLAGS! -X 'auto-bgi/abgiConstant.ABgiKey=!ABGI_KEY!'"
    echo ABgiKey injection enabled.
)
if defined ABGI_GET_LAST_VERSION (
    set "ABGI_GO_LDFLAGS=!ABGI_GO_LDFLAGS! -X 'auto-bgi/abgiConstant.GetLastVersion=!ABGI_GET_LAST_VERSION!'"
    echo GetLastVersion injection enabled.
)
if defined ABGI_UPDATE_URL (
    set "ABGI_GO_LDFLAGS=!ABGI_GO_LDFLAGS! -X 'auto-bgi/abgiConstant.ABgiUpdateUrl=!ABGI_UPDATE_URL!'"
    echo ABgiUpdateUrl injection enabled.
)
if defined ABGI_BGI_RUN_FOR_VERSION (
    set "ABGI_GO_LDFLAGS=!ABGI_GO_LDFLAGS! -X 'auto-bgi/abgiConstant.BgiRunForVersion=!ABGI_BGI_RUN_FOR_VERSION!'"
    echo BgiRunForVersion injection enabled.
)
if defined ABGI_TOKEN (
    set "ABGI_GO_LDFLAGS=!ABGI_GO_LDFLAGS! -X 'auto-bgi/abgiConstant.ABgiToken=!ABGI_TOKEN!'"
    echo ABgiToken injection enabled.
)
if defined ABGI_REPOSITORY_URL (
    set "ABGI_GO_LDFLAGS=!ABGI_GO_LDFLAGS! -X 'auto-bgi/abgiRepos.defaultRepositoryURL=!ABGI_REPOSITORY_URL!'"
    echo Repository URL injection enabled.
)
if defined ABGI_CAPTCHA_ENDPOINT (
    set "ABGI_GO_LDFLAGS=!ABGI_GO_LDFLAGS! -X 'auto-bgi/MysSignIn.defaultCaptchaEndpoint=!ABGI_CAPTCHA_ENDPOINT!'"
    echo Captcha endpoint injection enabled.
)
REM 将最新助手作为内嵌资源编入主程序。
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
call go build -trimpath %ABGI_GO_BUILD_TAGS% -ldflags="!ABGI_GO_LDFLAGS!" -o "auto-bgi.exe"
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
    if errorlevel 1 exit /b 1
    echo UPX Compression Complete
) else (
    echo.
    echo [Warning] UPX not found. Skipping compression.
)

echo.
echo ====== Build Complete! New Version: %NEW_VERSION% ======
