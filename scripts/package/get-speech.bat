@echo off
rem Downloads the speech models, once: about 1 GB from VICE's server. Without
rem them the program runs, but you cannot talk to the pilots.
cd /d "%~dp0"
powershell -NoProfile -ExecutionPolicy Bypass -File get-speech.ps1 resources\models\manifest.json resources\models resources\models\.synced
if errorlevel 1 (
    echo.
    echo The download did not finish. Run get-speech again.
) else (
    echo.
    echo Done. Start the program with: atc.exe
)
pause
