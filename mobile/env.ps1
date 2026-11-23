# Dot-source this to inject toolchain env into the current session.
# Reads User-level vars from registry (Trae child processes inherit a stale snapshot).
$env:JAVA_HOME              = [Environment]::GetEnvironmentVariable('JAVA_HOME','User')
$env:ANDROID_HOME           = [Environment]::GetEnvironmentVariable('ANDROID_HOME','User')
$env:ANDROID_SDK_ROOT       = $env:ANDROID_HOME
$env:ANDROID_NDK_HOME       = [Environment]::GetEnvironmentVariable('ANDROID_NDK_HOME','User')
$env:FLUTTER_ROOT           = [Environment]::GetEnvironmentVariable('FLUTTER_ROOT','User')
$env:PUB_HOSTED_URL         = [Environment]::GetEnvironmentVariable('PUB_HOSTED_URL','User')
$env:FLUTTER_STORAGE_BASE_URL = [Environment]::GetEnvironmentVariable('FLUTTER_STORAGE_BASE_URL','User')
$prepend = "$env:JAVA_HOME\bin;$env:FLUTTER_ROOT\bin;$env:ANDROID_HOME\platform-tools;$env:ANDROID_HOME\cmdline-tools\latest\bin"
if ($env:Path -notlike "*$env:JAVA_HOME\bin*") { $env:Path = "$prepend;$env:Path" }
