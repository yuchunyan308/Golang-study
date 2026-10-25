@echo off
cd /d "%~dp0"
if not exist go.sum (
  echo First run: resolving dependencies ^(needs network access^)...
  go mod tidy || exit /b 1
)
go run . %*
