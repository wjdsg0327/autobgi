@echo off
chcp 65001 >nul
setlocal

cd /d "%~dp0"

echo 正在构建 ABGI 前端...

call npm --prefix "%~dp0menu\web" run build

if errorlevel 1 (
    echo 前端构建失败！
    pause
    exit /b 1
)

echo 前端构建成功！
pause