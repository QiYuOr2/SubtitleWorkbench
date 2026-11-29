param([switch]$FirstRun)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

$output = 'dist/SubtitleWorkbench'
$executable = Join-Path $output 'SubtitleWorkbench.exe'
$launcher = Join-Path $output 'Start-SubtitleWorkbench.cmd'

# Serialize builds writing the same release directory.
$sha = [System.Security.Cryptography.SHA256]::Create()
try {
    $key = [Convert]::ToBase64String($sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($root.ToUpperInvariant())))
} finally {
    $sha.Dispose()
}
$key = $key.Replace('/', '_')
$mutex = [System.Threading.Mutex]::new($false, "Local\SubtitleWorkbench.Build.$key")
$locked = $false
try {
    try {
        $locked = $mutex.WaitOne()
    } catch [System.Threading.AbandonedMutexException] {
        $locked = $true
    }
    if ($FirstRun) {
        if ((Test-Path -LiteralPath $executable -PathType Leaf) -and
            (Test-Path -LiteralPath $launcher -PathType Leaf)) { return }
        vp install --frozen-lockfile
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    }

    vp build
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    $env:GOOS = 'windows'
    $env:CGO_ENABLED = '0'
    New-Item -ItemType Directory -Path $output -Force | Out-Null
    go build -trimpath -tags release -o $executable ./apps/server
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    Copy-Item -LiteralPath 'scripts/Start-SubtitleWorkbench.cmd' -Destination $launcher -Force
} finally {
    if ($locked) { $mutex.ReleaseMutex() }
    $mutex.Dispose()
}
