# Run on a disposable Windows CI account with NSIS installed.
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$root = (Get-Location).Path
$tmp = New-Item -ItemType Directory -Path (Join-Path $env:RUNNER_TEMP ([guid]::NewGuid()))
$cli = Join-Path $tmp 'goi.exe'
$id = 'org.example.GoiPackageProbe'
$install = Join-Path $env:LOCALAPPDATA "Programs\$id"
$shortcut = Join-Path ([Environment]::GetFolderPath('Programs')) 'Goi Package Probe.lnk'
if ((Test-Path $install) -or (Test-Path $shortcut)) { throw 'Existing test installation' }
function Run-Probe($file, $arguments) {
    $job = Start-Process -FilePath $file -ArgumentList $arguments -PassThru -Wait
    if ($job.ExitCode -ne 0) { throw "$file failed: $($job.ExitCode)" }
}
go build -o $cli ./cmd/goi
& $cli new --local $root --id $id --name 'Goi Package Probe' "$tmp\app"
Push-Location "$tmp\app"
try {
    (Get-Content goi.toml) -replace '^extensions = .*$', "extensions = ['.goiprobe']" | Set-Content goi.toml
    foreach ($n in 1, 2) {
        & $cli package windows --format zip,installer --build $n
        Run-Probe ".\dist\windows\goipackageprobe-1.0.0-$n-amd64-setup.exe" '/S'
        $exe = Get-Item "$install\goipackageprobe.exe"
        if ($exe.VersionInfo.FilePrivatePart -ne $n -or !(Test-Path $shortcut)) { throw 'Invalid version or shortcut' }
        $assoc = Get-Item 'HKCU:\Software\Classes\.goiprobe\OpenWithProgids'
        if ($id -notin $assoc.GetValueNames()) { throw 'Missing Open With registration' }
        Run-Probe $exe.FullName '-smoke'
        if ($n -eq 1) { Set-Content "$install\keep.txt" 'preserved' }
        if ((Get-Content "$install\keep.txt") -ne 'preserved') { throw 'Upgrade lost data' }
    }
    Run-Probe "$install\uninstall.exe" '/S'
    if ((Test-Path $shortcut) -or (Test-Path $exe.FullName) -or !(Test-Path "$install\keep.txt")) { throw 'Uninstall failed' }
} finally {
    Pop-Location
}
