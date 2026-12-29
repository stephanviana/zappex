Unicode true
ManifestDPIAware true
RequestExecutionLevel user
SetCompressor /SOLID lzma

!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "x64.nsh"

!define PRODUCT_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Zappex"
Name "Zappex ${VERSION}"
OutFile "${OUTPUT}"
InstallDir "$LOCALAPPDATA\Programs\Zappex"
InstallDirRegKey HKCU "${PRODUCT_KEY}" "InstallLocation"
ShowInstDetails show
ShowUninstDetails show
VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "Zappex"
VIAddVersionKey "FileDescription" "Instalador do Zappex"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "Zappex"

!define MUI_ABORTWARNING
!define MUI_ICON "${STAGE}\${ICON_FILE}"
!define MUI_UNICON "${STAGE}\${ICON_FILE}"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\zappex.exe"
!define MUI_FINISHPAGE_RUN_NOTCHECKED
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "PortugueseBR"

; Opening an existing executable for write fails while Windows maps it into a
; running process. OPEN_EXISTING leaves its contents untouched. Never terminate
; a process to make installation or removal proceed.
!macro CheckExecutableAvailable PREFIX
Function ${PREFIX}CheckExecutableAvailable
  IfFileExists "$INSTDIR\zappex.exe" 0 available
  retry:
  System::Call 'kernel32::CreateFileW(w "$INSTDIR\zappex.exe", i 0x40000000, i 7, p 0, i 3, i 0, p 0)p.r0'
  StrCmp $0 -1 blocked
  System::Call 'kernel32::CloseHandle(p r0)'
  Goto available
  blocked:
  MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "Feche o Zappex antes de continuar. O executável está em uso ou sem permissão de escrita. Seus dados serão preservados." IDRETRY retry
  Abort
  available:
FunctionEnd
!macroend
!insertmacro CheckExecutableAvailable ""
!insertmacro CheckExecutableAvailable "un."

Function .onInit
  SetShellVarContext current
  ${IfNot} ${RunningX64}
    MessageBox MB_OK|MB_ICONSTOP "O Zappex requer Windows de 64 bits."
    Abort
  ${EndIf}
FunctionEnd

Section "Zappex" Application
  SectionIn RO
  SetShellVarContext current
  Call CheckExecutableAvailable
  SetOutPath "$INSTDIR"
  File "${STAGE}\zappex.exe"
  File "${STAGE}\THIRD_PARTY_NOTICES.md"
  File "${STAGE}\install-manifest.json"
  File "${STAGE}\${ICON_FILE}"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateDirectory "$SMPROGRAMS\Zappex"
  CreateShortcut "$SMPROGRAMS\Zappex\Zappex.lnk" "$INSTDIR\zappex.exe" "" "$INSTDIR\${ICON_FILE}"
  CreateShortcut "$DESKTOP\Zappex.lnk" "$INSTDIR\zappex.exe" "" "$INSTDIR\${ICON_FILE}"
  WriteRegStr HKCU "${PRODUCT_KEY}" "DisplayName" "Zappex"
  WriteRegStr HKCU "${PRODUCT_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${PRODUCT_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${PRODUCT_KEY}" "DisplayIcon" "$INSTDIR\${ICON_FILE}"
  WriteRegStr HKCU "${PRODUCT_KEY}" "UninstallString" '$\"$INSTDIR\Uninstall.exe$\"'
  WriteRegStr HKCU "${PRODUCT_KEY}" "QuietUninstallString" '$\"$INSTDIR\Uninstall.exe$\" /S'
  WriteRegDWORD HKCU "${PRODUCT_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${PRODUCT_KEY}" "NoRepair" 1
SectionEnd

Section "Instruções criativas (Creative Rules)" CreativeRules
  SetOutPath "$INSTDIR"
  ; Versioned archives preserve existing Markdown and earlier package versions.
  SetOverwrite off
  File "${STAGE}\${RULES_ARCHIVE}"
  SetOverwrite on
  File "${STAGE}\creative-rules-package.json"
SectionEnd

Section "Uninstall"
  SetShellVarContext current
  Call un.CheckExecutableAvailable
  Delete "$DESKTOP\Zappex.lnk"
  Delete "$SMPROGRAMS\Zappex\Zappex.lnk"
  RMDir "$SMPROGRAMS\Zappex"
  ; Creative Rules archives and folders are independent user-retained content.
  Delete "$INSTDIR\creative-rules-package.json"
  Delete "$INSTDIR\zappex.exe"
  Delete "$INSTDIR\THIRD_PARTY_NOTICES.md"
  Delete "$INSTDIR\install-manifest.json"
  Delete "$INSTDIR\zappex.ico"
  Delete "$INSTDIR\${ICON_FILE}"
  Delete "$INSTDIR\Uninstall.exe"
  DeleteRegKey HKCU "${PRODUCT_KEY}"
  RMDir "$INSTDIR"
SectionEnd
