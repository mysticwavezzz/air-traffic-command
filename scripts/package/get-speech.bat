@echo off
rem Downloads the speech models, once: about 1.1 GB from the sherpa-onnx
rem project on GitHub and from Kyutai on Hugging Face. Without them the program runs, but you cannot
rem talk to the pilots. Run it again if it was interrupted.
cd /d "%~dp0"
atc.exe get-speech %*
if errorlevel 1 (
    echo.
    echo The download did not finish. Run get-speech again to go on from there.
)
pause
