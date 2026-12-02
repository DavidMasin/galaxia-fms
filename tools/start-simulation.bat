@echo off
rem Starts Galaxia on this PC without the field: put this file beside the three .exe files and double-click it.
cd /d "%~dp0"
if not exist galaxia-fms.exe (echo galaxia-fms.exe is not in this folder. Put this file beside the three .exe files. & pause & exit /b 1)
start "Galaxia FMS (simulation)" galaxia-fms.exe -dev -simulate-access-point -db simulation.db
timeout /t 4 /nobreak >nul
start "" http://localhost:8080
start "" galaxia-field.exe -simulate
start "" galaxia-ds.exe
