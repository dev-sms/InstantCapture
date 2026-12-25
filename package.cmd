@echo off
setlocal EnableExtensions

rem Builds, tests, and zips a release into release\.
set "ROOT=%~dp0"

call "%ROOT%build.cmd"
if errorlevel 1 exit /b %ERRORLEVEL%

rem Module paths inherited from PowerShell 7 hide Get-FileHash from Windows PowerShell.
set "PSModulePath="
powershell -NoProfile -ExecutionPolicy Bypass -File "%ROOT%tools\package-release.ps1"
exit /b %ERRORLEVEL%
