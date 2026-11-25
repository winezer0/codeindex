@echo off
setlocal

rem Prepare development dependencies and serve the API and Vite independently.
pushd "%~dp0"
if errorlevel 1 exit /b 2
for %%I in ("%~dp0..") do set "MGCODESEC_CACHE_ROOT=%%~fI"
set "GOCACHE=%MGCODESEC_CACHE_ROOT%\gobuild"
set "GOMODCACHE=%MGCODESEC_CACHE_ROOT%\gomod"
set "GOWORK=off"
set "CGO_ENABLED=1"
set "PATH=C:\mingw64\bin;%PATH%"
set "FRONTEND=%CD%\cmd\codeindexui\frontend"
set "BINARY=%CD%\bin\codeindexui-dev.exe"
set "FRONTEND_PORT=%~1"
if not defined FRONTEND_PORT set "FRONTEND_PORT=28081"
set "API_PORT=%~2"
if not defined API_PORT set "API_PORT=28080"
where go >nul 2>&1
if errorlevel 1 (
    echo [ERROR] Go was not found in PATH.
    goto failed
)
where gcc >nul 2>&1
if errorlevel 1 (
    echo [ERROR] GCC was not found. Install MinGW or add GCC to PATH.
    goto failed
)
where npm.cmd >nul 2>&1
if errorlevel 1 (
    echo [ERROR] npm was not found in PATH.
    goto failed
)
if not exist "%FRONTEND%\node_modules\.bin\vite.cmd" (
    call npm.cmd --prefix "%FRONTEND%" ci
    if errorlevel 1 goto failed
)
rem Go embeds frontend/dist even when the browser uses Vite for development.
echo Preparing frontend assets for Go compilation...
call npm.cmd --prefix "%FRONTEND%" run build
if errorlevel 1 goto failed
if not exist "%CD%\bin" mkdir "%CD%\bin"
if errorlevel 1 goto failed
echo Building the development API...
go build -o "%BINARY%" .\cmd\codeindexui
if errorlevel 1 goto failed
if "%CODEINDEXUI_BUILD_ONLY%"=="1" goto success

echo Starting CodeIndexUI API at http://127.0.0.1:%API_PORT%/
start "codeindexui-api" "%BINARY%" -port "%API_PORT%"
if errorlevel 1 goto failed
pushd "%CD%\cmd\codeindexui\frontend"
if errorlevel 1 goto failed
set "CODEINDEXUI_API_PORT=%API_PORT%"
echo Starting Vite frontend at http://127.0.0.1:%FRONTEND_PORT%/
start "codeindexui-frontend" "%ComSpec%" /k npm.cmd run dev -- --host 127.0.0.1 --port "%FRONTEND_PORT%" --strictPort
if errorlevel 1 (
    popd
    goto failed
)
popd
timeout /t 2 /nobreak >nul
start "" "http://127.0.0.1:%FRONTEND_PORT%/"
echo Frontend development mode started.
echo Edit cmd\codeindexui\frontend\src to update the page automatically.
echo Close both codeindexui-api and codeindexui-frontend windows to stop it.
:success
popd
exit /b 0

:failed
echo [ERROR] CodeIndexUI development startup failed.
popd
exit /b 1
