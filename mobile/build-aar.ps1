# Build the Go core into an AAR via gomobile bind.
. "d:\Projects\GoLandProjects\src\aldux-proxy\mobile\env.ps1"
$env:GOPROXY = "https://goproxy.cn,direct"
$env:PATH = "D:\Projects\GoLandProjects\bin;$env:PATH"
# gomobile looks for android.jar / platforms under ANDROID_HOME; our SDK is in sdk_clean.
$env:ANDROID_HOME     = "D:\Android\sdk_clean"
$env:ANDROID_SDK_ROOT = "D:\Android\sdk_clean"
# Force javac to read generated sources as UTF-8 (Chinese Windows defaults to GBK,
# which cannot map the UTF-8 Chinese doc comments gomobile copies from the Go sources).
$env:JAVA_TOOL_OPTIONS = "-Dfile.encoding=UTF-8 -Dsun.jnu.encoding=UTF-8"
$log = "d:\Projects\GoLandProjects\src\aldux-proxy\mobile\gomobile-bind.out"
$core = "d:\Projects\GoLandProjects\src\aldux-proxy\mobile\mobile_core"
$out = "d:\Projects\GoLandProjects\src\aldux-proxy\mobile\flutter_app\android\app\libs\mobilecore.aar"
"START $(Get-Date -Format o)" | Out-File $log -Encoding utf8
"GOPROXY=$env:GOPROXY ANDROID_NDK_HOME=$env:ANDROID_NDK_HOME" | Out-File $log -Append -Encoding utf8
New-Item -ItemType Directory -Force -Path (Split-Path $out -Parent) | Out-Null
Push-Location $core
try {
  & "D:\Projects\GoLandProjects\bin\gomobile.exe" bind -target android/arm64,android/arm -androidapi 21 -javapkg mobilecore -o $out . 2>&1 | Out-File $log -Append -Encoding utf8
} finally { Pop-Location }
"EXIT=$LASTEXITCODE" | Out-File $log -Append -Encoding utf8
"AAR exists=$(Test-Path $out)" | Out-File $log -Append -Encoding utf8
"DONE $(Get-Date -Format o)" | Out-File $log -Append -Encoding utf8
