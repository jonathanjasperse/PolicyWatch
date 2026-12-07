Unicode true

####
## Policy Watch installer.
##
## `wails build -nsis` compiles this script (scripts\build-windows.ps1 runs it
## for you). The setup program is written to <repo>\dist.
##
## Product name, company, version and copyright come from wails.json through
## "wails_tools.nsh", which Wails regenerates on every build.
####
!include "wails_tools.nsh"

####
## The local model. The installer leaves it out by default, and the app
## offers to download it on first run. Set the environment variable
## PW_BUNDLE_MODEL=1 to build a large installer that carries
## models\Qwen3.5-2B-Q4_K_M.gguf and installs it to $INSTDIR\models, the
## first place the app looks.
####
!define MODEL_FILE "Qwen3.5-2B-Q4_K_M.gguf"
!define MODEL_SRC "..\..\..\models\${MODEL_FILE}"
!if "$%PW_BUNDLE_MODEL%" == "1"
  !if /FileExists "${MODEL_SRC}"
    !define BUNDLE_MODEL
  !endif
!endif
!ifdef BUNDLE_MODEL
  !define SETUP_SUFFIX "-with-model"
!else
  !define SETUP_SUFFIX ""
!endif

!system 'if not exist "..\..\..\dist" mkdir "..\..\..\dist"'

# The version information for these two must consist of 4 parts
VIProductVersion "${INFO_PRODUCTVERSION}.0"
VIFileVersion    "${INFO_PRODUCTVERSION}.0"

VIAddVersionKey "CompanyName"     "${INFO_COMPANYNAME}"
VIAddVersionKey "FileDescription" "${INFO_PRODUCTNAME} Installer"
VIAddVersionKey "ProductVersion"  "${INFO_PRODUCTVERSION}"
VIAddVersionKey "FileVersion"     "${INFO_PRODUCTVERSION}"
VIAddVersionKey "LegalCopyright"  "${INFO_COPYRIGHT}"
VIAddVersionKey "ProductName"     "${INFO_PRODUCTNAME}"

# Enable HiDPI support. https://nsis.sourceforge.io/Reference/ManifestDPIAware
ManifestDPIAware true

!include "MUI.nsh"

!define MUI_ICON "..\icon.ico"
!define MUI_UNICON "..\icon.ico"
# 164x314, drawn by scripts/icongen
!define MUI_WELCOMEFINISHPAGE_BITMAP "resources\wizard.bmp"
!define MUI_WELCOMEPAGE_TITLE "${INFO_PRODUCTNAME} ${INFO_PRODUCTVERSION}"
!ifdef BUNDLE_MODEL
  !define MUI_WELCOMEPAGE_TEXT "Follow the laws and policies being made for your state and the federal government, read plain-language summaries, and ask questions about them.$\r$\n$\r$\nThis installs the app and its local AI model (Qwen3.5 2B, 1.3 GB). The model runs on this computer, so your questions stay here.$\r$\n$\r$\nA project of ${INFO_COMPANYNAME}."
!else
  !define MUI_WELCOMEPAGE_TEXT "Follow the laws and policies being made for your state and the federal government, read plain-language summaries, and ask questions about them.$\r$\n$\r$\nThe app downloads its local AI model (Qwen3.5 2B, 1.3 GB) the first time you ask for it. The model runs on this computer, so your questions stay here.$\r$\n$\r$\nA project of ${INFO_COMPANYNAME}."
!endif
!define MUI_FINISHPAGE_TITLE "${INFO_PRODUCTNAME} is installed"
!define MUI_FINISHPAGE_TEXT "Open it from the Start menu or the desktop shortcut.$\r$\n$\r$\nYour settings and saved policies are kept in %APPDATA%\PolicyWatch."
# A ticked "Open Policy Watch now" box; unticking it just closes the installer.
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_TEXT "Open ${INFO_PRODUCTNAME} now"
!define MUI_FINISHPAGE_RUN_FUNCTION LaunchApp
!define MUI_ABORTWARNING # This will warn the user if they exit from the installer.

!insertmacro MUI_PAGE_WELCOME # Welcome to the installer page.

# The license (Apache 2.0), then the notice about what the app is and is not.
!define MUI_PAGE_HEADER_TEXT "License"
!define MUI_PAGE_HEADER_SUBTEXT "${INFO_PRODUCTNAME} is free, open-source software."
!define MUI_LICENSEPAGE_TEXT_TOP "${INFO_PRODUCTNAME} is licensed under the Apache License, Version 2.0."
!define MUI_LICENSEPAGE_TEXT_BOTTOM "Third-party licenses are listed in THIRD_PARTY_NOTICES.txt in the install folder. Click I Agree to continue."
!insertmacro MUI_PAGE_LICENSE "..\..\..\LICENSE"

!define MUI_PAGE_HEADER_TEXT "Important notice"
!define MUI_PAGE_HEADER_SUBTEXT "Please read this before using ${INFO_PRODUCTNAME}."
!define MUI_LICENSEPAGE_TEXT_TOP "${INFO_PRODUCTNAME} is not legal advice, and its summaries can be wrong."
!define MUI_LICENSEPAGE_TEXT_BOTTOM "A copy of this notice is saved as DISCLAIMER.txt in the install folder. Click I Agree to continue."
!insertmacro MUI_PAGE_LICENSE "..\..\..\DISCLAIMER.txt"

!insertmacro MUI_PAGE_DIRECTORY # In which folder install page.
!insertmacro MUI_PAGE_INSTFILES # Installing page.
!insertmacro MUI_PAGE_FINISH # Finished installation page.

!insertmacro MUI_UNPAGE_INSTFILES # Uninstalling page

!insertmacro MUI_LANGUAGE "English" # Set the Language of the installer

####
## Code signing. scripts\build-windows.ps1 sets PW_SIGN=1 when signing is set
## up (scripts\signing.json; see scripts\sign-windows.ps1). The app is signed
## before it is packed, then the uninstaller and the setup program as they are
## written. Any signing failure stops the build.
####
!if "$%PW_SIGN%" == "1"
  !define SIGN_CMD 'powershell -NoProfile -ExecutionPolicy Bypass -File "${__FILEDIR__}\..\..\..\scripts\sign-windows.ps1"'
  !ifdef ARG_WAILS_AMD64_BINARY
    !system '${SIGN_CMD} "${ARG_WAILS_AMD64_BINARY}"' = 0
  !endif
  !ifdef ARG_WAILS_ARM64_BINARY
    !system '${SIGN_CMD} "${ARG_WAILS_ARM64_BINARY}"' = 0
  !endif
  !uninstfinalize '${SIGN_CMD} -Description "${INFO_PRODUCTNAME} Uninstall" "%1"' = 0
  !finalize '${SIGN_CMD} -Description "${INFO_PRODUCTNAME} Setup" "%1"' = 0
!endif

Name "${INFO_PRODUCTNAME}"
OutFile "..\..\..\dist\${INFO_PROJECTNAME}-${INFO_PRODUCTVERSION}-windows-setup${SETUP_SUFFIX}.exe"
!ifdef WAILS_INSTALL_SCOPE
  !if "${WAILS_INSTALL_SCOPE}" == "user"
    InstallDir "$LOCALAPPDATA\Programs\${INFO_PRODUCTNAME}"
  !else
    InstallDir "$PROGRAMFILES64\${INFO_COMPANYNAME}\${INFO_PRODUCTNAME}"
  !endif
!else
  InstallDir "$PROGRAMFILES64\${INFO_COMPANYNAME}\${INFO_PRODUCTNAME}"
!endif # Default installing folder ($PROGRAMFILES is Program Files folder).
ShowInstDetails show # This will always show the installation details.

# The installer runs as administrator; starting the app through Explorer runs
# it as the signed-in user instead, with their own settings folder.
Function LaunchApp
    Exec '"$WINDIR\explorer.exe" "$INSTDIR\${PRODUCT_EXECUTABLE}"'
FunctionEnd

Function .onInit
   !insertmacro wails.checkArchitecture
FunctionEnd

Section
    !insertmacro wails.setShellContext

    !insertmacro wails.webview2runtime

    SetOutPath $INSTDIR

    !insertmacro wails.files

    # Legal texts, next to the app
    File "..\..\..\LICENSE"
    File "..\..\..\NOTICE"
    File "..\..\..\DISCLAIMER.txt"
    File "..\..\..\THIRD_PARTY_NOTICES.txt"

    !ifdef BUNDLE_MODEL
        SetOutPath "$INSTDIR\models"
        SetCompress off # quantized weights do not compress; storing them keeps the build fast
        File "${MODEL_SRC}"
        SetCompress auto
        SetOutPath $INSTDIR
    !endif

    CreateShortcut "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"
    CreateShortCut "$DESKTOP\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"

    !insertmacro wails.associateFiles
    !insertmacro wails.associateCustomProtocols

    !insertmacro wails.writeUninstaller
SectionEnd

Section "uninstall"
    !insertmacro wails.setShellContext

    RMDir /r "$AppData\${PRODUCT_EXECUTABLE}" # Remove the WebView2 DataPath

    RMDir /r $INSTDIR # the app and the bundled model; settings in %APPDATA%\PolicyWatch are kept

    Delete "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk"
    Delete "$DESKTOP\${INFO_PRODUCTNAME}.lnk"

    !insertmacro wails.unassociateFiles
    !insertmacro wails.unassociateCustomProtocols

    !insertmacro wails.deleteUninstaller
SectionEnd
