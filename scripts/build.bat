@echo off
setlocal EnableExtensions

cd /d "%~dp0.."

set "APP_NAME=LanBeam"
set "OUT_DIR=output"
set "INTERACTIVE=0"
set "VER_LDFLAGS="
set "FAIL_CODE="
set "DEV_ARGS="
:: Never inherit cross-compilation variables from the caller's shell.
set "GOOS="
set "GOARCH="
set "CGO_ENABLED="
if not "%VERSION%"=="" set "VER_LDFLAGS= -X main.appVersion=%VERSION:"=%"

:: Remove any stale icon resources left behind by an interrupted build.
call :clean_win_syso
:: Remove stray temporary Go files in the root package (e.g. qa_*_tmp.go) that break `go build .`.
call :clean_tmp_go

where go >nul 2>&1
if errorlevel 1 (
    echo [ERROR] Go toolchain not found. Please install Go 1.22+ and add it to PATH.
    echo Download: https://go.dev/dl/
    if "%~1"=="" pause
    exit /b 1
)

set "GO_VER="
for /f "tokens=3 delims= " %%V in ('go version 2^>nul') do set "GO_VER=%%V"
if defined GO_VER set "GO_VER=%GO_VER:go=%"
set "GO_MAJOR="
set "GO_MINOR="
for /f "tokens=1,2 delims=." %%A in ("%GO_VER%") do (
    set "GO_MAJOR=%%A"
    set "GO_MINOR=%%B"
)
if not defined GO_MAJOR (
    echo [ERROR] Unable to parse Go version from "go version". Please install Go 1.22+.
    if "%~1"=="" pause
    exit /b 1
)
if not defined GO_MINOR set "GO_MINOR=0"
if %GO_MAJOR% LSS 1 goto :go_too_old
if %GO_MAJOR% EQU 1 if %GO_MINOR% LSS 22 goto :go_too_old

if "%~1"=="" (
    set "INTERACTIVE=1"
    goto :menu
)

set "ACTION=%~1"
for /f "tokens=1,* delims= " %%A in ("%*") do set "DEV_ARGS=%%B"
shift
goto :dispatch

:go_too_old
echo [ERROR] Go %GO_VER% is too old. LanBeam requires Go 1.22+.
echo Download: https://go.dev/dl/
if "%~1"=="" pause
exit /b 1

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
if /i "%ACTION%"=="-h" goto :do_help
if /i "%ACTION%"=="--help" goto :do_help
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
    set "FAIL_CODE=%BUILD_ERR%"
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
    set "FAIL_CODE=%BUILD_ERR%"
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
    set "FAIL_CODE=%BUILD_ERR%"
    goto :fail
)
echo [DONE] All binaries written to %OUT_DIR%\
goto :done

:gen_win_syso
setlocal
echo [ICON] Generating Windows COFF icon resources (.syso)...
set "GOOS=windows"
set "GOARCH=amd64"
set "CGO_ENABLED=0"
go run ./cmd/release-helper syso --arch all --out-dir .
set "SYSO_ERR=%ERRORLEVEL%"
endlocal & exit /b %SYSO_ERR%

:clean_win_syso
del /q resource_windows_amd64.syso resource_windows_arm64.syso >nul 2>&1
exit /b 0

:clean_tmp_go
for %%F in ("*_tmp.go" "tmp_*.go") do (
    if exist "%%~F" (
        echo [CLEAN] Removing stray temporary Go file: %%~nxF
        del /q "%%~F" >nul 2>&1
    )
)
exit /b 0

:cross_build
setlocal
set "GOOS=%~1"
set "GOARCH=%~2"
set "TARGET=%~3"
set "LDFLAGS=%~4"
set "CGO_ENABLED=0"
for %%F in ("%TARGET%") do if not exist "%%~dpF" mkdir "%%~dpF"
echo   -^> %GOOS%/%GOARCH% : %TARGET%
go build -trimpath -ldflags "%LDFLAGS%" -o "%TARGET%" .
set "BUILD_RC=%ERRORLEVEL%"
if not "%BUILD_RC%"=="0" (endlocal & exit /b 1)
call :print_size "%TARGET%"
endlocal & exit /b 0

:print_size
set "SIZE=?"
for %%A in ("%~1") do set "SIZE=%%~zA"
echo      OK (%SIZE% bytes) : %~1
exit /b 0

:do_dev
if not defined DEV_ARGS (
    echo [DEV] Starting LanBeam...
    go run .
) else (
    echo [DEV] Running: go run . %DEV_ARGS%
    go run . %DEV_ARGS%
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
echo   help     Show this help (also -h / --help)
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
if defined FAIL_CODE (set "ERR=%FAIL_CODE%") else (set "ERR=%ERRORLEVEL%")
echo.
echo [FAILED] Exit code: %ERR%
call :clean_win_syso
if "%INTERACTIVE%"=="1" pause
exit /b %ERR%

:done
call :clean_win_syso
echo.
if "%INTERACTIVE%"=="1" pause
exit /b 0
