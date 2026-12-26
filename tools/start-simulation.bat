@echo off
rem Starts Galaxia on this PC without the field: put this file beside the three .exe files and double-click it.
cd /d "%~dp0"
if not exist galaxia-fms.exe (echo galaxia-fms.exe is not in this folder. Put this file beside the three .exe files. & pause & exit /b 1)
rem "start-simulation.bat no-address" leaves this out.
rem The driver station looks for the FMS at 10.0.100.5 only, so this computer needs that address for it to link.
if /i not "%~1"=="no-address" powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0simulation-address.ps1"
start "Galaxia FMS (simulation)" galaxia-fms.exe -dev -simulate-access-point -db simulation.db
start "" galaxia-field.exe -simulate
start "" galaxia-ds.exe
rem The field cameras, when their programs are here too: moving test pictures that follow and record the matches of the
rem simulation. The pictures need ffmpeg.exe beside this file.
if exist galaxia-camera.exe start "Field cameras (simulation)" cmd /k galaxia-camera.exe demo -cameras 3 -folder simulation-cameras -receive-options "-fms 127.0.0.1:8080"
if exist galaxia-camera.exe start "" http://localhost:8791
if exist galaxia-stream.exe start "Live stream (simulation)" galaxia-stream.exe
