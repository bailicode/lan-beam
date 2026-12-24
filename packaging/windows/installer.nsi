; LanBeam Windows Installer (NSIS 3 Unicode)
; Supports per-user (default, no UAC required) and all-users installation via MultiUser.

Unicode true
SetCompressor /SOLID lzma

!ifndef APP_NAME
  !define APP_NAME "LanBeam"
!endif
!ifndef APP_VERSION
  !define APP_VERSION "1.1.0"
!endif
!ifndef VI_VERSION
  !define VI_VERSION "1.1.0.0"
!endif
!ifndef ARCH
  !define ARCH "x64"
!endif
!ifndef BINARY_PATH
  !error "BINARY_PATH must be defined"
!endif
!ifndef ICON_PATH
  !error "ICON_PATH must be defined"
!endif
!ifndef LICENSE_PATH
  !error "LICENSE_PATH must be defined"
!endif
!ifndef OUT_FILE
  !error "OUT_FILE must be defined"
!endif

!define REG_APP_KEY "Software\${APP_NAME}"
!define REG_UNINST_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APP_NAME}"
!define TRAY_WND_CLASS "LANBeamTrayWindowClass"
!define WM_APP_QUIT 0x8004

; MultiUser configuration (must appear before including MultiUser.nsh)
!define MULTIUSER_EXECUTIONLEVEL Highest
!define MULTIUSER_MUI
!define MULTIUSER_INSTALLMODE_COMMANDLINE
!define MULTIUSER_INSTALLMODE_DEFAULT_CURRENTUSER
!if "${ARCH}" == "x64"
  !define MULTIUSER_USE_PROGRAMFILES64
!endif
!define MULTIUSER_INSTALLMODE_INSTDIR "${APP_NAME}"
!define MULTIUSER_INSTALLMODE_INSTDIR_REGISTRY_KEY "${REG_APP_KEY}"
!define MULTIUSER_INSTALLMODE_INSTDIR_REGISTRY_VALUENAME "InstallDir"

!include "MultiUser.nsh"
!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "FileFunc.nsh"

Name "${APP_NAME} ${APP_VERSION}"
OutFile "${OUT_FILE}"
BrandingText "${APP_NAME} · BailiCode"
ShowInstDetails show
ShowUnInstDetails show

VIProductVersion "${VI_VERSION}"
VIAddVersionKey "ProductName" "${APP_NAME}"
VIAddVersionKey "CompanyName" "BailiCode"
VIAddVersionKey "FileDescription" "${APP_NAME} Setup (${ARCH})"
VIAddVersionKey "FileVersion" "${APP_VERSION}"
VIAddVersionKey "ProductVersion" "${APP_VERSION}"
VIAddVersionKey "LegalCopyright" "Copyright (c) 2026 BailiCode (MIT)"

; Icons
!define MUI_ICON "${ICON_PATH}"
!define MUI_UNICON "${ICON_PATH}"
!define MUI_ABORTWARNING

; Installer pages
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "${LICENSE_PATH}"
!insertmacro MULTIUSER_PAGE_INSTALLMODE
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_INSTFILES

!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_TEXT "$(LaunchNowText)"
!define MUI_FINISHPAGE_RUN_FUNCTION "LaunchAppAsStandardUser"
!insertmacro MUI_PAGE_FINISH

; Uninstaller pages
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

; Languages (MUST come after all page macros)
!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "Japanese"

LangString SecCoreName ${LANG_SIMPCHINESE} "${APP_NAME} 主程序（必选）"
LangString SecCoreName ${LANG_ENGLISH} "${APP_NAME} Core (Required)"
LangString SecCoreName ${LANG_JAPANESE} "${APP_NAME} 本体（必須）"
LangString SecDesktopName ${LANG_SIMPCHINESE} "创建桌面快捷方式"
LangString SecDesktopName ${LANG_ENGLISH} "Create Desktop Shortcut"
LangString SecDesktopName ${LANG_JAPANESE} "デスクトップショートカットを作成"
LangString LaunchNowText ${LANG_SIMPCHINESE} "立即启动 ${APP_NAME}"
LangString LaunchNowText ${LANG_ENGLISH} "Launch ${APP_NAME} now"
LangString LaunchNowText ${LANG_JAPANESE} "今すぐ ${APP_NAME} を起動"
LangString StopRunningMsg ${LANG_SIMPCHINESE} "检测到 ${APP_NAME} 正在运行，正在请求退出..."
LangString StopRunningMsg ${LANG_ENGLISH} "Stopping running ${APP_NAME} instance..."
LangString StopRunningMsg ${LANG_JAPANESE} "実行中の ${APP_NAME} を終了しています..."

!macro StopRunningApp
  FindWindow $0 "${TRAY_WND_CLASS}" ""
  ${If} $0 != 0
    DetailPrint "$(StopRunningMsg)"
    SendMessage $0 ${WM_APP_QUIT} 0 0 /TIMEOUT=3000
    Sleep 700
  ${EndIf}
!macroend

Function LaunchAppAsStandardUser
  ; Launch through Explorer so LanBeam starts at medium integrity (non-elevated),
  ; avoiding Windows UIPI / WebView2 file-picker deadlocks when setup runs elevated.
  SetOutPath "$INSTDIR"
  Exec '"$WINDIR\explorer.exe" "$INSTDIR\${APP_NAME}.exe"'
FunctionEnd

Function .onInit
  !insertmacro MULTIUSER_INIT
FunctionEnd

Function un.onInit
  !insertmacro MULTIUSER_UNINIT
FunctionEnd

Section "$(SecCoreName)" SecCore
  SectionIn RO

  !insertmacro StopRunningApp

  SetOutPath "$INSTDIR"
  File "/oname=${APP_NAME}.exe" "${BINARY_PATH}"
  File "/oname=LICENSE" "${LICENSE_PATH}"

  WriteUninstaller "$INSTDIR\Uninstall.exe"

  ; Start Menu shortcuts
  CreateDirectory "$SMPROGRAMS\${APP_NAME}"
  CreateShortcut "$SMPROGRAMS\${APP_NAME}\${APP_NAME}.lnk" "$INSTDIR\${APP_NAME}.exe" "" "$INSTDIR\${APP_NAME}.exe" 0
  CreateShortcut "$SMPROGRAMS\${APP_NAME}\Uninstall ${APP_NAME}.lnk" "$INSTDIR\Uninstall.exe" "/$MultiUser.InstallMode" "$INSTDIR\${APP_NAME}.exe" 0

  ; Registry entries (scoped to SHCTX via MultiUser)
  WriteRegStr SHCTX "${REG_APP_KEY}" "InstallDir" "$INSTDIR"
  WriteRegStr SHCTX "${REG_APP_KEY}" "Version" "${APP_VERSION}"

  WriteRegStr SHCTX "${REG_UNINST_KEY}" "DisplayName" "${APP_NAME}"
  WriteRegStr SHCTX "${REG_UNINST_KEY}" "DisplayVersion" "${APP_VERSION}"
  WriteRegStr SHCTX "${REG_UNINST_KEY}" "Publisher" "BailiCode"
  WriteRegStr SHCTX "${REG_UNINST_KEY}" "DisplayIcon" "$INSTDIR\${APP_NAME}.exe"
  WriteRegStr SHCTX "${REG_UNINST_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr SHCTX "${REG_UNINST_KEY}" "UninstallString" '"$INSTDIR\Uninstall.exe" /$MultiUser.InstallMode'
  WriteRegStr SHCTX "${REG_UNINST_KEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /$MultiUser.InstallMode /S'
  WriteRegDWORD SHCTX "${REG_UNINST_KEY}" "NoModify" 1
  WriteRegDWORD SHCTX "${REG_UNINST_KEY}" "NoRepair" 1

  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD SHCTX "${REG_UNINST_KEY}" "EstimatedSize" "$0"
SectionEnd

Section "$(SecDesktopName)" SecDesktop
  CreateShortcut "$DESKTOP\${APP_NAME}.lnk" "$INSTDIR\${APP_NAME}.exe" "" "$INSTDIR\${APP_NAME}.exe" 0
SectionEnd

Section "Uninstall"
  !insertmacro StopRunningApp

  Delete "$DESKTOP\${APP_NAME}.lnk"
  Delete "$SMPROGRAMS\${APP_NAME}\${APP_NAME}.lnk"
  Delete "$SMPROGRAMS\${APP_NAME}\Uninstall ${APP_NAME}.lnk"
  RMDir "$SMPROGRAMS\${APP_NAME}"

  Delete "$INSTDIR\${APP_NAME}.exe"
  Delete "$INSTDIR\LICENSE"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"

  DeleteRegKey SHCTX "${REG_UNINST_KEY}"
  DeleteRegKey SHCTX "${REG_APP_KEY}"
SectionEnd
