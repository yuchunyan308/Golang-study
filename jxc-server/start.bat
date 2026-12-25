@echo off
chcp 65001 >nul
cd /d "%~dp0"
if "%JXC_DEMO%"=="" set JXC_DEMO=1
dist\jxc-windows-amd64.exe %*
pause
