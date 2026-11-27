; Optional NSIS installer. Build with: makensis /DVERSION=0.1.0 /DSOURCE=dist\MailPilot-0.1.0-windows-x64 /DOUTPUT=dist\MailPilot-setup.exe scripts\installer.nsi
!ifndef VERSION
  !define VERSION "0.1.0"
!endif
!ifndef SOURCE
  !define SOURCE "dist\MailPilot-0.1.0-windows-x64"
!endif
!ifndef OUTPUT
  !define OUTPUT "dist\MailPilot-setup.exe"
!endif

Unicode true
Name "MailPilot"
OutFile "${OUTPUT}"
InstallDir "$LOCALAPPDATA\Programs\MailPilot"
RequestExecutionLevel user
SetCompressor /SOLID lzma

Page directory
Page instfiles
UninstPage uninstConfirm
UninstPage instfiles

Section "MailPilot"
  SetOutPath "$INSTDIR"
  File /r "${SOURCE}\*"
  CreateShortcut "$DESKTOP\MailPilot.lnk" "$INSTDIR\MailPilot.exe"
  CreateDirectory "$SMPROGRAMS\MailPilot"
  CreateShortcut "$SMPROGRAMS\MailPilot\MailPilot.lnk" "$INSTDIR\MailPilot.exe"
  CreateShortcut "$SMPROGRAMS\MailPilot\Uninstall.lnk" "$INSTDIR\Uninstall.exe"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
SectionEnd

Section "Uninstall"
  Delete "$DESKTOP\MailPilot.lnk"
  RMDir /r "$SMPROGRAMS\MailPilot"
  RMDir /r "$INSTDIR"
  ; User data in %LOCALAPPDATA%\MailPilot is intentionally preserved.
SectionEnd
