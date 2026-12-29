@echo off
rem Once, on a Windows computer with cameras: uses all of them. From then on it starts by itself.
rem NAME is what the first camera is called; the next ones are NAME-2, NAME-3 and so on.
set NAME=field-pc
title Galaxia field cameras
"%~dp0galaxia-camera.exe" start -name %NAME% -cameras all
