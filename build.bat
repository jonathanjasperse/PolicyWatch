@echo off
setlocal
rem Builds the Policy Watch Windows installer into dist\, the same build as
rem the "Build Windows installer (dist)" task in VS Code.
rem
rem Double-click it, or run it from a terminal in this folder:
rem   build.bat                      installer without the model (the default)
rem   build.bat -Prerelease beta.3   a beta: dist\PolicyWatch-1.0.0-beta.3-windows-setup.exe
rem   build.bat -WithModel           a 1.3 GB installer that carries the model
rem   build.bat -RequireSigning      stop unless code signing is set up
rem Every option of scripts\build-windows.ps1 works; they are listed at its top.
rem
rem Needs Go 1.26+, Node.js 22+ and NSIS 3 (see BUILDING.md).

cd /d "%~dp0"
rem Run from a PowerShell 7 terminal, the module path names PowerShell 7's
rem modules, which Windows PowerShell cannot load (Get-FileHash goes
rem missing). Cleared, Windows PowerShell uses its own.
set "PSModulePath="
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\build-windows.ps1" %*
set "code=%errorlevel%"

echo.
if not "%code%"=="0" goto failed
echo Done. The installer is in the dist folder.
goto finish
:failed
echo The build failed (exit code %code%). The messages above say why.

:finish
rem Opened by double-click (Explorer started a window just for this file):
rem keep the window open so the result can be read. Not in a terminal.
powershell.exe -NoProfile -Command "$me = Get-CimInstance Win32_Process -Filter ('ProcessId=' + $PID); $cmd = Get-CimInstance Win32_Process -Filter ('ProcessId=' + $me.ParentProcessId); if ($cmd.CommandLine -match '/c' -and (Get-Process -Id $cmd.ParentProcessId -ErrorAction SilentlyContinue).ProcessName -eq 'explorer') { exit 1 }"
if errorlevel 1 pause
exit /b %code%
