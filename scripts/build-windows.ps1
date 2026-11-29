$ErrorActionPreference = 'Stop'
Set-Location (Split-Path -Parent $PSScriptRoot)

vp build
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$env:GOOS = 'windows'
$env:CGO_ENABLED = '0'
$output = 'dist/SubtitleWorkbench'
New-Item -ItemType Directory -Path $output -Force | Out-Null
go build -trimpath -tags release -o "$output/SubtitleWorkbench.exe" ./apps/server
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Copy-Item -LiteralPath 'scripts/Start-SubtitleWorkbench.cmd' -Destination $output -Force
