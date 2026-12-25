@echo off
rem On the Windows computer that has the USB camera. TO is the address of the computer with start-receiver.bat.
set TO=10.0.100.20
set NAME=field-pc
title Galaxia field camera: %NAME%
"%~dp0galaxia-camera.exe" send -to %TO% -name %NAME%
pause
