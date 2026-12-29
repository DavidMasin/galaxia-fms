@echo off
rem Drives the robot by the cameras, only while L1 on its controller is held. Ctrl+C or closing this window ends it.
title Galaxia follow
cd /d "%~dp0"
.venv\Scripts\python.exe follow.py %*
pause
