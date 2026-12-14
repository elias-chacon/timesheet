Unicode true

####
## Instalador do Timesheet para Windows (RNF10). Gerado por `wails3 task ci:windows`
## (tarefa windows:instalador do build/ci/Taskfile.yml), com o makensis do Linux
## ou do Windows:
##   makensis -DINFO_PRODUCTVERSION=1.2.3 -DARG_WAILS_AMD64_BINARY=<timesheet.exe> -DOUTFILE=<saida.exe> project.nsi
##
## Por usuário, sem administrador (RNF07, Diretriz 5.1): instala em
## %LOCALAPPDATA%\Programs\Timesheet, atalhos no menu Iniciar e na área de
## trabalho, desinstalação em Configurações > Aplicativos (HKCU).
## Desinstalar mantém os dados (%APPDATA%\Timesheet e o cache do WebView2) e
## não mexe em outra cópia do app (ex.: a do .zip), nem no "Iniciar com o
## Windows" dela.
####
!define WAILS_INSTALL_SCOPE "user"
!define REQUEST_EXECUTION_LEVEL "user"

!include "wails_tools.nsh"
!include "StrFunc.nsh"
${Using:StrFunc} UnStrLoc

# Valor de "Iniciar com o Windows" que o Wails grava (slug do nome do app);
# o teste do instalador troca por outro para não mexer no do usuário.
!ifndef RUN_VALUE
    !define RUN_VALUE "timesheet"
!endif

!ifndef OUTFILE
    !define OUTFILE "..\..\..\bin\${INFO_PROJECTNAME}-${ARCH}-setup.exe"
!endif

# A versão dos recursos do arquivo exige quatro partes.
VIProductVersion "${INFO_PRODUCTVERSION}.0"
VIFileVersion    "${INFO_PRODUCTVERSION}.0"

VIAddVersionKey "CompanyName"     "${INFO_COMPANYNAME}"
VIAddVersionKey "FileDescription" "Instalador do ${INFO_PRODUCTNAME}"
VIAddVersionKey "ProductVersion"  "${INFO_PRODUCTVERSION}"
VIAddVersionKey "FileVersion"     "${INFO_PRODUCTVERSION}"
VIAddVersionKey "LegalCopyright"  "${INFO_COPYRIGHT}"
VIAddVersionKey "ProductName"     "${INFO_PRODUCTNAME}"

ManifestDPIAware true

!include "MUI.nsh"

!define MUI_ICON "..\icon.ico"
!define MUI_UNICON "..\icon.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\${PRODUCT_EXECUTABLE}"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "PortugueseBR"

Name "${INFO_PRODUCTNAME}"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\${INFO_PRODUCTNAME}"
ShowInstDetails show
ShowUninstDetails show

!define MSG_ABERTO "O Timesheet desta pasta está aberto. Feche pelo menu da bandeja (Sair) e clique em Tentar novamente."

# O executável em uso não abre para escrita: assim só a cópia desta pasta conta
# (outra cópia aberta, como a do .zip, não impede instalar nem desinstalar).
# Sem janela (/S), sai com código 2.
!macro esperarAppFechado UN
    Function ${UN}esperarAppFechado
        tentar:
            IfFileExists "$INSTDIR\${PRODUCT_EXECUTABLE}" 0 livre
            ClearErrors
            FileOpen $0 "$INSTDIR\${PRODUCT_EXECUTABLE}" a
            IfErrors aberto
            FileClose $0
            Goto livre
        aberto:
            IfSilent 0 +3
                SetErrorLevel 2
                Quit
            MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "${MSG_ABERTO}" IDRETRY tentar
            Quit
        livre:
    FunctionEnd
!macroend
!insertmacro esperarAppFechado ""
!insertmacro esperarAppFechado "un."

Function .onInit
    !insertmacro wails.checkArchitecture
FunctionEnd

Section
    !insertmacro wails.setShellContext
    Call esperarAppFechado

    !insertmacro wails.webview2runtime

    SetOutPath $INSTDIR
    !insertmacro wails.files

    CreateShortcut "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"
    CreateShortCut "$DESKTOP\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"

    !insertmacro wails.writeUninstaller
SectionEnd

Section "uninstall"
    !insertmacro wails.setShellContext
    Call un.esperarAppFechado

    # "Iniciar com o Windows" (RN15) grava HKCU\...\Run\timesheet; só sai se
    # apontar para esta pasta.
    ReadRegStr $0 HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "${RUN_VALUE}"
    ${UnStrLoc} $1 $0 "$INSTDIR\" ">"
    StrCmp $1 "" +2
        DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "${RUN_VALUE}"

    # Só os arquivos do instalador: a pasta pode ter sido escolhida com outros
    # arquivos dentro, e os dados ficam em %APPDATA%\Timesheet.
    Delete "$INSTDIR\${PRODUCT_EXECUTABLE}"
    Delete "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk"
    Delete "$DESKTOP\${INFO_PRODUCTNAME}.lnk"

    !insertmacro wails.deleteUninstaller
    RMDir $INSTDIR
SectionEnd
