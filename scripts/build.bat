@echo off
setlocal EnableExtensions

cd /d "%~dp0.."

set "APP_NAME=LanBeam"
set "OUT_DIR=output"
set "INTERACTIVE=0"
set "VER_LDFLAGS="
if not "%VERSION%"=="" set "VER_LDFLAGS= -X main.appVersion=%VERSION%"

where go >nul 2>&1
if errorlevel 1 (
    echo [ERROR] Go toolchain not found. Please install Go 1.22+ and add it to PATH.
    echo Download: https://go.dev/dl/
    if "%~1"=="" pause
    exit /b 1
)

if "%~1"=="" (
    set "INTERACTIVE=1"
    goto :menu
)

set "ACTION=%~1"
shift
goto :dispatch

:menu
cls
echo =====================================================
echo   LanBeam Cross-Platform Build ^& Dev Script (Windows)
echo =====================================================
echo   [1] Build Windows desktop binary (%OUT_DIR%\%APP_NAME%.exe) [default]
echo   [2] Build Windows CLI binary (%OUT_DIR%\%APP_NAME%-cli.exe)
echo   [3] Cross-build all platforms (Win GUI / Mac / Linux amd64+arm64)
echo   [4] Run local dev server (go run .)
echo   [5] Run full gate check (scripts\check.ps1)
echo   [6] Run all tests (go test -v ./...)
echo   [7] Format Go code (gofmt -w .)
echo   [8] Clean build artifacts (%OUT_DIR%\)
echo   [0] Exit
echo =====================================================
set "CHOICE="
set /p "CHOICE=Select action [1]: "
if "%CHOICE%"=="" set "CHOICE=1"
if "%CHOICE%"=="1" set "ACTION=build" & goto :dispatch
if "%CHOICE%"=="2" set "ACTION=cli" & goto :dispatch
if "%CHOICE%"=="3" set "ACTION=all" & goto :dispatch
if "%CHOICE%"=="4" set "ACTION=dev" & goto :dispatch
if "%CHOICE%"=="5" set "ACTION=check" & goto :dispatch
if "%CHOICE%"=="6" set "ACTION=test" & goto :dispatch
if "%CHOICE%"=="7" set "ACTION=fmt" & goto :dispatch
if "%CHOICE%"=="8" set "ACTION=clean" & goto :dispatch
if "%CHOICE%"=="0" exit /b 0
echo [INFO] Invalid selection: %CHOICE%
pause
goto :menu

:dispatch
if /i "%ACTION%"=="build" goto :do_build
if /i "%ACTION%"=="cli" goto :do_cli
if /i "%ACTION%"=="all" goto :do_all
if /i "%ACTION%"=="dev" goto :do_dev
if /i "%ACTION%"=="check" goto :do_check
if /i "%ACTION%"=="test" goto :do_test
if /i "%ACTION%"=="fmt" goto :do_fmt
if /i "%ACTION%"=="clean" goto :do_clean
if /i "%ACTION%"=="help" goto :do_help
echo [ERROR] Unknown command: %ACTION%
goto :do_help_err

:do_build
if not exist "%OUT_DIR%" mkdir "%OUT_DIR%"
call :gen_win_syso
if errorlevel 1 goto :fail
echo [BUILD] Building Windows GUI desktop binary (no console window, zero CGO)...
set "CGO_ENABLED=0"
go build -trimpath -ldflags "-s -w -H=windowsgui%VER_LDFLAGS%" -o "%OUT_DIR%\%APP_NAME%.exe" .
set "BUILD_ERR=%ERRORLEVEL%"
call :clean_win_syso
if not "%BUILD_ERR%"=="0" (
    set "ERRORLEVEL=%BUILD_ERR%"
    goto :fail
)
call :print_size "%OUT_DIR%\%APP_NAME%.exe"
if "%INTERACTIVE%"=="1" goto :prompt_run_desktop
goto :done

:prompt_run_desktop
echo.
set "RUN_NOW="
set /p "RUN_NOW=Launch %OUT_DIR%\%APP_NAME%.exe now? [Y/n] (Enter=Yes): "
if not defined RUN_NOW set "RUN_NOW=Y"
if /i "%RUN_NOW%"=="Y" goto :launch_desktop
if /i "%RUN_NOW%"=="YES" goto :launch_desktop
exit /b 0

:launch_desktop
echo [RUN] Launching %OUT_DIR%\%APP_NAME%.exe ...
start "" "%CD%\%OUT_DIR%\%APP_NAME%.exe"
exit /b 0

:do_cli
if not exist "%OUT_DIR%" mkdir "%OUT_DIR%"
call :gen_win_syso
if errorlevel 1 goto :fail
echo [BUILD] Building Windows console CLI binary (zero CGO)...
set "CGO_ENABLED=0"
go build -trimpath -ldflags "-s -w%VER_LDFLAGS%" -o "%OUT_DIR%\%APP_NAME%-cli.exe" .
set "BUILD_ERR=%ERRORLEVEL%"
call :clean_win_syso
if not "%BUILD_ERR%"=="0" (
    set "ERRORLEVEL=%BUILD_ERR%"
    goto :fail
)
call :print_size "%OUT_DIR%\%APP_NAME%-cli.exe"
goto :done

:do_all
call :gen_win_syso
if errorlevel 1 goto :fail
echo [BUILD] Cross-compiling all 6 platform targets (zero CGO)...
call :cross_build windows amd64 "%OUT_DIR%\windows-amd64\%APP_NAME%.exe" "-s -w -H=windowsgui%VER_LDFLAGS%"
set "BUILD_ERR=%ERRORLEVEL%"
if not "%BUILD_ERR%"=="0" goto :do_all_done
call :cross_build windows arm64 "%OUT_DIR%\windows-arm64\%APP_NAME%.exe" "-s -w -H=windowsgui%VER_LDFLAGS%"
set "BUILD_ERR=%ERRORLEVEL%"
if not "%BUILD_ERR%"=="0" goto :do_all_done
call :cross_build linux amd64 "%OUT_DIR%\linux-amd64\%APP_NAME%" "-s -w%VER_LDFLAGS%"
set "BUILD_ERR=%ERRORLEVEL%"
if not "%BUILD_ERR%"=="0" goto :do_all_done
call :cross_build linux arm64 "%OUT_DIR%\linux-arm64\%APP_NAME%" "-s -w%VER_LDFLAGS%"
set "BUILD_ERR=%ERRORLEVEL%"
if not "%BUILD_ERR%"=="0" goto :do_all_done
call :cross_build darwin amd64 "%OUT_DIR%\darwin-amd64\%APP_NAME%" "-s -w%VER_LDFLAGS%"
set "BUILD_ERR=%ERRORLEVEL%"
if not "%BUILD_ERR%"=="0" goto :do_all_done
call :cross_build darwin arm64 "%OUT_DIR%\darwin-arm64\%APP_NAME%" "-s -w%VER_LDFLAGS%"
set "BUILD_ERR=%ERRORLEVEL%"
:do_all_done
call :clean_win_syso
if not "%BUILD_ERR%"=="0" (
    set "ERRORLEVEL=%BUILD_ERR%"
    goto :fail
)
echo [DONE] All binaries written to %OUT_DIR%\
goto :done

:gen_win_syso
echo [ICON] Generating Windows COFF icon resources (.syso)...
go run ./cmd/release-helper syso --arch all --out-dir .
exit /b %ERRORLEVEL%

:clean_win_syso
del /q resource_windows_amd64.syso resource_windows_arm64.syso >nul 2>&1
exit /b 0

:cross_build
set "GOOS=%~1"
set "GOARCH=%~2"
set "TARGET=%~3"
set "LDFLAGS=%~4"
set "CGO_ENABLED=0"
for %%F in ("%TARGET%") do if not exist "%%~dpF" mkdir "%%~dpF"
echo   -^> %GOOS%/%GOARCH% : %TARGET%
go build -trimpath -ldflags "%LDFLAGS%" -o "%TARGET%" .
if errorlevel 1 exit /b 1
call :print_size "%TARGET%"
exit /b 0

:print_size
set "SIZE=?"
for %%A in ("%~1") do set "SIZE=%%~zA"
echo      OK (%SIZE% bytes) : %~1
exit /b 0

:do_dev
if "%~1"=="" (
    echo [DEV] Starting LanBeam...
    go run .
) else (
    echo [DEV] Running: go run . %1 %2 %3 %4 %5 %6 %7 %8 %9
    go run . %1 %2 %3 %4 %5 %6 %7 %8 %9
)
if errorlevel 1 goto :fail
goto :done

:do_check
echo [CHECK] Running scripts\check.ps1 ...
powershell -ExecutionPolicy Bypass -File scripts\check.ps1
if errorlevel 1 goto :fail
goto :done

:do_test
echo [TEST] Running all tests...
go test -v ./...
if errorlevel 1 goto :fail
goto :done

:do_fmt
echo [FMT] Running gofmt...
gofmt -w .
if errorlevel 1 goto :fail
goto :done

:do_clean
if exist "%OUT_DIR%" (
    echo [CLEAN] Removing %OUT_DIR%\ ...
    rmdir /s /q "%OUT_DIR%"
)
echo [DONE] Clean complete.
goto :done

:do_help_err
call :show_help
if "%INTERACTIVE%"=="1" pause
exit /b 1

:do_help
call :show_help
goto :done

:show_help
echo Usage: scripts\build.bat [command] [args...]
echo   (no args) Interactive menu (for double-clicking)
echo   build     Build Windows GUI desktop binary (%OUT_DIR%\%APP_NAME%.exe)
echo   cli       Build Windows console CLI binary (%OUT_DIR%\%APP_NAME%-cli.exe)
echo   all       Cross-compile Win GUI/Mac/Linux (amd64+arm64)
echo   dev [...] Run local dev server (default: go run .)
echo   check     Run full gate check (scripts\check.ps1)
echo   test      Run all tests
echo   fmt       Format code (gofmt -w .)
echo   clean     Remove %OUT_DIR%\ directory
exit /b 0

:fail
echo.
echo [FAILED] Exit code: %ERRORLEVEL%
set "ERR=%ERRORLEVEL%"
if "%INTERACTIVE%"=="1" pause
exit /b %ERR%

:done
echo.
if "%INTERACTIVE%"=="1" pause
exit /b 0
