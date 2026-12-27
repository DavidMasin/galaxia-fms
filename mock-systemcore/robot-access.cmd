@echo off
rem Double-click this on a computer on the robot's network to choose which devices can reach it. See README.md.
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0robot-access.ps1" %*
pause
