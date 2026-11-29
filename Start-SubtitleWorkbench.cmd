@echo off
setlocal
set "RELEASE=%~dp0dist\SubtitleWorkbench"
if exist "%RELEASE%\SubtitleWorkbench.exe" if exist "%RELEASE%\Start-SubtitleWorkbench.cmd" goto launch

where vp >nul 2>&1
if errorlevel 1 (
  echo First launch requires Vite+ ^(vp^) on PATH.
  goto failed
)
where go >nul 2>&1
if errorlevel 1 (
  echo First launch requires Go 1.24.4 or later on PATH.
  goto failed
)

powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\build-windows.ps1" -FirstRun
if not errorlevel 1 goto launch

:failed
echo Could not build Subtitle Workbench. See the messages above.
pause
exit /b 1

:launch
"%RELEASE%\Start-SubtitleWorkbench.cmd" %*
