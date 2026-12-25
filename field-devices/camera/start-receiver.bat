@echo off
rem On the computer that Claude can reach: collects the cameras' pictures into Documents\field-cameras.
title Galaxia field cameras: receiver
start "" http://localhost:8791
"%~dp0galaxia-camera.exe" receive -folder "%USERPROFILE%\Documents\field-cameras"
pause
