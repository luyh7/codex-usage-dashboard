Unicode true
!include "FileFunc.nsh"
!include "LogicLib.nsh"
Var Restart
Function .onInit
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "/UPDATE" $1
  ${IfNot} ${Errors}
    ClearErrors
    ${GetOptions} $0 "/R" $1
    ${IfNot} ${Errors}
      StrCpy $Restart "yes"
    ${EndIf}
  ${EndIf}
FunctionEnd
Name "Codex Usage Dashboard MyGo"
OutFile "${OUTPUT}"
InstallDir "$LOCALAPPDATA\Programs\Codex Usage Dashboard MyGo"
RequestExecutionLevel user
Icon "${ICON}"
Page instfiles
UninstPage uninstConfirm
UninstPage instfiles

Section
  SetOutPath "$INSTDIR"
  ; Both desktop generations start setup just before releasing the executable.
  File /oname=codex-usage-dashboard.new "${BINARY}"
  StrCpy $2 100
  retry:
    System::Call 'kernel32::MoveFileExW(w "$INSTDIR\codex-usage-dashboard.new", w "$INSTDIR\codex-usage-dashboard.exe", i 9) i.r0'
    StrCmp $0 0 0 installed
    Sleep 100
    IntOp $2 $2 - 1
    IntCmp $2 0 locked retry retry
  locked:
    Delete "$INSTDIR\codex-usage-dashboard.new"
    Abort "Quit Codex Usage Dashboard and retry the update."
  installed:
  File /oname=icon.ico "${ICON}"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortcut "$SMPROGRAMS\Codex Usage Dashboard MyGo.lnk" "$INSTDIR\codex-usage-dashboard.exe" "" "$INSTDIR\icon.ico"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\CodexUsageDashboardMyGo" "DisplayName" "Codex Usage Dashboard MyGo"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\CodexUsageDashboardMyGo" "UninstallString" '$\"$INSTDIR\Uninstall.exe$\"'
  ${If} $Restart == "yes"
    Exec '"$INSTDIR\codex-usage-dashboard.exe"'
  ${EndIf}
SectionEnd

Section "Uninstall"
  Delete "$SMPROGRAMS\Codex Usage Dashboard MyGo.lnk"
  Delete "$INSTDIR\codex-usage-dashboard.exe"
  Delete "$INSTDIR\icon.ico"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\CodexUsageDashboardMyGo"
SectionEnd
