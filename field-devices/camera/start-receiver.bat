@echo off
rem Once, on the driver station PC, which gets the pictures of all cameras. From then on it starts by itself.
title Galaxia field cameras
"%~dp0galaxia-camera.exe" start -receive
