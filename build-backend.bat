@echo off
setlocal EnableExtensions

REM Build Linux amd64 backend package into sproutgate-backend\dist
REM Upload dist/ then: docker compose up -d --build

set "ROOT=%~dp0"
set "BACKEND=%ROOT%sproutgate-backend"
set "DIST=%BACKEND%\dist"
set "TPL=%BACKEND%\deploy-dist"
set "APP_NAME=sproutgate-backend"
set "OUT=%DIST%\%APP_NAME%"
set "GOCACHE_DIR=%TEMP%\sproutgate-backend-gocache"

cd /d "%BACKEND%"
if errorlevel 1 (
  echo [ERROR] cannot cd to %BACKEND%
  exit /b 1
)

where go >nul 2>nul
if errorlevel 1 (
  echo [ERROR] go not found in PATH
  exit /b 1
)

if not exist "%DIST%" mkdir "%DIST%"
if not exist "%GOCACHE_DIR%" mkdir "%GOCACHE_DIR%"

echo [INFO] cwd: %CD%
echo [INFO] out: %OUT%

set "GOCACHE=%GOCACHE_DIR%"
set "CGO_ENABLED=0"
set "GOOS=linux"
set "GOARCH=amd64"

echo [INFO] swag init...
go run github.com/swaggo/swag/cmd/swag@latest init -g main.go -o docs --parseInternal
if errorlevel 1 echo [WARN] swag failed, continue with existing docs

echo [INFO] go build linux/amd64...
go build -trimpath -ldflags "-s -w" -o "%OUT%" .
if errorlevel 1 (
  echo [ERROR] go build failed
  exit /b 1
)

if not exist "%OUT%" (
  if exist "%OUT%.exe" (
    move /Y "%OUT%.exe" "%OUT%" >nul
  )
)

echo [INFO] copy deploy templates...
copy /Y "%TPL%\Dockerfile" "%DIST%\Dockerfile" >nul
copy /Y "%TPL%\docker-compose.yml" "%DIST%\docker-compose.yml" >nul
copy /Y "%TPL%\README.md" "%DIST%\README.md" >nul
copy /Y "%TPL%\.env.example" "%DIST%\.env.example" >nul

echo.
echo [OK] package ready: %DIST%
echo     upload this dist folder, then:
echo       cd dist
echo       docker compose up -d --build
echo.
exit /b 0
