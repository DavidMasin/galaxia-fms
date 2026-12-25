@echo off
rem Measures where the cameras are, in a page. Needs Python; the first time it gets what else it needs.
title Measure the cameras
python -c "import cv2, numpy, scipy" 2>nul || python -m pip install opencv-contrib-python-headless numpy scipy
python "%~dp0measure.py"
pause
