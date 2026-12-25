; ------------------------------------------------------------------
; Zen Browser Portable - NSIS Launcher (Fallback)
; Generates: ZenBrowserPortable.exe
;
; What it does:
;   1. Resolves its own directory
;   2. Reads optional overrides from portable.ini / ZenBrowserPortable.ini
;   3. Seeds Data\profile from App\DefaultData on first run
;   4. Sets TEMP/TMP environment variables
;   5. Launches zen.exe with --profile and pass-through arguments
;   6. Waits for the browser to exit
;   7. Cleans up temp directory and empty Zen AppData directories
; ------------------------------------------------------------------

!include "FileFunc.nsh"
!include "LogicLib.nsh"

; -- Metadata ------------------------------------------------------
Name "Zen Browser Portable"
OutFile "ZenBrowserPortable.exe"
Icon "App\AppInfo\appicon.ico"
RequestExecutionLevel user
SilentInstall silent

VIProductVersion "1.0.0.0"
VIAddVersionKey "ProductName" "Zen Browser Portable"
VIAddVersionKey "CompanyName" "Zen Browser"
VIAddVersionKey "FileDescription" "Zen Browser Portable Launcher"
VIAddVersionKey "InternalName" "ZenBrowserPortable"
VIAddVersionKey "OriginalFilename" "ZenBrowserPortable.exe"
VIAddVersionKey "LegalCopyright" "MPL-2.0"

; -- Main ----------------------------------------------------------
Section "Main"
    ; Get our own directory
    ${GetParent} "$EXEPATH" $0
    StrCpy $INSTDIR "$0"

    ; -- Defaults --------------------------------------------------
    StrCpy $2 "$INSTDIR\Data\profile"
    StrCpy $3 ""
    StrCpy $4 "true"
    StrCpy $5 ""

    ; Check ZenBrowserPortable.ini first, then portable.ini overrides
    ${If} ${FileExists} "$INSTDIR\ZenBrowserPortable.ini"
        StrCpy $5 "$INSTDIR\ZenBrowserPortable.ini"
    ${EndIf}
    ${If} ${FileExists} "$INSTDIR\portable.ini"
        StrCpy $5 "$INSTDIR\portable.ini"
    ${EndIf}

    ${If} $5 != ""
        ClearErrors
        ReadINIStr $R0 "$5" "Portable" "ProfileDirectory"
        ${If} $R0 != ""
            StrCpy $2 "$INSTDIR\$R0"
        ${EndIf}
        ClearErrors
        ReadINIStr $R0 "$5" "Portable" "AdditionalParameters"
        ${If} $R0 != ""
            StrCpy $3 "$R0"
        ${EndIf}
        ClearErrors
        ReadINIStr $R0 "$5" "Portable" "AllowMultipleInstances"
        ${If} $R0 != ""
            StrCpy $4 "$R0"
        ${EndIf}
    ${EndIf}

    ; -- Seed profile from DefaultData on first run ----------------
    IfFileExists "$2\*.*" SkipSeed
        CreateDirectory "$2"
        CopyFiles /SILENT "$INSTDIR\App\DefaultData\profile\*.*" "$2"
    SkipSeed:

    ; -- Create temp directory -------------------------------------
    CreateDirectory "$INSTDIR\Data\temp"

    ; -- Set environment variables ---------------------------------
    System::Call 'Kernel32::SetEnvironmentVariable(t "TEMP", t "$INSTDIR\Data\temp")i'
    System::Call 'Kernel32::SetEnvironmentVariable(t "TMP", t "$INSTDIR\Data\temp")i'
    System::Call 'Kernel32::SetEnvironmentVariable(t "MOZ_CRASHREPORTER_DISABLE", t "1")i'

    ; -- Find and launch zen.exe -----------------------------------
    StrCpy $1 "$INSTDIR\App\zen\zen.exe"

    IfFileExists "$1" LaunchApp
        MessageBox MB_OK|MB_ICONSTOP "Could not find zen.exe. Please reinstall Zen Browser Portable."
        Quit
    LaunchApp:

    ; Build arguments
    StrCpy $R1 '--profile "$2"'
    ${If} $4 != "false"
    ${AndIf} $4 != "0"
    ${AndIf} $4 != "no"
        StrCpy $R1 '$R1 --no-remote'
    ${EndIf}
    ${If} $3 != ""
        StrCpy $R1 '$R1 $3'
    ${EndIf}

    ${GetParameters} $R2
    ${If} $R2 != ""
        StrCpy $R1 '$R1 $R2'
    ${EndIf}

    ; Launch the browser and wait for it to exit
    ExecWait '"$1" $R1'

    ; -- Cleanup temp directory ------------------------------------
    RMDir /r "$INSTDIR\Data\temp"

    ; -- Remove empty leftover Zen AppData directories (never /r) --
    RMDir "$APPDATA\zen\Profiles"
    RMDir "$APPDATA\zen"
    RMDir "$LOCALAPPDATA\zen"
SectionEnd
