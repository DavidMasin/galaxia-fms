@echo off
rem Run once on the computer with start-receiver.bat. It needs Python 3.12 or newer and the internet (about 400 MB).
title Galaxia follow: install
cd /d "%~dp0"
if not exist .venv\Scripts\python.exe py -3 -m venv .venv || goto failed
.venv\Scripts\python.exe -m pip install --disable-pip-version-check -r requirements.txt || goto failed
.venv\Scripts\python.exe install.py || goto failed
echo.
echo Done. Start it with start-follow.bat, or start-looking.bat to only look.
pause
exit /b 0
:failed
echo.
echo It did not finish. The reason is above. Run this again after fixing it.
pause
exit /b 1
