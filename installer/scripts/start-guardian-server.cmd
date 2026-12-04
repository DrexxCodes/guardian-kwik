@echo off
setlocal
title Guardian Server
if not defined GUARDIAN_DATA set "GUARDIAN_DATA=%LOCALAPPDATA%\Guardian\data"
if not exist "%GUARDIAN_DATA%" mkdir "%GUARDIAN_DATA%"
echo Guardian Server
echo.
echo Data folder : %GUARDIAN_DATA%
echo Port        : 8787 (set GUARDIAN_ADDR to change, for example 127.0.0.1:8787)
echo.
echo Leave this window open while people use the server. Press Ctrl+C to stop.
echo.
"%~dp0..\bin\guardian-server.exe"
echo.
echo The server has stopped.
pause
