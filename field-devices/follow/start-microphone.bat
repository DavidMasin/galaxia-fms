@echo off
rem Sends this computer's microphone to the computer with start-follow.bat, which needs "other_microphones": true in
rem follow.json. Needs ffmpeg.exe beside this file. Nothing is recorded. TO is the address of that computer, MIC the
rem name of the microphone.
set TO=10.0.100.20
set MIC=
title Galaxia microphone
cd /d "%~dp0"
if "%MIC%"=="" (
  ffmpeg.exe -hide_banner -list_devices true -f dshow -i dummy 2>&1 | findstr /c:"(audio)"
  echo.
  set /p MIC=Type the name between the quotation marks: 
)
:again
ffmpeg.exe -hide_banner -loglevel error -nostdin -f dshow -audio_buffer_size 50 -i audio="%MIC%" -ac 1 -ar 16000 -f s16le -flush_packets 1 tcp://%TO%:8793
echo No connection. Trying again. Ctrl+C ends it.
timeout /t 3 >nul
goto again
