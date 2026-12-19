# Builds the Go provider (cmd/provider) for Android arm64 and puts it where the app expects it,
# as app\src\main\jniLibs\arm64-v8a\libprovider.so. Needs only Go.
#
# Usage (PowerShell, from the android folder):
#   .\scripts\build_android_provider.ps1
#
# GOOS=linux with CGO off gives a static binary Android can run. The vyoandroid tag turns on the
# provider's Android DNS fallback (cmd/provider/dns_vyoandroid.go).
param(
    [string]$RepoPath = (Join-Path $PSScriptRoot '..\..'),
    [string]$OutFile  = (Join-Path $PSScriptRoot '..\app\src\main\jniLibs\arm64-v8a\libprovider.so')
)
$ErrorActionPreference = 'Stop'
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    Write-Host 'ERROR: Go is not on PATH. Install the Go version named in go.mod and try again.' -ForegroundColor Red
    exit 1
}
$OutFile = [System.IO.Path]::GetFullPath($OutFile)
$RepoPath = [System.IO.Path]::GetFullPath($RepoPath)
New-Item -ItemType Directory -Force -Path (Split-Path $OutFile -Parent) | Out-Null

$previous = @{ GOOS = $env:GOOS; GOARCH = $env:GOARCH; CGO_ENABLED = $env:CGO_ENABLED }
$env:GOOS = 'linux'; $env:GOARCH = 'arm64'; $env:CGO_ENABLED = '0'
Push-Location $RepoPath
try {
    Write-Host "Building provider for Android arm64 from $RepoPath ..."
    & go build -tags vyoandroid -trimpath -ldflags '-s -w' -o $OutFile ./cmd/provider
    if ($LASTEXITCODE -ne 0) { Write-Host 'ERROR: go build failed.' -ForegroundColor Red; exit 1 }
}
finally {
    Pop-Location
    $env:GOOS = $previous.GOOS; $env:GOARCH = $previous.GOARCH; $env:CGO_ENABLED = $previous.CGO_ENABLED
}
Write-Host "Built $OutFile" -ForegroundColor Green
Write-Host 'Next: in Android Studio choose Build > Rebuild Project, or run .\gradlew.bat assembleDebug.'
