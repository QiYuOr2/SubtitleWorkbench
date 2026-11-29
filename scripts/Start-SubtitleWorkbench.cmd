@echo off
setlocal
"%~dp0SubtitleWorkbench.exe" -open %*
set "APP_EXIT=%ERRORLEVEL%"
if not "%APP_EXIT%"=="0" pause
exit /b %APP_EXIT%
