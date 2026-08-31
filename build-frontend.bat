@echo off
setlocal EnableExtensions

REM =============================================================================
REM  一键构建前端到 sproutgate-frontend\dist
REM  用法:
REM    build-frontend.bat              外网生产 (VITE_API_BASE=https://auth.example.com)
REM    build-frontend.bat prod         同上
REM    build-frontend.bat intranet     内网同源 (VITE_API_BASE 为空，走当前 origin)
REM =============================================================================

set "ROOT=%~dp0"
set "FRONTEND=%ROOT%sproutgate-frontend"
set "DIST=%FRONTEND%\dist"
set "MODE=%~1"
if "%MODE%"=="" set "MODE=prod"

if /I "%MODE%"=="prod" goto DO_BUILD
if /I "%MODE%"=="production" goto DO_BUILD
if /I "%MODE%"=="intranet" goto DO_BUILD
if /I "%MODE%"=="internal" (
  set "MODE=intranet"
  goto DO_BUILD
)

echo Usage: build-frontend.bat [prod^|intranet]
echo   prod      - public build  (default)
echo   intranet  - LAN same-origin /api
exit /b 1

:DO_BUILD
cd /d "%FRONTEND%"
if errorlevel 1 (
  echo [ERROR] cannot cd to %FRONTEND%
  exit /b 1
)

where npm >nul 2>nul
if errorlevel 1 (
  echo [ERROR] npm not found in PATH
  exit /b 1
)

if not exist "node_modules\" (
  echo [INFO] npm install...
  call npm install
  if errorlevel 1 (
    echo [ERROR] npm install failed
    exit /b 1
  )
)

if /I "%MODE%"=="intranet" (
  echo [INFO] building frontend mode=intranet -^> %DIST%
  call npm run build:intranet
) else (
  echo [INFO] building frontend mode=production -^> %DIST%
  call npm run build
)
if errorlevel 1 (
  echo [ERROR] frontend build failed
  exit /b 1
)

if not exist "%DIST%\index.html" (
  echo [ERROR] dist\index.html missing after build
  exit /b 1
)

echo.
echo [OK] frontend dist ready: %DIST%
echo     upload this dist folder to your web root / nginx static path
echo.
exit /b 0
