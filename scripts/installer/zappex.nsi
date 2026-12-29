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
  SetOutPath "$INSTDIR\creative-rules"
  File "${STAGE}\creative-rules\base.md"
  File "${STAGE}\creative-rules\README.md"
  File "${STAGE}\creative-rules\manifest.json"
  SetOutPath "$INSTDIR\creative-rules\formatos"
  File "${STAGE}\creative-rules\formatos\*.md"
SectionEnd

Section "Uninstall"
  SetShellVarContext current
  Delete "$DESKTOP\Zappex.lnk"
  Delete "$SMPROGRAMS\Zappex\Zappex.lnk"
  RMDir "$SMPROGRAMS\Zappex"
  !include "${STAGE}\uninstall-rules.nsh"
  RMDir "$INSTDIR\creative-rules\formatos"
  RMDir "$INSTDIR\creative-rules"
  Delete "$INSTDIR\zappex.exe"
  Delete "$INSTDIR\THIRD_PARTY_NOTICES.md"
  Delete "$INSTDIR\install-manifest.json"
  Delete "$INSTDIR\flashflow.ico"
  Delete "$INSTDIR\${ICON_FILE}"
  Delete "$INSTDIR\Uninstall.exe"
  DeleteRegKey HKCU "${PRODUCT_KEY}"
  RMDir "$INSTDIR"
SectionEnd
