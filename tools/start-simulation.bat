@echo off
rem Starts Galaxia on this PC without the field: put this file beside the three .exe files and double-click it.
cd /d "%~dp0"
if not exist galaxia-fms.exe (echo galaxia-fms.exe is not in this folder. Put this file beside the three .exe files. & pause & exit /b 1)
rem The driver station looks for the FMS at 10.0.100.5 only, so this computer needs that address for it to link.
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0simulation-address.ps1"
start "Galaxia FMS (simulation)" galaxia-fms.exe -dev -simulate-access-point -db simulation.db
start "" galaxia-field.exe -simulate
start "" galaxia-ds.exe
