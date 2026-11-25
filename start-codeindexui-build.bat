@echo off
setlocal

rem Build and start the standalone CodeIndex workbench from any directory.
pushd "%~dp0"
if errorlevel 1 exit /b 2
for %%I in ("%~dp0..") do set "MGCODESEC_CACHE_ROOT=%%~fI"
set "GOCACHE=%MGCODESEC_CACHE_ROOT%\gobuild"
set "GOMODCACHE=%MGCODESEC_CACHE_ROOT%\gomod"
set "GOWORK=off"
set "CGO_ENABLED=1"
set "PATH=C:\mingw64\bin;%PATH%"
set "PORT=%~1"
if not defined PORT set "PORT=28080"
set "FRONTEND=%CD%\cmd\codeindexui\frontend"
set "BINARY=%CD%\bin\codeindexui.exe"

where go >nul 2>&1
if errorlevel 1 (
    echo [ERROR] Go was not found in PATH.
    goto failed
)
where gcc >nul 2>&1
if errorlevel 1 (
    echo [ERROR] GCC was not found. Install MinGW in C:\mingw64\bin or add GCC to PATH.
    goto failed
)
where npm.cmd >nul 2>&1
if errorlevel 1 (
    echo [ERROR] npm was not found in PATH. Install Node.js and try again.
    goto failed
)
if not exist "%FRONTEND%\package.json" (
    echo [ERROR] Frontend package.json not found.
    goto failed
)

set "NEED_NPM_CI="
if not exist "%FRONTEND%\node_modules\.bin\eslint.cmd" set "NEED_NPM_CI=1"
if not exist "%FRONTEND%\node_modules\.bin\vitest.cmd" set "NEED_NPM_CI=1"
if not exist "%FRONTEND%\node_modules\.bin\vite.cmd" set "NEED_NPM_CI=1"
if not exist "%FRONTEND%\node_modules\.bin\tsc.cmd" set "NEED_NPM_CI=1"
if defined NEED_NPM_CI (
    echo [INFO] Installing frontend dependencies with npm ci...
    call npm.cmd --prefix "%FRONTEND%" ci
    if errorlevel 1 goto failed
)

echo [1/4] Running ESLint...
call npm.cmd --prefix "%FRONTEND%" run lint
if errorlevel 1 goto failed
echo [2/4] Running frontend component tests...
call npm.cmd --prefix "%FRONTEND%" test
if errorlevel 1 goto failed
rem Build assets before Go compilation so embedded files match current source.
echo [3/4] Building embedded frontend...
call npm.cmd --prefix "%FRONTEND%" run build
if errorlevel 1 goto failed
if not exist "%CD%\bin" mkdir "%CD%\bin"
if errorlevel 1 goto failed
echo [4/4] Building codeindexui...
go build -trimpath -ldflags "-s -w" -o "%BINARY%" .\cmd\codeindexui
if errorlevel 1 goto failed

rem The development launcher uses the same build without starting embedded mode.
if "%CODEINDEXUI_BUILD_ONLY%"=="1" goto success
echo Starting CodeIndexUI at http://127.0.0.1:%PORT%/
start "codeindexui" "%BINARY%" -port "%PORT%"
if errorlevel 1 goto failed
timeout /t 2 /nobreak >nul
start "" "http://127.0.0.1:%PORT%/"
echo WebUI started. Close the codeindexui console window to stop it.
:success
popd
exit /b 0

:failed
echo [ERROR] CodeIndexUI build or startup failed.
popd
exit /b 1
