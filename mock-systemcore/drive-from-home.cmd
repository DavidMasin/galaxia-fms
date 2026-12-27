@echo off
rem Double-click this on a computer beside the robot to let someone drive it from home. See README.md.
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0drive-from-home.ps1" %*
pause
