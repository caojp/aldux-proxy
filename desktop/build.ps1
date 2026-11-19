# Aldux Proxy Desktop - Build launcher (thin wrapper)
#
# The actual build script lives in scripts/build.ps1.
# This wrapper keeps the old entry point working:
#
#   .\build.ps1            # build Windows NSIS installer (default)
#   .\build.ps1 win        # build Windows NSIS installer
#   .\build.ps1 mac        # build macOS DMG
#   .\build.ps1 linux      # build Linux AppImage
#   .\build.ps1 all        # build all platforms
#   .\build.ps1 -Help      # show help
#
& (Join-Path $PSScriptRoot "scripts\build.ps1") @args
exit $LASTEXITCODE
