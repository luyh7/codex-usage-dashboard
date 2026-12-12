Unicode true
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
  File /oname=codex-usage-dashboard.exe "${BINARY}"
  File /oname=icon.ico "${ICON}"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortcut "$SMPROGRAMS\Codex Usage Dashboard MyGo.lnk" "$INSTDIR\codex-usage-dashboard.exe" "" "$INSTDIR\icon.ico"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\CodexUsageDashboardMyGo" "DisplayName" "Codex Usage Dashboard MyGo"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\CodexUsageDashboardMyGo" "UninstallString" '$\"$INSTDIR\Uninstall.exe$\"'
SectionEnd

Section "Uninstall"
  Delete "$SMPROGRAMS\Codex Usage Dashboard MyGo.lnk"
  Delete "$INSTDIR\codex-usage-dashboard.exe"
  Delete "$INSTDIR\icon.ico"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\CodexUsageDashboardMyGo"
SectionEnd
