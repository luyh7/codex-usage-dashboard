Unicode true
ManifestDPIAware true
!include "MUI2.nsh"
!include "FileFunc.nsh"
!include "LogicLib.nsh"

!define APP "Codex Usage Dashboard"
!define EXE "codex-usage-dashboard.exe"
!define PRODUCT "Software\github\${APP}"
!define UNINSTALL "Software\Microsoft\Windows\CurrentVersion\Uninstall"
!define REGKEY "${UNINSTALL}\${APP}"
!define OLDKEY "${UNINSTALL}\CodexUsageDashboardMyGo"
!define OLDAPP "${APP} MyGo"
!define OLDDIR "$LOCALAPPDATA\Programs\${OLDAPP}"
!define RUNKEY "Software\Microsoft\Windows\CurrentVersion\Run"

Name "${APP}"
OutFile "${OUTPUT}"
InstallDir "$LOCALAPPDATA\${APP}"
InstallDirRegKey HKCU "${PRODUCT}" ""
RequestExecutionLevel user

; Match the per-user 1.x wizard, including language selection and finish options.
!define MUI_ICON "${ICON}"
!define MUI_UNICON "${ICON}"
!define MUI_LANGDLL_REGISTRY_ROOT HKCU
!define MUI_LANGDLL_REGISTRY_KEY "${PRODUCT}"
!define MUI_LANGDLL_REGISTRY_VALUENAME "Installer Language"
!define MUI_LANGDLL_ALWAYSSHOW
!define MUI_PAGE_CUSTOMFUNCTION_PRE ManualPage
!insertmacro MUI_PAGE_WELCOME
!define MUI_PAGE_CUSTOMFUNCTION_PRE ChooseDirectory
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_PAGE_CUSTOMFUNCTION_PRE ManualPage
!define MUI_FINISHPAGE_RUN "$INSTDIR\${EXE}"
!define MUI_FINISHPAGE_SHOWREADME
!define MUI_FINISHPAGE_SHOWREADME_TEXT "$(DesktopLink)"
!define MUI_FINISHPAGE_SHOWREADME_FUNCTION CreateDesktopLink
!define MUI_FINISHPAGE_SHOWREADME_NOTCHECKED
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_RESERVEFILE_LANGDLL

LangString DesktopLink ${LANG_ENGLISH} "Create a desktop shortcut"
LangString DesktopLink ${LANG_SIMPCHINESE} "创建桌面快捷方式"
LangString InUse ${LANG_ENGLISH} "Quit ${APP} and retry the update."
LangString InUse ${LANG_SIMPCHINESE} "请退出 ${APP} 后重试。"

Var Restart
Var Updating
Var Existing
Var Separate
Var Legacy

Function .onInit
  ; 1.x stores its custom directory without quotes in the product key.
  ReadRegStr $0 HKCU "${PRODUCT}" ""
  ReadRegStr $1 HKCU "${REGKEY}" "DisplayName"
  ${If} $0 != ""
  ${AndIf} $1 == "${APP}"
  ${AndIf} ${FileExists} "$0\${EXE}"
    StrCpy $INSTDIR "$0"
    StrCpy $Existing "yes"
    ReadRegStr $1 HKCU "${REGKEY}" "DisplayVersion"
    StrCpy $1 $1 2
    ${If} $1 == "1."
      StrCpy $Legacy "yes"
    ${EndIf}
  ${EndIf}
  ; The first Go installer used a fixed path and no InstallLocation value.
  ReadRegStr $0 HKCU "${OLDKEY}" "UninstallString"
  ${If} $0 == '$\"${OLDDIR}\Uninstall.exe$\"'
    StrCpy $Separate "yes"
    ${If} $Existing != "yes"
      StrCpy $INSTDIR "${OLDDIR}"
      StrCpy $Existing "yes"
    ${EndIf}
  ${EndIf}
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "/UPDATE" $1
  ${IfNot} ${Errors}
    StrCpy $Updating "yes"
    ClearErrors
    ${GetOptions} $0 "/R" $1
    ${IfNot} ${Errors}
      StrCpy $Restart "yes"
    ${EndIf}
  ${EndIf}
  ClearErrors
  ${GetOptions} $0 "/P" $1
  ${IfNot} ${Errors}
    StrCpy $Updating "yes"
  ${EndIf}
  ${If} $Updating == "yes"
    SetAutoClose true
  ${ElseIfNot} ${Silent}
    !insertmacro MUI_LANGDLL_DISPLAY
  ${EndIf}
FunctionEnd

Function ManualPage
  ${If} $Updating == "yes"
    Abort
  ${EndIf}
FunctionEnd

Function ChooseDirectory
  ${If} $Updating == "yes"
  ${OrIf} $Existing == "yes"
    Abort
  ${EndIf}
FunctionEnd

Function CreateDesktopLink
  CreateShortcut "$DESKTOP\${APP}.lnk" "$INSTDIR\${EXE}" "" "$INSTDIR\icon.ico"
FunctionEnd

Function un.onInit
  !insertmacro MUI_UNGETLANGUAGE
FunctionEnd

; Check the exact installed files, never close other instances by process name.
!macro RequireUnlocked path
  ${If} ${FileExists} "${path}"
    System::Call 'kernel32::CreateFileW(w "${path}", i 0x40000000, i 0, p 0, i 3, i 0, p 0) p.r0'
    StrCmp $0 -1 waitForExit
    System::Call 'kernel32::CloseHandle(p r0)'
  ${EndIf}
!macroend

Section
  SetOutPath "$INSTDIR"
  File /oname=codex-usage-dashboard.new "${BINARY}"
  StrCpy $2 100
  retry:
    ${If} $Legacy == "yes"
      !insertmacro RequireUnlocked "$INSTDIR\cousash-desktop.exe"
    ${EndIf}
    ${If} $Separate == "yes"
    ${AndIf} $INSTDIR != "${OLDDIR}"
      !insertmacro RequireUnlocked "${OLDDIR}\${EXE}"
    ${EndIf}
    System::Call 'kernel32::MoveFileExW(w "$INSTDIR\codex-usage-dashboard.new", w "$INSTDIR\${EXE}", i 9) i.r0'
    StrCmp $0 0 waitForExit installed
  waitForExit:
    Sleep 100
    IntOp $2 $2 - 1
    IntCmp $2 0 locked retry retry
  locked:
    Delete "$INSTDIR\codex-usage-dashboard.new"
    Abort "$(InUse)"
  installed:
  File /oname=icon.ico "${ICON}"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortcut "$SMPROGRAMS\${APP}.lnk" "$INSTDIR\${EXE}" "" "$INSTDIR\icon.ico"
  ${If} ${FileExists} "$DESKTOP\${APP}.lnk"
    Call CreateDesktopLink
  ${EndIf}
  WriteRegStr HKCU "${PRODUCT}" "" "$INSTDIR"
  WriteRegStr HKCU "${REGKEY}" "DisplayName" "${APP}"
  WriteRegStr HKCU "${REGKEY}" "DisplayIcon" "$INSTDIR\icon.ico"
  WriteRegStr HKCU "${REGKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${REGKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${REGKEY}" "UninstallString" '$\"$INSTDIR\Uninstall.exe$\"'
  WriteRegStr HKCU "${REGKEY}" "QuietUninstallString" '$\"$INSTDIR\Uninstall.exe$\" /S'
  ; Retire only known artifacts, after the replacement has succeeded.
  ReadRegStr $0 HKCU "${RUNKEY}" "codex-usage-dashboard"
  ReadRegStr $1 HKCU "${RUNKEY}" "${APP}"
  ${If} $Legacy == "yes"
    ${If} $1 == '$\"$INSTDIR\cousash-desktop.exe$\"'
    ${OrIf} $1 == "$INSTDIR\cousash-desktop.exe"
      DeleteRegValue HKCU "${RUNKEY}" "${APP}"
      StrCpy $0 "migrate"
    ${EndIf}
    Delete "$INSTDIR\cousash-desktop.exe"
  ${EndIf}
  ${If} $Separate == "yes"
    ${If} $0 == '$\"${OLDDIR}\${EXE}$\" --mygo-opened-at-login'
      StrCpy $0 "migrate"
    ${EndIf}
    ${If} $INSTDIR != "${OLDDIR}"
      Delete "${OLDDIR}\${EXE}"
      Delete "${OLDDIR}\icon.ico"
      Delete "${OLDDIR}\Uninstall.exe"
      RMDir "${OLDDIR}"
    ${EndIf}
    Delete "$SMPROGRAMS\${OLDAPP}.lnk"
    DeleteRegKey HKCU "${OLDKEY}"
  ${EndIf}
  ${If} $0 == "migrate"
    WriteRegStr HKCU "${RUNKEY}" "codex-usage-dashboard" '$\"$INSTDIR\${EXE}$\" --mygo-opened-at-login'
  ${EndIf}
  ${If} $Restart == "yes"
    Exec '"$INSTDIR\${EXE}"'
  ${EndIf}
SectionEnd

Section "Uninstall"
  ClearErrors
  Delete "$INSTDIR\${EXE}"
  ${If} ${Errors}
    Abort "$(InUse)"
  ${EndIf}
  Delete "$SMPROGRAMS\${APP}.lnk"
  Delete "$DESKTOP\${APP}.lnk"
  Delete "$INSTDIR\icon.ico"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  ReadRegStr $0 HKCU "${RUNKEY}" "codex-usage-dashboard"
  ${If} $0 == '$\"$INSTDIR\${EXE}$\" --mygo-opened-at-login'
    DeleteRegValue HKCU "${RUNKEY}" "codex-usage-dashboard"
  ${EndIf}
  DeleteRegKey HKCU "${REGKEY}"
  DeleteRegValue HKCU "${PRODUCT}" ""
  DeleteRegValue HKCU "${PRODUCT}" "Installer Language"
  DeleteRegKey /ifempty HKCU "${PRODUCT}"
SectionEnd
