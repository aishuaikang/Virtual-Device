Unicode true

!include "wails_tools.nsh"
!include "Win\COM.nsh"

!define INSTALLER_NAME "${INFO_PRODUCTNAME}-Windows-${ARCH}-安装版.exe"
!define LEGACY_EXE "virtual-device-ui.exe"

# The version information for this two must consist of 4 parts
VIProductVersion "${INFO_PRODUCTVERSION}.0"
VIFileVersion    "${INFO_PRODUCTVERSION}.0"

VIAddVersionKey "CompanyName"     "${INFO_COMPANYNAME}"
VIAddVersionKey "FileDescription" "${INFO_PRODUCTNAME}安装程序"
VIAddVersionKey "OriginalFilename" "${INSTALLER_NAME}"
VIAddVersionKey "ProductVersion"  "${INFO_PRODUCTVERSION}"
VIAddVersionKey "FileVersion"     "${INFO_PRODUCTVERSION}"
VIAddVersionKey "LegalCopyright"  "${INFO_COPYRIGHT}"
VIAddVersionKey "ProductName"     "${INFO_PRODUCTNAME}"

# Enable HiDPI support. https://nsis.sourceforge.io/Reference/ManifestDPIAware
ManifestDPIAware true

!include "MUI.nsh"

!define MUI_ICON "..\icon.ico"
!define MUI_UNICON "..\icon.ico"
!define MUI_FINISHPAGE_NOAUTOCLOSE # Wait on the INSTFILES page so the user can take a look into the details of the installation steps
!define MUI_ABORTWARNING # This will warn the user if they exit from the installer.

!insertmacro MUI_PAGE_WELCOME # Welcome to the installer page.
!insertmacro MUI_PAGE_DIRECTORY # In which folder install page.
!insertmacro MUI_PAGE_INSTFILES # Installing page.
!insertmacro MUI_PAGE_FINISH # Finished installation page.

!insertmacro MUI_UNPAGE_INSTFILES # Uninstalling page

!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "French"
!insertmacro MUI_LANGUAGE "Turkish"

Name "${INFO_PRODUCTNAME}"
OutFile "..\..\..\bin\${INSTALLER_NAME}"
!if "${WAILS_INSTALL_SCOPE}" == "user"
    InstallDir "$LOCALAPPDATA\Programs\${INFO_PRODUCTNAME}"
!else
    InstallDir "$PROGRAMFILES64\${INFO_PRODUCTNAME}"
!endif
ShowInstDetails show # This will always show the installation details.

Var PreviousExe
Function .onInit
    !insertmacro wails.checkArchitecture
    !insertmacro wails.setShellContext
    SetRegView 64
    # Both the original and renamed installers register the full path in DisplayIcon.
    ReadRegStr $0 SHCTX "${UNINST_KEY}" "DisplayIcon"
    ${If} $0 != ""
    ${AndIf} ${FileExists} "$0"
        ${GetParent} "$0" $1
        ReadRegStr $2 SHCTX "${UNINST_KEY}" "UninstallString"
        ${If} $2 == '$\"$1\uninstall.exe$\"'
        ${AndIf} ${FileExists} "$1\uninstall.exe"
            ${If} $0 == "$1\${LEGACY_EXE}"
            ${OrIf} $0 == "$1\${PRODUCT_EXECUTABLE}"
                StrCpy $PreviousExe "$0"
                StrCpy $INSTDIR "$1"
            ${EndIf}
        ${EndIf}
    ${EndIf}
FunctionEnd

# Only remove a historical shortcut when it still points to this installation.
Function RemoveOldShortcut
    Pop $4
    IfFileExists "$4" 0 done
    !insertmacro ComHlpr_CreateInProcInstance ${CLSID_ShellLink} ${IID_IShellLink} r0 ""
    ${If} $0 P<> 0
        ${IUnknown::QueryInterface} $0 '("${IID_IPersistFile}",.r1)'
        ${If} $1 P<> 0
            ${IPersistFile::Load} $1 '("$4",${STGM_READ}).r2'
            ${If} $2 = 0
                ${IShellLink::GetPath} $0 '(.r3,${NSIS_MAX_STRLEN},0,0).r2'
                ${If} $2 = 0
                ${AndIf} $3 == $PreviousExe
                    Delete "$4"
                ${EndIf}
            ${EndIf}
            ${IUnknown::Release} $1 ""
        ${EndIf}
        ${IUnknown::Release} $0 ""
    ${EndIf}
    done:
FunctionEnd

Section
    !insertmacro wails.setShellContext

    !insertmacro wails.webview2runtime

    SetOutPath $INSTDIR

    !insertmacro wails.files

    CreateShortcut "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"
    CreateShortCut "$DESKTOP\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"

    !insertmacro wails.writeUninstaller
    ${If} $PreviousExe == "$INSTDIR\${LEGACY_EXE}"
        Push "$SMPROGRAMS\virtual-device-ui.lnk"
        Call RemoveOldShortcut
        Push "$DESKTOP\virtual-device-ui.lnk"
        Call RemoveOldShortcut
        Push "$SMPROGRAMS\设备模拟器.lnk"
        Call RemoveOldShortcut
        Push "$DESKTOP\设备模拟器.lnk"
        Call RemoveOldShortcut
        Delete /REBOOTOK "$PreviousExe"
    ${EndIf}
SectionEnd

Section "uninstall"
    !insertmacro wails.setShellContext

    Delete "$INSTDIR\${PRODUCT_EXECUTABLE}"

    Delete "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk"
    Delete "$DESKTOP\${INFO_PRODUCTNAME}.lnk"

    !insertmacro wails.deleteUninstaller
    RMDir "$INSTDIR"
SectionEnd
