Unicode true
RequestExecutionLevel user
Name "HomeMemo"
OutFile "HomeMemo-Offline.exe"
InstallDir "$LOCALAPPDATA\Programs\HomeMemo"
SetCompressor /FINAL zlib
CRCCheck force
!include "MUI2.nsh"
!include "x64.nsh"
!include "WordFunc.nsh"

!define WVKEY "Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"
!define APPKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\HomeMemo"
!define MUI_FINISHPAGE_RUN "$INSTDIR\HomeMemo.exe"
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "English"

LangString PlatformError ${LANG_SIMPCHINESE} "请在 64 位 Windows 系统上安装。"
LangString PlatformError ${LANG_ENGLISH} "Install HomeMemo on 64-bit Windows."
LangString RuntimeError ${LANG_SIMPCHINESE} "WebView2 离线安装失败。请检查可用空间和权限后重试。"
LangString RuntimeError ${LANG_ENGLISH} "Offline WebView2 installation failed. Check disk space and permissions, then retry."
LangString FileError ${LANG_SIMPCHINESE} "无法写入应用或快捷方式。请关闭家忆空间，检查磁盘空间后重试。"
LangString FileError ${LANG_ENGLISH} "Cannot write the app or shortcut. Close HomeMemo, check disk space and retry."

Function .onInit
  !insertmacro MUI_LANGDLL_DISPLAY
  ${IfNot} ${RunningX64}
    MessageBox MB_ICONSTOP|MB_OK "$(PlatformError)" /SD IDOK
    Abort
  ${EndIf}
FunctionEnd

; Check per-machine and current-user versions against Wails' minimum.
Function CheckRuntime
  SetRegView 32
  ReadRegStr $0 HKLM "${WVKEY}" "pv"
  ${VersionCompare} "$0" "94.0.992.31" $1
  ${If} $1 == 2
    ReadRegStr $0 HKCU "${WVKEY}" "pv"
    ${VersionCompare} "$0" "94.0.992.31" $1
  ${EndIf}
FunctionEnd

Section
  Call CheckRuntime
  ${If} $1 == 2
    InitPluginsDir
    SetOutPath "$PLUGINSDIR"
    SetCompress off
    File "WebView2.exe"
    SetCompress auto
    retryRuntime:
    ClearErrors
    ExecWait '"$PLUGINSDIR\WebView2.exe" /silent /install' $2
    IfErrors runtimeFailed
    Call CheckRuntime
    StrCmp $1 2 runtimeFailed runtimeReady
    runtimeFailed:
    MessageBox MB_RETRYCANCEL|MB_ICONSTOP "$(RuntimeError)" /SD IDCANCEL IDRETRY retryRuntime
    SetErrorLevel 1
    Abort
  ${EndIf}
  runtimeReady:
  retryApp:
  ClearErrors
  SetOutPath "$INSTDIR"
  File "HomeMemo.exe"
  File "age.exe"
  File "age-licenses.txt"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortCut "$SMPROGRAMS\HomeMemo.lnk" "$INSTDIR\HomeMemo.exe"
  WriteRegStr HKCU "${APPKEY}" "DisplayName" "HomeMemo"
  WriteRegStr HKCU "${APPKEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  IfErrors 0 done
  MessageBox MB_RETRYCANCEL|MB_ICONSTOP "$(FileError)" /SD IDCANCEL IDRETRY retryApp
  SetErrorLevel 1
  Abort
  done:
SectionEnd

Section "Uninstall"
  ; Leave shared WebView2, settings and any user-created files intact.
  Delete "$INSTDIR\HomeMemo.exe"
  Delete "$INSTDIR\age.exe"
  Delete "$INSTDIR\age-licenses.txt"
  Delete "$INSTDIR\Uninstall.exe"
  Delete "$SMPROGRAMS\HomeMemo.lnk"
  DeleteRegKey HKCU "${APPKEY}"
  RMDir "$INSTDIR"
SectionEnd
