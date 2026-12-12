@echo off
rem 中文注释：固定启动工作目录为脚本所在目录，避免终端目录影响配置和更新路径。
cd /d "%~dp0"
		timeout /t 10 /nobreak >nul
		start "" /min "%~dp0auto-bgi.exe"
